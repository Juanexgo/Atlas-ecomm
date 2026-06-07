// Package domain holds the Catalog bounded context: products, variants, SKUs,
// categories, brands. Pure Go. Money is integer minor units + currency.
package domain

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var (
	ErrProductNotFound = errors.New("product not found")
	ErrSlugTaken       = errors.New("slug already in use")
)

// Money mirrors the platform convention (minor units + ISO currency).
type Money struct {
	Amount   int64
	Currency string
}

type SKU struct {
	ID            uuid.UUID
	Code          string
	Price         Money
	CompareAt     *Money
	Available     int // available_to_sell, projected from the inventory context
	InitialStock  int
	ReorderPoint  int
	WarehouseCode string
}

type Variant struct {
	ID         uuid.UUID
	Title      string
	Attributes map[string]string
	SKUs       []SKU
}

// Product is the aggregate root of the catalog.
type Product struct {
	ID          uuid.UUID
	Title       string
	Slug        string
	Description string
	Brand       *string
	Category    *string
	Status      string
	Images      []string
	Variants    []Variant
	Rating      *float64
}

// Query filters for product listing (read side / CQRS).
type ListQuery struct {
	Text     string
	Category string
	Page     int
	PerPage  int
	// IDs, when non-nil, restricts results to these (used by search → DB hydrate).
	IDs []uuid.UUID
}

func (q *ListQuery) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PerPage < 1 || q.PerPage > 60 {
		q.PerPage = 24
	}
}

// ── Ports ───────────────────────────────────────────────────────────────────

type Repository interface {
	List(ctx context.Context, q ListQuery) (items []Product, total int, err error)
	BySlug(ctx context.Context, slug string) (Product, error)
	Create(ctx context.Context, p Product, variants []Variant) error
	Update(ctx context.Context, in ProductUpdate) error
	Archive(ctx context.Context, id uuid.UUID) error
}

type ProductUpdate struct {
	ID           uuid.UUID
	Title        string
	Slug         string
	Description  string
	Brand        *string
	Category     *string
	Image        string
	SKUID        *uuid.UUID
	Price        *Money
	CompareAt    *Money
	CompareAtSet bool
	ActorID      *uuid.UUID
}

// SearchIndex is the Meilisearch port. The catalog never imports the Meili client;
// infra provides the adapter (and a no-op for environments without search).
type SearchIndex interface {
	Index(ctx context.Context, docs []SearchDoc) error
	Search(ctx context.Context, text, category string, limit int) ([]uuid.UUID, error)
}

type SearchDoc struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Slug     string   `json:"slug"`
	Brand    string   `json:"brand"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
}

// ── Domain events ─────────────────────────────────────────────────────────
type ProductCreated struct {
	ProductID uuid.UUID
	Slug      string
	ActorID   *uuid.UUID
}

func (ProductCreated) Topic() string { return "catalog.product_created" }

type ProductUpdated struct {
	ProductID uuid.UUID
	Slug      string
	ActorID   *uuid.UUID
}

func (ProductUpdated) Topic() string { return "catalog.product_updated" }

type ProductArchived struct {
	ProductID uuid.UUID
	ActorID   *uuid.UUID
}

func (ProductArchived) Topic() string { return "catalog.product_archived" }
