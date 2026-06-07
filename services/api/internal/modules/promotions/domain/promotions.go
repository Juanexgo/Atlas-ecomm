// Package domain holds the Promotions bounded context: coupons and their creation
// rules. Checkout reads coupons through its own port; Promotions owns the writes.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidCoupon = errors.New("invalid coupon definition")
	ErrCodeTaken     = errors.New("coupon code already exists")
)

type Kind string

const (
	KindPercentage Kind = "percentage"
	KindFixed      Kind = "fixed"
)

type Coupon struct {
	ID             uuid.UUID
	Code           string
	Kind           Kind
	Value          int64
	Currency       *string
	MinSubtotal    int64
	MaxRedemptions *int
	RedeemedCount  int
	StartsAt       *time.Time
	ExpiresAt      *time.Time
	Active         bool
	CreatedAt      time.Time
}

// Validate enforces creation invariants (make illegal coupons unrepresentable).
func (c Coupon) Validate() error {
	if c.Code == "" {
		return ErrInvalidCoupon
	}
	switch c.Kind {
	case KindPercentage:
		if c.Value <= 0 || c.Value > 100 {
			return ErrInvalidCoupon
		}
	case KindFixed:
		if c.Value <= 0 || c.Currency == nil {
			return ErrInvalidCoupon
		}
	default:
		return ErrInvalidCoupon
	}
	if c.ExpiresAt != nil && c.StartsAt != nil && c.ExpiresAt.Before(*c.StartsAt) {
		return ErrInvalidCoupon
	}
	return nil
}

type Repository interface {
	Create(ctx context.Context, c Coupon) error
	List(ctx context.Context) ([]Coupon, error)
	Deactivate(ctx context.Context, id uuid.UUID) error
	ExistsByCode(ctx context.Context, code string) (bool, error)
}
