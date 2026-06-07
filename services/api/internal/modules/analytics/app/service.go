// Package app holds the executive Analytics read models. This is pure CQRS: it
// reads purpose-built aggregate queries, never the write-side order aggregates.
package app

import "context"

type TopProduct struct {
	Title string `json:"title"`
	Units int    `json:"units"`
}

type LowStock struct {
	SKU       string `json:"sku"`
	Available int    `json:"available"`
}

type Overview struct {
	Revenue        Money        `json:"revenue"`
	Orders         int          `json:"orders"`
	AOV            Money        `json:"aov"`
	ReturnRate     float64      `json:"return_rate"`
	CustomerGrowth float64      `json:"customer_growth"`
	TopProducts    []TopProduct `json:"top_products"`
	LowInventory   []LowStock   `json:"low_inventory_products"`
}

type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// Reader is the analytics query port (implemented in infra over PostgreSQL).
type Reader interface {
	Overview(ctx context.Context) (Overview, error)
}

type Service struct{ reader Reader }

func NewService(reader Reader) *Service { return &Service{reader: reader} }

func (s *Service) Overview(ctx context.Context) (Overview, error) { return s.reader.Overview(ctx) }
