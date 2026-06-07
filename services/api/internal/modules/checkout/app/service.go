// Package app holds Checkout use cases. StartCheckout is the heart of the flow:
// price → (apply coupon) → reserve stock → persist session with TTL. If reservation
// fails, nothing is persisted (no partial state). Cancel releases the held stock.
package app

import (
	"context"
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/checkout/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

const refTypeCheckout = "checkout_session"

type Service struct {
	repo     domain.Repository
	prices   domain.PriceBook
	coupons  domain.CouponBook
	reserver domain.Reserver
	bus      *events.Bus
	clock    func() time.Time
	ttl      time.Duration
}

func NewService(
	repo domain.Repository, prices domain.PriceBook, coupons domain.CouponBook,
	reserver domain.Reserver, bus *events.Bus, clock func() time.Time, ttl time.Duration,
) *Service {
	return &Service{repo: repo, prices: prices, coupons: coupons,
		reserver: reserver, bus: bus, clock: clock, ttl: ttl}
}

type StartInput struct {
	UserID     *uuid.UUID
	Items      []domain.LineItem
	CouponCode string
}

func (s *Service) Start(ctx context.Context, in StartInput) (domain.CheckoutSession, error) {
	if len(in.Items) == 0 {
		return domain.CheckoutSession{}, domain.ErrEmptyCart
	}

	// 1. Price the lines from the catalog price book.
	skuIDs := make([]uuid.UUID, 0, len(in.Items))
	for _, it := range in.Items {
		skuIDs = append(skuIDs, it.SKUID)
	}
	prices, err := s.prices.PriceOf(ctx, skuIDs)
	if err != nil {
		return domain.CheckoutSession{}, err
	}

	now := s.clock()
	sess := domain.CheckoutSession{
		ID: uuid.New(), UserID: in.UserID, Status: domain.StatusOpen,
		ExpiresAt: now.Add(s.ttl), CreatedAt: now,
	}
	var subtotal int64
	for _, it := range in.Items {
		p, ok := prices[it.SKUID]
		if !ok {
			return domain.CheckoutSession{}, domain.ErrSKUUnpriced
		}
		lt := p.Amount * int64(it.Qty)
		subtotal += lt
		sess.Currency = p.Currency
		sess.Lines = append(sess.Lines, domain.PricedLine{
			SKUID: it.SKUID, UnitPrice: p.Amount, Qty: it.Qty, LineTotal: lt,
		})
	}
	sess.Subtotal = subtotal

	// 2. Optional coupon.
	if code := strings.TrimSpace(in.CouponCode); code != "" {
		coupon, err := s.coupons.FindByCode(ctx, code)
		if err != nil {
			return domain.CheckoutSession{}, domain.ErrCouponInvalid
		}
		discount, err := coupon.Discount(subtotal, now)
		if err != nil {
			return domain.CheckoutSession{}, err
		}
		sess.CouponID = &coupon.ID
		sess.Discount = discount
	}
	sess.Total = sess.Subtotal - sess.Discount

	// 3. Reserve stock (oversell-safe, via the inventory port). On failure, abort
	//    with NO persisted session — the caller sees the conflict and retries.
	reserveLines := make([]domain.ReserveLine, 0, len(in.Items))
	for _, it := range in.Items {
		reserveLines = append(reserveLines, domain.ReserveLine{SKUID: it.SKUID, Qty: it.Qty})
	}
	if err := s.reserver.Reserve(ctx, refTypeCheckout, sess.ID, reserveLines); err != nil {
		return domain.CheckoutSession{}, err
	}

	// 4. Persist. If this fails, release what we held to avoid orphan reservations.
	if err := s.repo.Save(ctx, sess); err != nil {
		_ = s.reserver.Release(ctx, refTypeCheckout, sess.ID)
		return domain.CheckoutSession{}, err
	}

	s.bus.Publish(ctx, domain.CheckoutStarted{SessionID: sess.ID, Total: sess.Total})
	return sess, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (domain.CheckoutSession, error) {
	return s.repo.ByID(ctx, id)
}

// Complete marks a session completed (called by Orders after a successful placement).
func (s *Service) Complete(ctx context.Context, id uuid.UUID) error {
	return s.repo.SetStatus(ctx, id, domain.StatusCompleted)
}

// Cancel releases held stock and marks the session cancelled (idempotent-ish).
func (s *Service) Cancel(ctx context.Context, id uuid.UUID) error {
	if err := s.reserver.Release(ctx, refTypeCheckout, id); err != nil {
		return err
	}
	return s.repo.SetStatus(ctx, id, domain.StatusCancelled)
}
