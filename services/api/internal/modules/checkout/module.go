// Package checkout is the module composition root. It receives a Reserver (an
// adapter over the inventory service) via Deps, keeping the module decoupled from
// the inventory implementation.
package checkout

import (
	"time"

	"github.com/atlas-commerce/api/internal/modules/checkout/app"
	"github.com/atlas-commerce/api/internal/modules/checkout/domain"
	"github.com/atlas-commerce/api/internal/modules/checkout/infra"
	"github.com/atlas-commerce/api/internal/modules/checkout/transport"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	handler *transport.Handler
	svc     *app.Service
}

type Deps struct {
	Pool     *pgxpool.Pool
	Bus      *events.Bus
	Reserver domain.Reserver // injected adapter over inventory
	Clock    func() time.Time
	TTL      time.Duration
}

func New(d Deps) *Module {
	svc := app.NewService(
		infra.NewSessionRepo(d.Pool),
		infra.NewPriceBook(d.Pool),
		infra.NewCouponBook(d.Pool),
		d.Reserver, d.Bus, d.Clock, d.TTL,
	)
	return &Module{handler: transport.NewHandler(svc), svc: svc}
}

func (m *Module) RegisterRoutes(rg *gin.RouterGroup) { m.handler.Register(rg) }

// Service exposes checkout use cases for the Orders module (wired via an adapter).
func (m *Module) Service() *app.Service { return m.svc }
