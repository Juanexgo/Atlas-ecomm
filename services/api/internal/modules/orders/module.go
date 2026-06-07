// Package orders is the module composition root. It receives its cross-context
// dependencies (Committer, Checkout, PaymentGateway) as ports via Deps.
package orders

import (
	"time"

	"github.com/atlas-commerce/api/internal/modules/orders/app"
	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/modules/orders/infra"
	"github.com/atlas-commerce/api/internal/modules/orders/transport"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	handler *transport.Handler
	svc     *app.Service
}

type Deps struct {
	Pool      *pgxpool.Pool
	Bus       *events.Bus
	Committer domain.Committer
	Checkout  domain.Checkout
	Gateway   domain.PaymentGateway
	Clock     func() time.Time
}

func New(d Deps) *Module {
	gateway := d.Gateway
	if gateway == nil {
		gateway = infra.NewMockGateway(d.Pool)
	}
	svc := app.NewService(
		infra.NewRepo(d.Pool),
		d.Committer,
		d.Checkout,
		gateway,
		d.Bus, d.Clock,
	)
	return &Module{handler: transport.NewHandler(svc), svc: svc}
}

func (m *Module) Service() *app.Service                  { return m.svc }
func (m *Module) RegisterStorefront(rg *gin.RouterGroup) { m.handler.RegisterStorefront(rg) }
func (m *Module) RegisterAdmin(rg *gin.RouterGroup)      { m.handler.RegisterAdmin(rg) }
