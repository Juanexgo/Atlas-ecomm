// Package fraud is the module composition root. It scores every placed order by
// subscribing to the order.placed event — Orders has no idea Fraud exists.
package fraud

import (
	"context"

	"github.com/atlas-commerce/api/internal/modules/fraud/app"
	"github.com/atlas-commerce/api/internal/modules/fraud/domain"
	"github.com/atlas-commerce/api/internal/modules/fraud/infra"
	"github.com/atlas-commerce/api/internal/modules/fraud/transport"
	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	handler *transport.Handler
	svc     *app.Service
}

func New(pool *pgxpool.Pool, bus *events.Bus) *Module {
	svc := app.NewService(infra.NewRepo(pool), bus)
	m := &Module{handler: transport.NewHandler(svc), svc: svc}

	// Score every placed order (event-driven, decoupled from Orders).
	bus.Subscribe("order.placed", func(ctx context.Context, e events.DomainEvent) {
		ev, ok := e.(ordersdomain.OrderPlaced)
		if !ok {
			return
		}
		_, _ = svc.Score(ctx, domain.Assessment{
			OrderID: ev.OrderID,
			Total:   ev.Total,
			IsGuest: ev.UserID == nil,
		})
	})
	return m
}

func (m *Module) RegisterAdmin(rg *gin.RouterGroup) { m.handler.RegisterAdmin(rg) }
