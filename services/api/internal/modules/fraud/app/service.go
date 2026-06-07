// Package app holds the Fraud use cases: score an order and list scores.
package app

import (
	"context"

	"github.com/atlas-commerce/api/internal/modules/fraud/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
)

type Service struct {
	repo domain.Repository
	bus  *events.Bus
}

func NewService(repo domain.Repository, bus *events.Bus) *Service {
	return &Service{repo: repo, bus: bus}
}

// Score assesses an order, persists the result, and announces it.
func (s *Service) Score(ctx context.Context, a domain.Assessment) (domain.Score, error) {
	score := domain.Compute(a)
	if err := s.repo.Save(ctx, score); err != nil {
		return domain.Score{}, err
	}
	s.bus.Publish(ctx, domain.Scored{OrderID: score.OrderID, Level: score.Level, Score: score.Score})
	return score, nil
}

func (s *Service) List(ctx context.Context, level string) ([]domain.Score, error) {
	return s.repo.List(ctx, level)
}
