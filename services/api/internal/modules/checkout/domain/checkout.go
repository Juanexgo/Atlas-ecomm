// Package domain holds the Checkout bounded context: checkout sessions, pricing,
// coupon application, and the ports it needs from other contexts (stock reservation,
// price book). Pure Go — it imports no other module.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrEmptyCart         = errors.New("cart is empty")
	ErrSKUUnpriced       = errors.New("a sku has no price")
	ErrInsufficientStock = errors.New("insufficient available stock")
	ErrCouponInvalid     = errors.New("coupon is invalid or expired")
	ErrCouponMinTotal    = errors.New("subtotal below coupon minimum")
	ErrSessionNotFound   = errors.New("checkout session not found")
	ErrForbidden         = errors.New("checkout session does not belong to this user")
)

type Money struct {
	Amount   int64
	Currency string
}

// LineItem is a requested purchase line (from the cart).
type LineItem struct {
	SKUID uuid.UUID
	Qty   int
}

// PricedLine is a line after the price book resolves unit prices.
type PricedLine struct {
	SKUID     uuid.UUID
	UnitPrice int64
	Qty       int
	LineTotal int64
}

type SessionStatus string

const (
	StatusOpen      SessionStatus = "open"
	StatusCompleted SessionStatus = "completed"
	StatusExpired   SessionStatus = "expired"
	StatusCancelled SessionStatus = "cancelled"
)

// CheckoutSession is the aggregate: a priced, reserved basket with a TTL.
type CheckoutSession struct {
	ID        uuid.UUID
	UserID    *uuid.UUID
	Status    SessionStatus
	Lines     []PricedLine
	CouponID  *uuid.UUID
	Subtotal  int64
	Discount  int64
	Total     int64
	Currency  string
	ExpiresAt time.Time
	CreatedAt time.Time
}

type DiscountKind string

const (
	DiscountPercentage DiscountKind = "percentage"
	DiscountFixed      DiscountKind = "fixed"
)

// Coupon is a value object owned conceptually by promotions but read here.
type Coupon struct {
	ID          uuid.UUID
	Code        string
	Kind        DiscountKind
	Value       int64 // percent (0..100) for percentage, minor units for fixed
	MinSubtotal int64
	ExpiresAt   *time.Time
	Active      bool
}

// Discount computes the discount amount for a subtotal, clamped to [0, subtotal].
func (c Coupon) Discount(subtotal int64, now time.Time) (int64, error) {
	if !c.Active || (c.ExpiresAt != nil && now.After(*c.ExpiresAt)) {
		return 0, ErrCouponInvalid
	}
	if subtotal < c.MinSubtotal {
		return 0, ErrCouponMinTotal
	}
	var d int64
	switch c.Kind {
	case DiscountPercentage:
		d = subtotal * c.Value / 100
	case DiscountFixed:
		d = c.Value
	default:
		return 0, ErrCouponInvalid
	}
	if d > subtotal {
		d = subtotal
	}
	return d, nil
}

// ── Ports ───────────────────────────────────────────────────────────────────

// Reserver is satisfied by the Inventory context (via an adapter in the
// composition root). Checkout never imports inventory directly.
type Reserver interface {
	Reserve(ctx context.Context, refType string, refID uuid.UUID, lines []ReserveLine) error
	Release(ctx context.Context, refType string, refID uuid.UUID) error
}

type ReserveLine struct {
	SKUID uuid.UUID
	Qty   int
}

// PriceBook resolves current unit prices for SKUs (read from the catalog tables).
type PriceBook interface {
	PriceOf(ctx context.Context, skuIDs []uuid.UUID) (map[uuid.UUID]Money, error)
}

type CouponBook interface {
	FindByCode(ctx context.Context, code string) (Coupon, error)
}

type Repository interface {
	Save(ctx context.Context, s CheckoutSession) error
	ByID(ctx context.Context, id uuid.UUID) (CheckoutSession, error)
	SetStatus(ctx context.Context, id uuid.UUID, status SessionStatus) error
}

// ── Domain events ─────────────────────────────────────────────────────────
type CheckoutStarted struct {
	SessionID uuid.UUID
	Total     int64
}

func (CheckoutStarted) Topic() string { return "checkout.started" }
