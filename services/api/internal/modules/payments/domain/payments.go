// Package domain defines the ports and small value objects for payment checkout.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrCheckoutNotOpen = errors.New("checkout session is not open")
	ErrForbidden       = errors.New("checkout session does not belong to this user")
	ErrInvalidWebhook  = errors.New("invalid Stripe webhook")
)

type CheckoutView struct {
	ID        uuid.UUID
	UserID    *uuid.UUID
	Status    string
	Total     int64
	Currency  string
	ExpiresAt time.Time
}

type Checkout interface {
	Load(ctx context.Context, id uuid.UUID) (CheckoutView, error)
	Cancel(ctx context.Context, id uuid.UUID) error
}

type OrderPlacer interface {
	Place(ctx context.Context, checkoutSessionID uuid.UUID, actorID *uuid.UUID) (uuid.UUID, error)
}

type Processor interface {
	CreateCheckout(ctx context.Context, checkout CheckoutView) (string, error)
	ParseWebhook(payload []byte, signature string) (WebhookEvent, error)
}

type WebhookEvent struct {
	Type              string
	CheckoutSessionID uuid.UUID
	Paid              bool
}

type BeginResult struct {
	Provider string
	URL      string
	OrderID  *uuid.UUID
}
