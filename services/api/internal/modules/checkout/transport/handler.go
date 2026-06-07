// Package transport is the HTTP edge for Checkout (storefront, authenticated).
package transport

import (
	"errors"
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/checkout/app"
	"github.com/atlas-commerce/api/internal/modules/checkout/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.POST("/storefront/checkout", h.start)
	rg.GET("/storefront/checkout/:id", h.get)
	rg.POST("/storefront/checkout/:id/cancel", h.cancel)
}

type startReq struct {
	CouponCode string `json:"coupon_code"`
	Items      []struct {
		SKUID string `json:"sku_id" binding:"required,uuid"`
		Qty   int    `json:"qty" binding:"required,gt=0"`
	} `json:"items" binding:"required,min=1,dive"`
}

func (h *Handler) start(c *gin.Context) {
	var req startReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	in := app.StartInput{CouponCode: req.CouponCode}
	if p, ok := auth.PrincipalFrom(c); ok {
		uid := p.UserID
		in.UserID = &uid
	}
	for _, it := range req.Items {
		id, _ := uuid.Parse(it.SKUID)
		in.Items = append(in.Items, domain.LineItem{SKUID: id, Qty: it.Qty})
	}
	sess, err := h.svc.Start(c.Request.Context(), in)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, toDTO(sess))
}

func (h *Handler) get(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	sess, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		mapErr(c, err)
		return
	}
	if !ownsSession(c, sess) {
		mapErr(c, domain.ErrForbidden)
		return
	}
	c.JSON(http.StatusOK, toDTO(sess))
}

func (h *Handler) cancel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	sess, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		mapErr(c, err)
		return
	}
	if !ownsSession(c, sess) {
		mapErr(c, domain.ErrForbidden)
		return
	}
	if err := h.svc.Cancel(c.Request.Context(), id); err != nil {
		mapErr(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func mapErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrEmptyCart), errors.Is(err, domain.ErrCouponMinTotal):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "bad_request", "message": err.Error()})
	case errors.Is(err, domain.ErrCouponInvalid):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"code": "coupon_invalid", "message": err.Error()})
	case errors.Is(err, domain.ErrSKUUnpriced):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"code": "sku_unavailable", "message": "one or more cart items are no longer available"})
	case errors.Is(err, domain.ErrInsufficientStock):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "insufficient_stock", "message": "one or more cart items do not have enough stock"})
	case errors.Is(err, domain.ErrSessionNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": err.Error()})
	default:
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "checkout_failed", "message": err.Error()})
	}
}

func ownsSession(c *gin.Context, sess domain.CheckoutSession) bool {
	principal, ok := auth.PrincipalFrom(c)
	return ok && sess.UserID != nil && *sess.UserID == principal.UserID
}

// ── DTO ─────────────────────────────────────────────────────────────────────
func toDTO(s domain.CheckoutSession) gin.H {
	lines := make([]gin.H, 0, len(s.Lines))
	for _, l := range s.Lines {
		lines = append(lines, gin.H{
			"sku_id": l.SKUID, "unit_price": l.UnitPrice, "qty": l.Qty, "line_total": l.LineTotal,
		})
	}
	return gin.H{
		"id":         s.ID,
		"status":     s.Status,
		"lines":      lines,
		"subtotal":   gin.H{"amount": s.Subtotal, "currency": s.Currency},
		"discount":   gin.H{"amount": s.Discount, "currency": s.Currency},
		"total":      gin.H{"amount": s.Total, "currency": s.Currency},
		"expires_at": s.ExpiresAt,
	}
}
