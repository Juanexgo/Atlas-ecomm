// Package app coordinates hosted payment checkout and webhook fulfillment.
package app

import (
	"context"
	"errors"

	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/google/uuid"
)

const (
	EventCompleted             = "checkout.session.completed"
	EventAsyncPaymentSucceeded = "checkout.session.async_payment_succeeded"
	EventExpired               = "checkout.session.expired"
)

type Service struct {
	checkout  domain.Checkout
	orders    domain.OrderPlacer
	processor domain.Processor
}

func NewService(checkout domain.Checkout, orders domain.OrderPlacer, processor domain.Processor) *Service {
	return &Service{checkout: checkout, orders: orders, processor: processor}
}

func (s *Service) Begin(ctx context.Context, checkoutSessionID uuid.UUID, actorID *uuid.UUID) (domain.BeginResult, error) {
	if s.processor == nil {
		orderID, err := s.orders.Place(ctx, checkoutSessionID, actorID)
		if err != nil {
			return domain.BeginResult{}, err
		}
		return domain.BeginResult{Provider: "mock", OrderID: &orderID}, nil
	}

	checkout, err := s.checkout.Load(ctx, checkoutSessionID)
	if err != nil {
		return domain.BeginResult{}, err
	}
	if checkout.Status != "open" {
		return domain.BeginResult{}, domain.ErrCheckoutNotOpen
	}
	if checkout.UserID == nil || actorID == nil || *checkout.UserID != *actorID {
		return domain.BeginResult{}, domain.ErrForbidden
	}
	url, err := s.processor.CreateCheckout(ctx, checkout)
	if err != nil {
		return domain.BeginResult{}, err
	}
	return domain.BeginResult{Provider: "stripe", URL: url}, nil
}

func (s *Service) HandleWebhook(ctx context.Context, payload []byte, signature string) error {
	if s.processor == nil {
		return domain.ErrInvalidWebhook
	}
	event, err := s.processor.ParseWebhook(payload, signature)
	if err != nil {
		return err
	}

	switch event.Type {
	case EventCompleted, EventAsyncPaymentSucceeded:
		if !event.Paid {
			return nil
		}
		_, err := s.orders.Place(ctx, event.CheckoutSessionID, nil)
		if errors.Is(err, ordersdomain.ErrCheckoutNotOpen) {
			return nil
		}
		return err
	case EventExpired:
		return s.checkout.Cancel(ctx, event.CheckoutSessionID)
	default:
		return nil
	}
}
