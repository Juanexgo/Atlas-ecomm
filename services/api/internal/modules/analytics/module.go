// Package analytics is the module composition root for the executive dashboard.
package analytics

import (
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/analytics/app"
	"github.com/atlas-commerce/api/internal/modules/analytics/infra"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ svc *app.Service }

func New(pool *pgxpool.Pool) *Module {
	return &Module{svc: app.NewService(infra.NewReader(pool))}
}

func (m *Module) RegisterAdmin(rg *gin.RouterGroup) {
	rg.GET("/admin/analytics/overview", func(c *gin.Context) {
		ov, err := m.svc.Overview(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "failed to compute analytics"})
			return
		}
		c.JSON(http.StatusOK, ov)
	})
}
