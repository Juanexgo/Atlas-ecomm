package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/modules/payments/app"
	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeCheckout struct {
	view        domain.CheckoutView
	cancelCalls int
}

func (f *fakeCheckout) Load(context.Context, uuid.UUID) (domain.CheckoutView, error) {
	return f.view, nil
}

func (f *fakeCheckout) Cancel(context.Context, uuid.UUID) error {
	f.cancelCalls++
	return nil
}

type fakeOrders struct {
	orderID uuid.UUID
	err     error
	calls   int
}

func (f *fakeOrders) Place(context.Context, uuid.UUID, *uuid.UUID) (uuid.UUID, error) {
	f.calls++
	return f.orderID, f.err
}

type fakeProcessor struct {
	url   string
	event domain.WebhookEvent
}

func (f *fakeProcessor) CreateCheckout(context.Context, domain.CheckoutView) (string, error) {
	return f.url, nil
}

func (f *fakeProcessor) ParseWebhook([]byte, string) (domain.WebhookEvent, error) {
	return f.event, nil
}

func TestBeginUsesMockFallback(t *testing.T) {
	orderID := uuid.New()
	orders := &fakeOrders{orderID: orderID}
	svc := app.NewService(&fakeCheckout{}, orders, nil)

	result, err := svc.Begin(context.Background(), uuid.New(), nil)

	require.NoError(t, err)
	require.Equal(t, "mock", result.Provider)
	require.Equal(t, orderID, *result.OrderID)
	require.Equal(t, 1, orders.calls)
}

func TestBeginCreatesStripeCheckoutForOpenSession(t *testing.T) {
	userID := uuid.New()
	checkout := &fakeCheckout{view: domain.CheckoutView{
		ID: uuid.New(), UserID: &userID, Status: "open", Total: 1299, Currency: "USD",
		ExpiresAt: time.Now().Add(time.Hour),
	}}
	orders := &fakeOrders{}
	svc := app.NewService(checkout, orders, &fakeProcessor{url: "https://checkout.stripe.test/session"})

	result, err := svc.Begin(context.Background(), checkout.view.ID, &userID)

	require.NoError(t, err)
	require.Equal(t, "stripe", result.Provider)
	require.Equal(t, "https://checkout.stripe.test/session", result.URL)
	require.Equal(t, 0, orders.calls)
}

func TestHandleWebhookPlacesPaidOrderAndAcceptsRetry(t *testing.T) {
	checkoutID := uuid.New()
	orders := &fakeOrders{err: ordersdomain.ErrCheckoutNotOpen}
	processor := &fakeProcessor{event: domain.WebhookEvent{
		Type: app.EventCompleted, CheckoutSessionID: checkoutID, Paid: true,
	}}
	svc := app.NewService(&fakeCheckout{}, orders, processor)

	err := svc.HandleWebhook(context.Background(), nil, "")

	require.NoError(t, err)
	require.Equal(t, 1, orders.calls)
}

func TestHandleWebhookCancelsExpiredCheckout(t *testing.T) {
	checkout := &fakeCheckout{}
	processor := &fakeProcessor{event: domain.WebhookEvent{
		Type: app.EventExpired, CheckoutSessionID: uuid.New(),
	}}
	svc := app.NewService(checkout, &fakeOrders{}, processor)

	err := svc.HandleWebhook(context.Background(), nil, "")

	require.NoError(t, err)
	require.Equal(t, 1, checkout.cancelCalls)
}

func TestBeginRejectsClosedStripeCheckout(t *testing.T) {
	checkout := &fakeCheckout{view: domain.CheckoutView{Status: "completed"}}
	svc := app.NewService(checkout, &fakeOrders{}, &fakeProcessor{})

	_, err := svc.Begin(context.Background(), uuid.New(), nil)

	require.True(t, errors.Is(err, domain.ErrCheckoutNotOpen))
}

func TestBeginRejectsAnotherUsersStripeCheckout(t *testing.T) {
	ownerID := uuid.New()
	actorID := uuid.New()
	checkout := &fakeCheckout{view: domain.CheckoutView{
		ID: uuid.New(), UserID: &ownerID, Status: "open",
	}}
	svc := app.NewService(checkout, &fakeOrders{}, &fakeProcessor{})

	_, err := svc.Begin(context.Background(), checkout.view.ID, &actorID)

	require.ErrorIs(t, err, domain.ErrForbidden)
}
