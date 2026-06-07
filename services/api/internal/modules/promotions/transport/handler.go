// Package transport is the admin HTTP edge for coupon management.
package transport

import (
	"errors"
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/promotions/app"
	"github.com/atlas-commerce/api/internal/modules/promotions/domain"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.POST("/admin/coupons", h.create)
	rg.GET("/admin/coupons", h.list)
	rg.POST("/admin/coupons/:id/deactivate", h.deactivate)
}

type createReq struct {
	Code           string  `json:"code" binding:"required"`
	Kind           string  `json:"kind" binding:"required,oneof=percentage fixed"`
	Value          int64   `json:"value" binding:"required,gt=0"`
	Currency       *string `json:"currency"`
	MinSubtotal    int64   `json:"min_subtotal"`
	MaxRedemptions *int    `json:"max_redemptions"`
}

func (h *Handler) create(c *gin.Context) {
	var req createReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	coupon, err := h.svc.Create(c.Request.Context(), app.CreateInput{
		Code: req.Code, Kind: domain.Kind(req.Kind), Value: req.Value, Currency: req.Currency,
		MinSubtotal: req.MinSubtotal, MaxRedemptions: req.MaxRedemptions,
	})
	switch {
	case errors.Is(err, domain.ErrInvalidCoupon):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "invalid_coupon", "message": err.Error()})
		return
	case errors.Is(err, domain.ErrCodeTaken):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "code_taken", "message": err.Error()})
		return
	case err != nil:
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "failed"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": coupon.ID, "code": coupon.Code})
}

func (h *Handler) list(c *gin.Context) {
	coupons, err := h.svc.List(c.Request.Context())
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "failed"})
		return
	}
	out := make([]gin.H, 0, len(coupons))
	for _, cp := range coupons {
		out = append(out, gin.H{
			"id": cp.ID, "code": cp.Code, "kind": cp.Kind, "value": cp.Value,
			"min_subtotal": cp.MinSubtotal, "active": cp.Active, "expires_at": cp.ExpiresAt,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) deactivate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	if err := h.svc.Deactivate(c.Request.Context(), id); err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "failed"})
		return
	}
	c.Status(http.StatusNoContent)
}
