package transport

import (
	"errors"
	"io"
	"net/http"

	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/modules/payments/app"
	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxWebhookBody = 64 << 10

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterStorefront(rg *gin.RouterGroup) {
	rg.POST("/storefront/payments/checkout", h.begin)
}

func (h *Handler) RegisterPublic(rg *gin.RouterGroup) {
	rg.POST("/webhooks/stripe", h.webhook)
}

type beginReq struct {
	CheckoutSessionID string `json:"checkout_session_id" binding:"required,uuid"`
}

func (h *Handler) begin(c *gin.Context) {
	var req beginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	id, _ := uuid.Parse(req.CheckoutSessionID)
	var actorID *uuid.UUID
	if principal, ok := auth.PrincipalFrom(c); ok {
		actorID = &principal.UserID
	}
	result, err := h.svc.Begin(c.Request.Context(), id, actorID)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"provider": result.Provider, "url": result.URL, "order_id": result.OrderID})
}

func (h *Handler) webhook(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxWebhookBody)
	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "invalid_payload", "message": "invalid webhook payload"})
		return
	}
	if err := h.svc.HandleWebhook(c.Request.Context(), payload, c.GetHeader("Stripe-Signature")); err != nil {
		mapErr(c, err)
		return
	}
	c.Status(http.StatusOK)
}

func mapErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidWebhook):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "invalid_webhook", "message": "invalid webhook signature or payload"})
	case errors.Is(err, domain.ErrCheckoutNotOpen), errors.Is(err, ordersdomain.ErrCheckoutNotOpen):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "checkout_not_open", "message": "checkout session is not open"})
	case errors.Is(err, domain.ErrForbidden), errors.Is(err, ordersdomain.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "checkout session does not belong to this user"})
	default:
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "payment_failed", "message": "unable to start or complete payment"})
	}
}
