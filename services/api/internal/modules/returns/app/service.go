// Package app holds the Returns use cases: request → approve/reject → refund.
// Refund triggers a payment refund and restocks any lines flagged for restock.
package app

import (
	"context"
	"time"

	"github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

type Service struct {
	repo      domain.Repository
	refunder  domain.Refunder
	restocker domain.Restocker
	orders    domain.OrderAuthorizer
	bus       *events.Bus
	clock     func() time.Time
}

func NewService(repo domain.Repository, refunder domain.Refunder, restocker domain.Restocker, orders domain.OrderAuthorizer, bus *events.Bus, clock func() time.Time) *Service {
	return &Service{repo: repo, refunder: refunder, restocker: restocker, orders: orders, bus: bus, clock: clock}
}

type RequestInput struct {
	OrderID uuid.UUID
	Reason  string
	Lines   []domain.Line
	ActorID uuid.UUID
}

func (s *Service) Request(ctx context.Context, in RequestInput) (domain.ReturnRequest, error) {
	if len(in.Lines) == 0 {
		return domain.ReturnRequest{}, domain.ErrNoLines
	}
	if s.orders != nil {
		ok, err := s.orders.OwnedBy(ctx, in.OrderID, in.ActorID)
		if err != nil {
			return domain.ReturnRequest{}, err
		}
		if !ok {
			return domain.ReturnRequest{}, domain.ErrForbidden
		}
	}
	r := domain.ReturnRequest{
		ID: uuid.New(), OrderID: in.OrderID, Status: domain.StatusRequested,
		Reason: in.Reason, Lines: in.Lines, CreatedAt: s.clock(),
	}
	for i := range r.Lines {
		if r.Lines[i].ID == uuid.Nil {
			r.Lines[i].ID = uuid.New()
		}
	}
	if err := s.repo.Create(ctx, r); err != nil {
		return domain.ReturnRequest{}, err
	}
	s.bus.Publish(ctx, domain.ReturnRequested{ReturnID: r.ID, OrderID: r.OrderID, ActorID: &in.ActorID})
	return r, nil
}

type ApproveInput struct {
	ReturnID     uuid.UUID
	RefundAmount int64
	Currency     string
	ApprovedBy   *uuid.UUID
}

func (s *Service) Approve(ctx context.Context, in ApproveInput) (domain.ReturnRequest, error) {
	r, err := s.repo.ByID(ctx, in.ReturnID)
	if err != nil {
		return domain.ReturnRequest{}, err
	}
	if !domain.CanTransition(r.Status, domain.StatusApproved) {
		return domain.ReturnRequest{}, domain.ErrIllegalTransition
	}
	r.Status = domain.StatusApproved
	r.RefundAmount = in.RefundAmount
	r.Currency = in.Currency
	r.ApprovedBy = in.ApprovedBy
	if err := s.repo.Update(ctx, r); err != nil {
		return domain.ReturnRequest{}, err
	}
	s.bus.Publish(ctx, domain.ReturnApproved{ReturnID: r.ID, ActorID: in.ApprovedBy})
	return r, nil
}

func (s *Service) Reject(ctx context.Context, id uuid.UUID, actorID *uuid.UUID) (domain.ReturnRequest, error) {
	r, err := s.repo.ByID(ctx, id)
	if err != nil {
		return domain.ReturnRequest{}, err
	}
	if !domain.CanTransition(r.Status, domain.StatusRejected) {
		return domain.ReturnRequest{}, domain.ErrIllegalTransition
	}
	r.Status = domain.StatusRejected
	if err := s.repo.Update(ctx, r); err != nil {
		return domain.ReturnRequest{}, err
	}
	s.bus.Publish(ctx, domain.ReturnRejected{ReturnID: r.ID, ActorID: actorID})
	return r, nil
}

// Refund issues the refund and restocks flagged lines, then marks the return refunded.
func (s *Service) Refund(ctx context.Context, id uuid.UUID, actorID *uuid.UUID) (domain.ReturnRequest, error) {
	r, err := s.repo.ByID(ctx, id)
	if err != nil {
		return domain.ReturnRequest{}, err
	}
	if !domain.CanTransition(r.Status, domain.StatusRefunded) {
		return domain.ReturnRequest{}, domain.ErrIllegalTransition
	}
	currency := r.Currency
	if currency == "" {
		currency = "USD"
	}
	if err := s.refunder.Refund(ctx, r.OrderID, r.RefundAmount, currency, "refund-"+r.ID.String()); err != nil {
		return domain.ReturnRequest{}, err
	}
	for _, l := range r.Lines {
		if l.Restock {
			if err := s.restocker.Restock(ctx, l.SKUID, l.Qty, r.ID); err != nil {
				return domain.ReturnRequest{}, err
			}
		}
	}
	r.Status = domain.StatusRefunded
	if err := s.repo.Update(ctx, r); err != nil {
		return domain.ReturnRequest{}, err
	}
	s.bus.Publish(ctx, domain.ReturnRefunded{ReturnID: r.ID, Amount: r.RefundAmount, ActorID: actorID})
	return r, nil
}

func (s *Service) ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.ReturnRequest, error) {
	return s.repo.ListByOrder(ctx, orderID)
}

func (s *Service) List(ctx context.Context, status string, page, perPage int) ([]domain.ReturnRequest, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	return s.repo.List(ctx, status, page, perPage)
}
