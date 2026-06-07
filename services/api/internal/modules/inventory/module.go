// Package inventory is the module composition root: it builds repos -> service ->
// handler, registers routes and the background sweeper, and subscribes to events.
// This is the only file other packages (cmd/api) touch.
package inventory

import (
	"context"
	"log/slog"
	"time"

	"github.com/atlas-commerce/api/internal/modules/inventory/app"
	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/atlas-commerce/api/internal/modules/inventory/infra"
	"github.com/atlas-commerce/api/internal/modules/inventory/transport"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	svc     *app.Service
	handler *transport.Handler
	log     *slog.Logger
	sweep   time.Duration
}

type Deps struct {
	Pool          *pgxpool.Pool
	Bus           *events.Bus
	Logger        *slog.Logger
	Clock         app.Clock
	ReservationTTL time.Duration
	SweepInterval  time.Duration
}

func New(d Deps) *Module {
	uow := infra.NewUnitOfWork(d.Pool)
	svc := app.NewService(uow, d.Bus, d.Clock, d.ReservationTTL)

	// Low-stock alert subscriber: turns a level change into an operational alert.
	d.Bus.Subscribe("inventory.level_changed", func(_ context.Context, e events.DomainEvent) {
		if lc, ok := e.(domain.LevelChanged); ok && lc.IsLow {
			d.Logger.Warn("low stock", "sku", lc.SKUID, "available", lc.Available)
			// realtime + ops alerting subscribers fan out from here in later phases.
		}
	})

	return &Module{svc: svc, handler: transport.NewHandler(svc), log: d.Logger, sweep: d.SweepInterval}
}

// RegisterRoutes mounts the module under an authenticated router group.
func (m *Module) RegisterRoutes(rg *gin.RouterGroup) { m.handler.Register(rg) }

// Service exposes the reservation use cases so other modules (e.g. checkout) can
// be wired against them through their own port + an adapter in the composition root.
func (m *Module) Service() *app.Service { return m.svc }

// StartSweeper runs the reservation-expiry loop until ctx is cancelled.
func (m *Module) StartSweeper(ctx context.Context) {
	t := time.NewTicker(m.sweep)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := m.svc.SweepExpired(ctx, 200)
			if err != nil {
				m.log.Error("reservation sweep failed", "err", err)
				continue
			}
			if n > 0 {
				m.log.Info("released expired reservations", "count", n)
			}
		}
	}
}
