// Package returns is the module composition root. Refunder is a self-contained
// payments adapter; Restocker is injected (an adapter over the inventory service).
package returns

import (
	"time"

	"github.com/atlas-commerce/api/internal/modules/returns/app"
	"github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/atlas-commerce/api/internal/modules/returns/infra"
	"github.com/atlas-commerce/api/internal/modules/returns/transport"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ handler *transport.Handler }

type Deps struct {
	Pool      *pgxpool.Pool
	Bus       *events.Bus
	Restocker domain.Restocker
	Orders    domain.OrderAuthorizer
	Clock     func() time.Time
}

func New(d Deps) *Module {
	svc := app.NewService(
		infra.NewRepo(d.Pool),
		infra.NewRefunder(d.Pool),
		d.Restocker,
		d.Orders,
		d.Bus, d.Clock,
	)
	return &Module{handler: transport.NewHandler(svc)}
}

func (m *Module) RegisterStorefront(rg *gin.RouterGroup) { m.handler.RegisterStorefront(rg) }
func (m *Module) RegisterAdmin(rg *gin.RouterGroup)      { m.handler.RegisterAdmin(rg) }
