// Package transport is the HTTP edge for Catalog: public storefront reads and
// admin writes. Maps the domain aggregate to the API DTO shape in docs/openapi.yaml.
package transport

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/atlas-commerce/api/internal/modules/catalog/app"
	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

// RegisterStorefront mounts public read endpoints.
func (h *Handler) RegisterStorefront(rg *gin.RouterGroup) {
	rg.GET("/storefront/products", h.list)
	rg.GET("/storefront/products/:slug", h.bySlug)
}

// RegisterAdmin mounts authenticated write endpoints.
func (h *Handler) RegisterAdmin(rg *gin.RouterGroup) {
	rg.POST("/admin/products", h.create)
	rg.PATCH("/admin/products/:id", h.update)
	rg.POST("/admin/products/:id/archive", h.archive)
}

func (h *Handler) list(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	res, err := h.svc.List(c.Request.Context(), domain.ListQuery{
		Text: c.Query("q"), Category: c.Query("category"), Page: page,
	})
	if err != nil {
		internal(c, err)
		return
	}
	items := make([]productDTO, 0, len(res.Items))
	for _, p := range res.Items {
		items = append(items, toDTO(p))
	}
	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"page":  gin.H{"total": res.Total, "page": res.Page, "per_page": res.PerPage},
	})
}

func (h *Handler) bySlug(c *gin.Context) {
	p, err := h.svc.GetBySlug(c.Request.Context(), c.Param("slug"))
	if errors.Is(err, domain.ErrProductNotFound) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": "product not found"})
		return
	}
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusOK, toDTO(p))
}

type createReq struct {
	Title       string   `json:"title" binding:"required"`
	Slug        string   `json:"slug" binding:"required"`
	Description string   `json:"description"`
	Brand       *string  `json:"brand"`
	Category    *string  `json:"category"`
	Images      []string `json:"images"`
	Variants    []struct {
		Title      string            `json:"title" binding:"required"`
		Attributes map[string]string `json:"attributes"`
		SKUs       []struct {
			Code          string `json:"code" binding:"required"`
			Amount        int64  `json:"amount" binding:"required"`
			Currency      string `json:"currency" binding:"required,len=3"`
			CompareAt     *int64 `json:"compare_at"`
			InitialStock  int    `json:"initial_stock" binding:"gte=0"`
			ReorderPoint  int    `json:"reorder_point" binding:"gte=0"`
			WarehouseCode string `json:"warehouse_code"`
		} `json:"skus" binding:"required,min=1,dive"`
	} `json:"variants" binding:"required,min=1,dive"`
}

