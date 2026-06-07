package main

import (
	"context"
	"errors"

	checkoutapp "github.com/atlas-commerce/api/internal/modules/checkout/app"
	checkoutdomain "github.com/atlas-commerce/api/internal/modules/checkout/domain"
	invapp "github.com/atlas-commerce/api/internal/modules/inventory/app"
	invdomain "github.com/atlas-commerce/api/internal/modules/inventory/domain"
	ordersapp "github.com/atlas-commerce/api/internal/modules/orders/app"
	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	paymentsdomain "github.com/atlas-commerce/api/internal/modules/payments/domain"
	returnsdomain "github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/google/uuid"
)

// reserverAdapter implements checkout/domain.Reserver by delegating to the
// inventory service. Living in the composition root, it is the seam that lets
// Checkout depend on a port instead of the Inventory module — so either context
// could be extracted to its own service without code changes on the other side.
type reserverAdapter struct{ svc *invapp.Service }

func (a reserverAdapter) Reserve(ctx context.Context, refType string, refID uuid.UUID, lines []checkoutdomain.ReserveLine) error {
	in := invapp.ReserveInput{RefType: refType, RefID: refID}
	for _, l := range lines {
		in.Lines = append(in.Lines, invdomain.ReserveLine{SKUID: l.SKUID, Qty: l.Qty})
	}
	_, err := a.svc.Reserve(ctx, in)
	if errors.Is(err, invdomain.ErrInsufficientStock) {
		return checkoutdomain.ErrInsufficientStock
	}
	return err
}

func (a reserverAdapter) Release(ctx context.Context, refType string, refID uuid.UUID) error {
	return a.svc.Release(ctx, refType, refID)
}

// Commit lets the same adapter satisfy orders/domain.Committer.
func (a reserverAdapter) Commit(ctx context.Context, refType string, refID uuid.UUID) error {
	return a.svc.Commit(ctx, refType, refID)
}

// Restock lets the same adapter satisfy returns/domain.Restocker.
func (a reserverAdapter) Restock(ctx context.Context, skuID uuid.UUID, qty int, refID uuid.UUID) error {
	return a.svc.Restock(ctx, skuID, qty, refID)
}

// checkoutAdapter implements orders/domain.Checkout over the checkout service,
// translating the checkout aggregate into the read view Orders needs.
type checkoutAdapter struct{ svc *checkoutapp.Service }

func (a checkoutAdapter) Load(ctx context.Context, id uuid.UUID) (ordersdomain.CheckoutView, error) {
	s, err := a.svc.Get(ctx, id)
	if err != nil {
		return ordersdomain.CheckoutView{}, err
	}
	view := ordersdomain.CheckoutView{
		ID: s.ID, UserID: s.UserID, Status: string(s.Status),
		Subtotal: s.Subtotal, Discount: s.Discount, Total: s.Total,
		Currency: s.Currency, CouponID: s.CouponID,
	}
	for _, l := range s.Lines {
		view.Lines = append(view.Lines, ordersdomain.CheckoutLine{
			SKUID: l.SKUID, UnitPrice: l.UnitPrice, Qty: l.Qty,
		})
	}
	return view, nil
}

func (a checkoutAdapter) MarkCompleted(ctx context.Context, id uuid.UUID) error {
	return a.svc.Complete(ctx, id)
}

// paymentCheckoutAdapter exposes the smaller view Payments needs and lets a
// Stripe expiry release inventory through the Checkout context.
type paymentCheckoutAdapter struct{ svc *checkoutapp.Service }

func (a paymentCheckoutAdapter) Load(ctx context.Context, id uuid.UUID) (paymentsdomain.CheckoutView, error) {
	s, err := a.svc.Get(ctx, id)
	if err != nil {
		return paymentsdomain.CheckoutView{}, err
	}
	return paymentsdomain.CheckoutView{
		ID: s.ID, UserID: s.UserID, Status: string(s.Status), Total: s.Total,
		Currency: s.Currency, ExpiresAt: s.ExpiresAt,
	}, nil
}

func (a paymentCheckoutAdapter) Cancel(ctx context.Context, id uuid.UUID) error {
	return a.svc.Cancel(ctx, id)
}

// paymentOrderAdapter keeps the Payments context independent from Orders'
// application command while delegating fulfillment to the existing saga.
type paymentOrderAdapter struct{ svc *ordersapp.Service }

func (a paymentOrderAdapter) Place(ctx context.Context, checkoutSessionID uuid.UUID, actorID *uuid.UUID) (uuid.UUID, error) {
	order, err := a.svc.Place(ctx, ordersapp.PlaceInput{CheckoutSessionID: checkoutSessionID, ActorID: actorID})
	return order.ID, err
}

type orderOwnerAdapter struct{ svc *ordersapp.Service }

func (a orderOwnerAdapter) OwnedBy(ctx context.Context, orderID, userID uuid.UUID) (bool, error) {
	return a.svc.OwnedBy(ctx, orderID, userID)
}

var _ checkoutdomain.Reserver = reserverAdapter{}
var _ ordersdomain.Committer = reserverAdapter{}
var _ returnsdomain.Restocker = reserverAdapter{}
var _ ordersdomain.Checkout = checkoutAdapter{}
var _ paymentsdomain.Checkout = paymentCheckoutAdapter{}
var _ paymentsdomain.OrderPlacer = paymentOrderAdapter{}
var _ returnsdomain.OrderAuthorizer = orderOwnerAdapter{}
