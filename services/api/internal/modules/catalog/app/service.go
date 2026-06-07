// Package app holds Catalog use cases. Read side (List/Get) uses CQRS-style read
// models; the write side (CreateProduct) goes through the aggregate + emits events.
package app

import (
	"context"
	"strings"

	"github.com/atlas-commerce/api/internal/modules/catalog/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

type Service struct {
	repo   domain.Repository
	search domain.SearchIndex
	bus    *events.Bus
}

func NewService(repo domain.Repository, search domain.SearchIndex, bus *events.Bus) *Service {
	return &Service{repo: repo, search: search, bus: bus}
}

// ── Read side ─────────────────────────────────────────────────────────────

type ListResult struct {
	Items   []domain.Product
	Total   int
	Page    int
	PerPage int
}

// List returns a page of products. If a text query is present and a search index
// is available, it resolves matching IDs via Meilisearch then hydrates from the DB
// (search ranks; the DB is the source of truth for price/availability).
func (s *Service) List(ctx context.Context, q domain.ListQuery) (ListResult, error) {
	q.Normalize()
	if text := strings.TrimSpace(q.Text); text != "" && s.search != nil {
		ids, err := s.search.Search(ctx, text, q.Category, q.PerPage)
		if err == nil { // search is best-effort; fall back to DB filter on error
			q.IDs = ids
			q.Text = "" // already applied via IDs
		}
	}
	items, total, err := s.repo.List(ctx, q)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{Items: items, Total: total, Page: q.Page, PerPage: q.PerPage}, nil
}

func (s *Service) GetBySlug(ctx context.Context, slug string) (domain.Product, error) {
	return s.repo.BySlug(ctx, slug)
}

// ── Write side ────────────────────────────────────────────────────────────

type CreateProductInput struct {
	Title, Slug, Description string
	Brand, Category          *string
	Images                   []string
	Variants                 []domain.Variant
	ActorID                  *uuid.UUID
}

func (s *Service) CreateProduct(ctx context.Context, in CreateProductInput) (uuid.UUID, error) {
	if _, err := s.repo.BySlug(ctx, in.Slug); err == nil {
		return uuid.Nil, domain.ErrSlugTaken
	}
	id := uuid.New()
	p := domain.Product{
		ID: id, Title: in.Title, Slug: in.Slug, Description: in.Description,
		Brand: in.Brand, Category: in.Category, Status: "active", Images: in.Images,
	}
	if err := s.repo.Create(ctx, p, in.Variants); err != nil {
		return uuid.Nil, err
	}
	// Index for search (best-effort) and announce.
	if s.search != nil {
		_ = s.search.Index(ctx, []domain.SearchDoc{{
			ID: id.String(), Title: in.Title, Slug: in.Slug,
			Brand: deref(in.Brand), Category: deref(in.Category),
		}})
	}
	s.bus.Publish(ctx, domain.ProductCreated{ProductID: id, Slug: in.Slug, ActorID: in.ActorID})
	return id, nil
}

func (s *Service) ArchiveProduct(ctx context.Context, id uuid.UUID, actorID *uuid.UUID) error {
	if err := s.repo.Archive(ctx, id); err != nil {
		return err
	}
	s.bus.Publish(ctx, domain.ProductArchived{ProductID: id, ActorID: actorID})
	return nil
}

func (s *Service) UpdateProduct(ctx context.Context, in domain.ProductUpdate) error {
	if err := s.repo.Update(ctx, in); err != nil {
		return err
	}
	if s.search != nil {
		_ = s.search.Index(ctx, []domain.SearchDoc{{
			ID: in.ID.String(), Title: in.Title, Slug: in.Slug,
			Brand: deref(in.Brand), Category: deref(in.Category),
		}})
	}
	s.bus.Publish(ctx, domain.ProductUpdated{ProductID: in.ID, Slug: in.Slug, ActorID: in.ActorID})
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
