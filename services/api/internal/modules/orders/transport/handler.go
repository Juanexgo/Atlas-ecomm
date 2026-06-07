// Package transport is the HTTP edge for Orders: storefront placement + reads,
// admin list + FSM transitions.
package transport

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/atlas-commerce/api/internal/modules/orders/app"
	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) RegisterStorefront(rg *gin.RouterGroup) {
	rg.GET("/storefront/orders", h.listStorefront)
	rg.GET("/storefront/orders/:id", h.getStorefront)
}

func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.GET("/admin/orders", h.list)
	rg.GET("/admin/orders/:id", h.getAdmin)
	rg.POST("/admin/orders/:id/transition", h.transition)
	rg.POST("/admin/orders/:id/notes", h.addNote)
}

func (h *Handler) getStorefront(c *gin.Context) { h.get(c, true) }
func (h *Handler) getAdmin(c *gin.Context)      { h.get(c, false) }

func (h *Handler) get(c *gin.Context, requireOwner bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	order, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		mapErr(c, err)
		return
	}
	if requireOwner && !ownsOrder(c, order) {
		mapErr(c, domain.ErrForbidden)
		return
	}
	c.JSON(http.StatusOK, toDTO(order))
}

func (h *Handler) list(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	items, total, err := h.svc.List(c.Request.Context(), c.Query("status"), page, 25)
	if err != nil {
		mapErr(c, err)
		return
	}
	out := toListDTO(items)
	c.JSON(http.StatusOK, gin.H{"items": out, "page": gin.H{"total": total, "page": page, "per_page": 25}})
}

func (h *Handler) listStorefront(c *gin.Context) {
	principal, ok := auth.PrincipalFrom(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "authentication required"})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	items, total, err := h.svc.ListForUser(c.Request.Context(), principal.UserID, page, 25)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": toListDTO(items), "page": gin.H{"total": total, "page": page, "per_page": 25}})
}

func toListDTO(items []domain.Order) []gin.H {
	out := make([]gin.H, 0, len(items))
	for _, o := range items {
		out = append(out, gin.H{
			"id": o.ID, "number": o.Number, "status": o.Status,
			"total": gin.H{"amount": o.Total, "currency": o.Currency}, "placed_at": o.PlacedAt,
		})
	}
	return out
}

type transitionReq struct {
	To   string `json:"to" binding:"required"`
	Note string `json:"note"`
}

func (h *Handler) transition(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	var req transitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	in := app.TransitionInput{OrderID: id, To: domain.Status(req.To), Note: req.Note}
	if p, ok := auth.PrincipalFrom(c); ok {
		uid := p.UserID
		in.ActorID = &uid
	}
	order, err := h.svc.Transition(c.Request.Context(), in)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toDTO(order))
}

type noteReq struct {
	Note string `json:"note" binding:"required"`
}

func (h *Handler) addNote(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	var req noteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	var actorID *uuid.UUID
	if p, ok := auth.PrincipalFrom(c); ok {
		actorID = &p.UserID
	}
	order, err := h.svc.AddNote(c.Request.Context(), id, req.Note, actorID)
	if err != nil {
		mapErr(c, err)
		return
	}
	c.JSON(http.StatusOK, toDTO(order))
}

func mapErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrOrderNotFound):
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
	case errors.Is(err, domain.ErrIllegalTransition):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"code": "illegal_transition", "message": err.Error()})
	case errors.Is(err, domain.ErrCheckoutNotOpen):
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "checkout_not_open", "message": err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": err.Error()})
	case errors.Is(err, domain.ErrNoteRequired):
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "note_required", "message": err.Error()})
	default:
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "an unexpected error occurred"})
	}
}

func ownsOrder(c *gin.Context, order domain.Order) bool {
	principal, ok := auth.PrincipalFrom(c)
	return ok && order.UserID != nil && *order.UserID == principal.UserID
}

// ── DTO (matches openapi.yaml Order) ───────────────────────────────────────
func toDTO(o domain.Order) gin.H {
	lines := make([]gin.H, 0, len(o.Lines))
	for _, l := range o.Lines {
		lines = append(lines, gin.H{
			"id": l.ID, "sku": l.SKUSnapshot, "title": l.TitleSnapshot, "qty": l.Qty,
			"unit_price": gin.H{"amount": l.UnitPrice, "currency": o.Currency},
		})
	}
	timeline := make([]gin.H, 0, len(o.Timeline))
	for _, e := range o.Timeline {
		var from any
		if e.From != nil {
			from = *e.From
		}
		timeline = append(timeline, gin.H{
			"from_status": from, "to_status": e.To, "note": e.Note, "created_at": e.CreatedAt,
		})
	}
	return gin.H{
		"id": o.ID, "number": o.Number, "status": o.Status,
		"total":     gin.H{"amount": o.Total, "currency": o.Currency},
		"lines":     lines,
		"timeline":  timeline,
		"placed_at": o.PlacedAt,
	}
}
