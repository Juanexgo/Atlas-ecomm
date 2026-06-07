// Package app holds Orders use cases: PlaceOrder (from a checkout session) and
// Transition (FSM-guarded). PlaceOrder is the saga that turns held stock into a
// sale and an order: commit inventory → capture payment → create order → close checkout.
package app

import (
	"context"
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

const refTypeCheckout = "checkout_session"

type Service struct {
	repo      domain.Repository
	committer domain.Committer
	checkout  domain.Checkout
	payments  domain.PaymentGateway
	bus       *events.Bus
	clock     func() time.Time
}

func NewService(
	repo domain.Repository, committer domain.Committer, checkout domain.Checkout,
	payments domain.PaymentGateway, bus *events.Bus, clock func() time.Time,
) *Service {
	return &Service{repo: repo, committer: committer, checkout: checkout,
		payments: payments, bus: bus, clock: clock}
}

type PlaceInput struct {
	CheckoutSessionID uuid.UUID
	ActorID           *uuid.UUID
}

// Place converts an open checkout session into an order.
func (s *Service) Place(ctx context.Context, in PlaceInput) (domain.Order, error) {
	view, err := s.checkout.Load(ctx, in.CheckoutSessionID)
	if err != nil {
		return domain.Order{}, err
	}
	if view.Status != "open" {
		return domain.Order{}, domain.ErrCheckoutNotOpen
	}
	if in.ActorID != nil && (view.UserID == nil || *view.UserID != *in.ActorID) {
		return domain.Order{}, domain.ErrForbidden
	}

	now := s.clock()
	number, err := s.repo.NextNumber(ctx)
	if err != nil {
		return domain.Order{}, err
	}

	order := domain.Order{
		ID: uuid.New(), Number: number, UserID: view.UserID, Status: domain.StatusCreated,
		Subtotal: view.Subtotal, Discount: view.Discount, Total: view.Total,
		Currency: view.Currency, CouponID: view.CouponID, Version: 1, PlacedAt: now,
	}
	for _, l := range view.Lines {
		order.Lines = append(order.Lines, domain.OrderLine{
			SKUID: l.SKUID, UnitPrice: l.UnitPrice, Qty: l.Qty, LineTotal: l.UnitPrice * int64(l.Qty),
		})
	}

	// 1. Commit the held stock (held→committed, on_hand decremented). Oversell-safe
	//    because the stock was already reserved at checkout start.
	if err := s.committer.Commit(ctx, refTypeCheckout, in.CheckoutSessionID); err != nil {
		return domain.Order{}, err
	}

	// 2. Persist order + its first timeline entry ("created"). Must happen BEFORE
	//    payment capture, since payments.order_id has a FK to orders(id).
	first := domain.TimelineEntry{To: domain.StatusCreated, Note: "order placed", ActorID: in.ActorID, CreatedAt: now}
	if err := s.repo.Create(ctx, order, first); err != nil {
		return domain.Order{}, err
	}

	// 3. Capture payment (mock, idempotent on the session id).
	if err := s.payments.Capture(ctx, order.ID, order.Total, order.Currency, "order-"+in.CheckoutSessionID.String()); err != nil {
		return domain.Order{}, err
	}

	// 4. Close the checkout session.
	_ = s.checkout.MarkCompleted(ctx, in.CheckoutSessionID)

	s.bus.Publish(ctx, domain.OrderPlaced{OrderID: order.ID, UserID: order.UserID, Total: order.Total})
	return order, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	return s.repo.ByID(ctx, id)
}

func (s *Service) List(ctx context.Context, status string, page, perPage int) ([]domain.Order, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	return s.repo.List(ctx, status, page, perPage)
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID, page, perPage int) ([]domain.Order, int, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 25
	}
	return s.repo.ListByUser(ctx, userID, page, perPage)
}

func (s *Service) OwnedBy(ctx context.Context, orderID, userID uuid.UUID) (bool, error) {
	order, err := s.repo.ByID(ctx, orderID)
	if err != nil {
		return false, err
	}
	return order.UserID != nil && *order.UserID == userID, nil
}

func (s *Service) AddNote(ctx context.Context, orderID uuid.UUID, note string, actorID *uuid.UUID) (domain.Order, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return domain.Order{}, domain.ErrNoteRequired
	}
	order, err := s.repo.ByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	current := order.Status
	if err := s.repo.AppendNote(ctx, orderID, domain.TimelineEntry{
		From: &current, To: current, Note: note, ActorID: actorID, CreatedAt: s.clock(),
	}); err != nil {
		return domain.Order{}, err
	}
	return s.repo.ByID(ctx, orderID)
}

type TransitionInput struct {
	OrderID uuid.UUID
	To      domain.Status
	Note    string
	ActorID *uuid.UUID
}

// Transition moves the order through its FSM, rejecting illegal moves, and records
// the change on the immutable timeline.
func (s *Service) Transition(ctx context.Context, in TransitionInput) (domain.Order, error) {
	order, err := s.repo.ByID(ctx, in.OrderID)
	if err != nil {
		return domain.Order{}, err
	}
	if !domain.CanTransition(order.Status, in.To) {
		return domain.Order{}, domain.ErrIllegalTransition
	}
	now := s.clock()
	from := order.Status
	entry := domain.TimelineEntry{From: &from, To: in.To, Note: in.Note, ActorID: in.ActorID, CreatedAt: now}
	if err := s.repo.Transition(ctx, order.ID, in.To, entry, order.Version); err != nil {
		return domain.Order{}, err
	}
	s.bus.Publish(ctx, domain.OrderStateChanged{OrderID: order.ID, From: from, To: in.To, ActorID: in.ActorID})
	return s.repo.ByID(ctx, order.ID)
}
