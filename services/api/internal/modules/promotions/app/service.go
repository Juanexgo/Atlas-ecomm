// Package app holds Promotions use cases: create/list/deactivate coupons.
package app

import (
	"context"
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/promotions/domain"
	"github.com/google/uuid"
)

type Service struct {
	repo  domain.Repository
	clock func() time.Time
}

func NewService(repo domain.Repository, clock func() time.Time) *Service {
	return &Service{repo: repo, clock: clock}
}

type CreateInput struct {
	Code           string
	Kind           domain.Kind
	Value          int64
	Currency       *string
	MinSubtotal    int64
	MaxRedemptions *int
	StartsAt       *time.Time
	ExpiresAt      *time.Time
}

func (s *Service) Create(ctx context.Context, in CreateInput) (domain.Coupon, error) {
	c := domain.Coupon{
		ID: uuid.New(), Code: strings.ToUpper(strings.TrimSpace(in.Code)), Kind: in.Kind,
		Value: in.Value, Currency: in.Currency, MinSubtotal: in.MinSubtotal,
		MaxRedemptions: in.MaxRedemptions, StartsAt: in.StartsAt, ExpiresAt: in.ExpiresAt,
		Active: true, CreatedAt: s.clock(),
	}
	if err := c.Validate(); err != nil {
		return domain.Coupon{}, err
	}
	exists, err := s.repo.ExistsByCode(ctx, c.Code)
	if err != nil {
		return domain.Coupon{}, err
	}
	if exists {
		return domain.Coupon{}, domain.ErrCodeTaken
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return domain.Coupon{}, err
	}
	return c, nil
}

func (s *Service) List(ctx context.Context) ([]domain.Coupon, error) { return s.repo.List(ctx) }

func (s *Service) Deactivate(ctx context.Context, id uuid.UUID) error {
	return s.repo.Deactivate(ctx, id)
}
