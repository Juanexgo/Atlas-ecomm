// Package promotions is the module composition root for coupon management.
package promotions

import (
	"time"

	"github.com/atlas-commerce/api/internal/modules/promotions/app"
	"github.com/atlas-commerce/api/internal/modules/promotions/infra"
	"github.com/atlas-commerce/api/internal/modules/promotions/transport"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ handler *transport.Handler }

func New(pool *pgxpool.Pool, clock func() time.Time) *Module {
	svc := app.NewService(infra.NewRepo(pool), clock)
	return &Module{handler: transport.NewHandler(svc)}
}

func (m *Module) RegisterAdmin(rg *gin.RouterGroup) { m.handler.RegisterAdmin(rg) }
