// Package transport is the HTTP edge for Returns: customers request, support
// approves/rejects/refunds.
package transport

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/atlas-commerce/api/internal/modules/returns/app"
	"github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterStorefront(rg *gin.RouterGroup) {
	rg.POST("/storefront/returns", h.request)
}

func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.GET("/admin/returns", h.list)
	rg.POST("/admin/returns/:id/approve", h.approve)
	rg.POST("/admin/returns/:id/reject", h.reject)
	rg.POST("/admin/returns/:id/refund", h.refund)
}

type requestReq struct {
	OrderID string `json:"order_id" binding:"required,uuid"`
	Reason  string `json:"reason" binding:"required"`
	Lines   []struct {
		OrderLineID string `json:"order_line_id" binding:"required,uuid"`
		Qty         int    `json:"qty" binding:"required,gt=0"`
		Restock     bool   `json:"restock"`
	} `json:"lines" binding:"required,min=1,dive"`
}

func (h *Handler) request(c *gin.Context) {
	var req requestReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	orderID, _ := uuid.Parse(req.OrderID)
	principal, ok := auth.PrincipalFrom(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "authentication required"})
		return
	}
	in := app.RequestInput{OrderID: orderID, Reason: req.Reason, ActorID: principal.UserID}
	for _, l := range req.Lines {
		olID, _ := uuid.Parse(l.OrderLineID)
		in.Lines = append(in.Lines, domain.Line{OrderLineID: olID, Qty: l.Qty, Restock: l.Restock})
	}
	rr, err := h.svc.Request(c.Request.Context(), in)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, dto(rr))
}

func (h *Handler) list(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	items, total, err := h.svc.List(c.Request.Context(), c.Query("status"), page, 25)
	if err != nil {
		mapErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, rr := range items {
		out = append(out, dto(rr))
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "page": gin.H{"total": total, "page": page, "per_page": 25}})
}

type approveReq struct {
	RefundAmount int64  `json:"refund_amount" binding:"required,gt=0"`
	Currency     string `json:"currency" binding:"required,len=3"`
}

func (h *Handler) approve(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var req approveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	in := app.ApproveInput{ReturnID: id, RefundAmount: req.RefundAmount, Currency: req.Currency}
	if p, ok := auth.PrincipalFrom(c); ok {
		uid := p.UserID
		in.ApprovedBy = &uid
	}
	rr, err := h.svc.Approve(c.Request.Context(), in)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto(rr))
}

func (h *Handler) reject(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var actorID *uuid.UUID
	if principal, ok := auth.PrincipalFrom(c); ok {
		actorID = &principal.UserID
	}
	rr, err := h.svc.Reject(c.Request.Context(), id, actorID)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto(rr))
}

func (h *Handler) refund(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	var actorID *uuid.UUID
	if principal, ok := auth.PrincipalFrom(c); ok {
		actorID = &principal.UserID
	}
	rr, err := h.svc.Refund(c.Request.Context(), id, actorID)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, dto(rr))
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return uuid.Nil, false
	}
	return id, true
}

func mapErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrReturnNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
	case errors.Is(err, domain.ErrIllegalTransition):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"code": "illegal_transition", "message": err.Error()})
	case errors.Is(err, domain.ErrNoLines):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "no_lines", "message": err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": err.Error()})
	default:
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "an unexpected error occurred"})
	}
}

func dto(r domain.ReturnRequest) gin.H {
	return gin.H{
		"id": r.ID, "order_id": r.OrderID, "status": r.Status,
		"order_number": r.OrderNumber, "reason": r.Reason, "refund_amount": r.RefundAmount,
		"currency": r.Currency, "created_at": r.CreatedAt,
	}
}
