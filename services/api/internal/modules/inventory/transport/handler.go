// Package transport is the HTTP edge for Inventory. It maps HTTP<->DTO, validates
// input, and delegates to the app service. Zero business logic lives here.
package transport

import (
	"net/http"

	"github.com/atlas-commerce/api/internal/modules/inventory/app"
	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(rg *gin.RouterGroup) {
	rg.POST("/inventory/reserve", h.reserve)
	rg.POST("/inventory/release/:refID", h.release)
	rg.GET("/admin/inventory", h.list)
	rg.POST("/admin/inventory/:skuID/adjustments", h.adjust)
	rg.GET("/admin/inventory/warehouses", h.warehouses)
	rg.GET("/admin/inventory/transfers", h.transfers)
	rg.POST("/admin/inventory/transfers", h.createTransfer)
	rg.POST("/admin/inventory/transfers/:id/receive", h.receiveTransfer)
}

func (h *Handler) list(c *gin.Context) {
	levels, err := h.svc.List(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": levels})
}

type adjustReq struct {
	WarehouseID string `json:"warehouse_id" binding:"required,uuid"`
	QtyDelta    int    `json:"qty_delta" binding:"required"`
}

func (h *Handler) adjust(c *gin.Context) {
	skuID, err := uuid.Parse(c.Param("skuID"))
	if err != nil {
		httpx.FailValidation(c, err)
		return
	}
	var req adjustReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.FailValidation(c, err)
		return
	}
	warehouseID, _ := uuid.Parse(req.WarehouseID)
	in := app.AdjustInput{SKUID: skuID, WarehouseID: warehouseID, QtyDelta: req.QtyDelta}
	if principal, ok := auth.PrincipalFrom(c); ok {
		in.ActorID = &principal.UserID
	}
	if err := h.svc.Adjust(c.Request.Context(), in); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type reserveReq struct {
	RefType string `json:"ref_type" binding:"required,oneof=checkout_session order"`
	RefID   string `json:"ref_id" binding:"required,uuid"`
	Lines   []struct {
		SKUID string `json:"sku_id" binding:"required,uuid"`
		Qty   int    `json:"qty" binding:"required,gt=0"`
	} `json:"lines" binding:"required,min=1,dive"`
}

func (h *Handler) reserve(c *gin.Context) {
	var req reserveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.FailValidation(c, err)
		return
	}
	refID, _ := uuid.Parse(req.RefID)
	in := app.ReserveInput{RefType: req.RefType, RefID: refID}
	for _, l := range req.Lines {
		skuID, _ := uuid.Parse(l.SKUID)
		in.Lines = append(in.Lines, domain.ReserveLine{SKUID: skuID, Qty: l.Qty})
	}
	res, err := h.svc.Reserve(c.Request.Context(), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"reservations": res})
}

func (h *Handler) release(c *gin.Context) {
	refID, err := uuid.Parse(c.Param("refID"))
	if err != nil {
		httpx.FailValidation(c, err)
		return
	}
	refType := c.DefaultQuery("ref_type", "checkout_session")
	if err := h.svc.Release(c.Request.Context(), refType, refID); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) warehouses(c *gin.Context) {
	items, err := h.svc.ListWarehouses(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *Handler) transfers(c *gin.Context) {
	items, err := h.svc.ListTransfers(c.Request.Context())
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

type transferReq struct {
	FromWarehouseID string `json:"from_warehouse_id" binding:"required,uuid"`
	ToWarehouseID   string `json:"to_warehouse_id" binding:"required,uuid"`
	SKUID           string `json:"sku_id" binding:"required,uuid"`
	Qty             int    `json:"qty" binding:"required,gt=0"`
}

func (h *Handler) createTransfer(c *gin.Context) {
	var req transferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.FailValidation(c, err)
		return
	}
	fromID, _ := uuid.Parse(req.FromWarehouseID)
	toID, _ := uuid.Parse(req.ToWarehouseID)
	skuID, _ := uuid.Parse(req.SKUID)
	in := app.CreateTransferInput{FromWarehouseID: fromID, ToWarehouseID: toID, SKUID: skuID, Qty: req.Qty}
	if principal, ok := auth.PrincipalFrom(c); ok {
		in.ActorID = &principal.UserID
	}
	transfer, err := h.svc.CreateTransfer(c.Request.Context(), in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, transfer)
}

func (h *Handler) receiveTransfer(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.FailValidation(c, err)
		return
	}
	var actorID *uuid.UUID
	if principal, ok := auth.PrincipalFrom(c); ok {
		actorID = &principal.UserID
	}
	transfer, err := h.svc.ReceiveTransfer(c.Request.Context(), id, actorID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, transfer)
}
