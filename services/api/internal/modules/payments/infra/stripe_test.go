package infra

import (
	"fmt"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/payments/app"
	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v85"
	"github.com/stripe/stripe-go/v85/webhook"
)

func TestParseWebhookVerifiesSignatureAndExtractsCheckout(t *testing.T) {
	const secret = "whsec_test_secret"
	checkoutID := uuid.New()
	payload := []byte(fmt.Sprintf(`{
		"id": "evt_test",
		"object": "event",
		"api_version": %q,
		"type": "checkout.session.completed",
		"data": { "object": {
			"metadata": { "checkout_session_id": %q },
			"payment_status": "paid"
		} }
	}`, stripe.APIVersion, checkoutID.String()))
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
		Payload: payload, Secret: secret,
	})
	processor := NewStripeProcessor("sk_test_unused", secret, "http://localhost:5173", false, time.Now)

	event, err := processor.ParseWebhook(payload, signed.Header)

	require.NoError(t, err)
	require.Equal(t, app.EventCompleted, event.Type)
	require.Equal(t, checkoutID, event.CheckoutSessionID)
	require.True(t, event.Paid)
}

func TestParseWebhookRejectsInvalidSignature(t *testing.T) {
	processor := NewStripeProcessor("sk_test_unused", "whsec_test_secret", "http://localhost:5173", false, time.Now)

	_, err := processor.ParseWebhook([]byte(`{}`), "invalid")

	require.ErrorIs(t, err, domain.ErrInvalidWebhook)
}

func TestCheckoutSessionParamsEnablesInstallmentsForMXN(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	checkoutID := uuid.New()
	processor := NewStripeProcessor("sk_test_unused", "whsec_test_secret", "http://localhost:5173", true, func() time.Time {
		return now
	})

	params := processor.checkoutSessionParams(domain.CheckoutView{
		ID: checkoutID, Total: 129900, Currency: "MXN", ExpiresAt: now.Add(45 * time.Minute),
	})

	require.NotNil(t, params.PaymentMethodOptions)
	require.NotNil(t, params.PaymentMethodOptions.Card)
	require.NotNil(t, params.PaymentMethodOptions.Card.Installments)
	require.NotNil(t, params.PaymentMethodOptions.Card.Installments.Enabled)
	require.True(t, *params.PaymentMethodOptions.Card.Installments.Enabled)
	require.Equal(t, "enabled", params.Metadata["installments"])
}

func TestCheckoutSessionParamsSkipsInstallmentsForNonMXN(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	processor := NewStripeProcessor("sk_test_unused", "whsec_test_secret", "http://localhost:5173", true, func() time.Time {
		return now
	})

	params := processor.checkoutSessionParams(domain.CheckoutView{
		ID: uuid.New(), Total: 129900, Currency: "USD", ExpiresAt: now.Add(45 * time.Minute),
	})

	require.Nil(t, params.PaymentMethodOptions)
}
