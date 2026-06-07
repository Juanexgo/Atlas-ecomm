// Package catalog is the module composition root for products/variants/SKUs.
package catalog

import (
	"github.com/atlas-commerce/api/internal/modules/catalog/app"
	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/atlas-commerce/api/internal/modules/catalog/infra"
	"github.com/atlas-commerce/api/internal/modules/catalog/transport"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ handler *transport.Handler }

type Deps struct {
	Pool      *pgxpool.Pool
	Bus       *events.Bus
	MeiliHost string
	MeiliKey  string
}

func New(d Deps) *Module {
	var search domain.SearchIndex = infra.NoopSearch{}
	if d.MeiliHost != "" {
		search = infra.NewMeiliSearch(d.MeiliHost, d.MeiliKey)
	}
	svc := app.NewService(infra.NewRepo(d.Pool), search, d.Bus)
	return &Module{handler: transport.NewHandler(svc)}
}

func (m *Module) RegisterStorefront(rg *gin.RouterGroup) { m.handler.RegisterStorefront(rg) }
func (m *Module) RegisterAdmin(rg *gin.RouterGroup)      { m.handler.RegisterAdmin(rg) }
