// Package transport exposes the fraud monitoring read API (admin).
package transport

import (
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/fraud/app"
	"github.com/gin-gonic/gin"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.GET("/admin/fraud/scores", h.list)
}

func (h *Handler) list(c *gin.Context) {
	scores, err := h.svc.List(c.Request.Context(), c.Query("level"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "failed to load scores"})
		return
	}
	out := make([]gin.H, 0, len(scores))
	for _, s := range scores {
		out = append(out, gin.H{
			"order_id": s.OrderID, "score": s.Score, "level": s.Level, "signals": s.Signals,
		})
	}
	c.JSON(http.StatusOK, out)
}