func (h *Handler) create(c *gin.Context) {
	var req createReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	in := app.CreateProductInput{
		Title: req.Title, Slug: req.Slug, Description: req.Description,
		Brand: req.Brand, Category: req.Category, Images: req.Images,
	}
	if principal, ok := auth.PrincipalFrom(c); ok {
		in.ActorID = &principal.UserID
	}
	for _, v := range req.Variants {
		variant := domain.Variant{Title: v.Title, Attributes: v.Attributes}
		for _, s := range v.SKUs {
			if s.CompareAt != nil && *s.CompareAt <= s.Amount {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "compare_at must be greater than amount"})
				return
			}
			sku := domain.SKU{
				Code: s.Code, Price: domain.Money{Amount: s.Amount, Currency: s.Currency},
				InitialStock: s.InitialStock, ReorderPoint: s.ReorderPoint,
				WarehouseCode: s.WarehouseCode,
			}
			if s.CompareAt != nil {
				sku.CompareAt = &domain.Money{Amount: *s.CompareAt, Currency: s.Currency}
			}
			variant.SKUs = append(variant.SKUs, sku)
		}
		in.Variants = append(in.Variants, variant)
	}
	id, err := h.svc.CreateProduct(c.Request.Context(), in)
	if errors.Is(err, domain.ErrSlugTaken) {
		c.AbortWithStatusJSON(http.StatusConflict, gin.H{"code": "slug_taken", "message": err.Error()})
		return
	}
	if err != nil {
		internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h *Handler) archive(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	var actorID *uuid.UUID
	if principal, ok := auth.PrincipalFrom(c); ok {
		actorID = &principal.UserID
	}
	if err := h.svc.ArchiveProduct(c.Request.Context(), id, actorID); err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
			return
		}
		internal(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type updateReq struct {
	Title          string  `json:"title" binding:"required"`
	Slug           string  `json:"slug" binding:"required"`
	Description    string  `json:"description"`
	Brand          *string `json:"brand"`
	Category       *string `json:"category"`
	Image          string  `json:"image"`
	SKUID          string  `json:"sku_id" binding:"omitempty,uuid"`
	Amount         *int64  `json:"amount"`
	Currency       string  `json:"currency" binding:"omitempty,len=3"`
	CompareAt      *int64  `json:"compare_at"`
	ClearCompareAt bool    `json:"clear_compare_at"`
}

func (h *Handler) update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "bad id"})
		return
	}
	var req updateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": err.Error()})
		return
	}
	in := domain.ProductUpdate{
		ID: id, Title: req.Title, Slug: req.Slug, Description: req.Description,
		Brand: req.Brand, Category: req.Category, Image: req.Image,
	}
	if principal, ok := auth.PrincipalFrom(c); ok {
		in.ActorID = &principal.UserID
	}
	if req.SKUID != "" && req.Amount != nil {
		if req.CompareAt != nil && *req.CompareAt <= *req.Amount {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": "validation_error", "message": "compare_at must be greater than amount"})
			return
		}
		skuID, _ := uuid.Parse(req.SKUID)
		currency := req.Currency
		if currency == "" {
			currency = "USD"
		}
		in.SKUID = &skuID
		in.Price = &domain.Money{Amount: *req.Amount, Currency: currency}
		if req.CompareAt != nil {
			in.CompareAtSet = true
			in.CompareAt = &domain.Money{Amount: *req.CompareAt, Currency: currency}
		} else if req.ClearCompareAt {
			in.CompareAtSet = true
		}
	}
	if err := h.svc.UpdateProduct(c.Request.Context(), in); err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"code": "not_found", "message": err.Error()})
			return
		}
		internal(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func internal(c *gin.Context, _ error) {
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "an unexpected error occurred"})
}

// ── DTO mapping (matches openapi.yaml Product schema) ──────────────────────
type moneyDTO struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}
type skuDTO struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Price     moneyDTO  `json:"price"`
	CompareAt *moneyDTO `json:"compare_at"`
	Available int       `json:"available"`
}
type variantDTO struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Attributes map[string]string `json:"attributes"`
	SKUs       []skuDTO          `json:"skus"`
}
type productDTO struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Slug        string       `json:"slug"`
	Description string       `json:"description"`
	Brand       *string      `json:"brand"`
	Category    *string      `json:"category"`
	Images      []string     `json:"images"`
	Variants    []variantDTO `json:"variants"`
	Rating      *float64     `json:"rating"`
}

func toDTO(p domain.Product) productDTO {
	d := productDTO{
		ID: p.ID.String(), Title: p.Title, Slug: p.Slug, Description: p.Description,
		Brand: p.Brand, Category: p.Category, Images: p.Images, Rating: p.Rating,
	}
	if d.Images == nil {
		d.Images = []string{}
	}
	for _, v := range p.Variants {
		vd := variantDTO{ID: v.ID.String(), Title: v.Title, Attributes: v.Attributes}
		for _, s := range v.SKUs {
			sd := skuDTO{ID: s.ID.String(), Code: s.Code,
				Price: moneyDTO{s.Price.Amount, s.Price.Currency}, Available: s.Available}
			if s.CompareAt != nil {
				sd.CompareAt = &moneyDTO{s.CompareAt.Amount, s.CompareAt.Currency}
			}
			vd.SKUs = append(vd.SKUs, sd)
		}
		d.Variants = append(d.Variants, vd)
	}
	return d
}
