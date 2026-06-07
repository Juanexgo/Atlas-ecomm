package infra

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/google/uuid"
	"github.com/stripe/stripe-go/v85"
	"github.com/stripe/stripe-go/v85/webhook"
)

const minStripeExpiry = 30 * time.Minute

type StripeProcessor struct {
	client        *stripe.Client
	webhookSecret string
	storefrontURL string
	installments  bool
	now           func() time.Time
}

func NewStripeProcessor(secretKey, webhookSecret, storefrontURL string, installments bool, now func() time.Time) *StripeProcessor {
	return &StripeProcessor{
		client:        stripe.NewClient(secretKey),
		webhookSecret: webhookSecret,
		storefrontURL: storefrontURL,
		installments:  installments,
		now:           now,
	}
}

func (p *StripeProcessor) CreateCheckout(ctx context.Context, checkout domain.CheckoutView) (string, error) {
	params := p.checkoutSessionParams(checkout)
	session, err := p.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return "", err
	}
	if session.URL == "" {
		return "", fmt.Errorf("Stripe returned an empty Checkout URL")
	}
	return session.URL, nil
}

func (p *StripeProcessor) checkoutSessionParams(checkout domain.CheckoutView) *stripe.CheckoutSessionCreateParams {
	params := &stripe.CheckoutSessionCreateParams{
		Mode:                stripe.String(stripe.CheckoutSessionModePayment),
		ClientReferenceID:   stripe.String(checkout.ID.String()),
		SuccessURL:          stripe.String(p.storefrontURL + "/checkout/success?session_id={CHECKOUT_SESSION_ID}"),
		CancelURL:           stripe.String(p.storefrontURL + "/checkout"),
		AllowPromotionCodes: stripe.Bool(false),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
					Currency: stripe.String(checkout.Currency),
					ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{
						Name: stripe.String("Atlas order " + shortID(checkout.ID)),
					},
					UnitAmount: stripe.Int64(checkout.Total),
				},
				Quantity: stripe.Int64(1),
			},
		},
	}
	params.AddMetadata("checkout_session_id", checkout.ID.String())
	params.SetIdempotencyKey("atlas-checkout-" + checkout.ID.String())
	if checkout.ExpiresAt.Sub(p.now()) >= minStripeExpiry {
		params.ExpiresAt = stripe.Int64(checkout.ExpiresAt.Unix())
	}
	if p.installments && strings.EqualFold(checkout.Currency, "MXN") {
		params.PaymentMethodOptions = &stripe.CheckoutSessionCreatePaymentMethodOptionsParams{
			Card: &stripe.CheckoutSessionCreatePaymentMethodOptionsCardParams{
				Installments: &stripe.CheckoutSessionCreatePaymentMethodOptionsCardInstallmentsParams{
					Enabled: stripe.Bool(true),
				},
			},
		}
		params.AddMetadata("installments", "enabled")
	}
	return params
}

func (p *StripeProcessor) ParseWebhook(payload []byte, signature string) (domain.WebhookEvent, error) {
	event, err := webhook.ConstructEvent(payload, signature, p.webhookSecret)
	if err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: %v", domain.ErrInvalidWebhook, err)
	}
	if event.Type != stripe.EventTypeCheckoutSessionCompleted &&
		event.Type != stripe.EventTypeCheckoutSessionAsyncPaymentSucceeded &&
		event.Type != stripe.EventTypeCheckoutSessionExpired {
		return domain.WebhookEvent{Type: string(event.Type)}, nil
	}

	var session stripe.CheckoutSession
	if err := json.Unmarshal(event.Data.Raw, &session); err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: %v", domain.ErrInvalidWebhook, err)
	}
	id, err := uuid.Parse(session.Metadata["checkout_session_id"])
	if err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: checkout_session_id metadata is missing", domain.ErrInvalidWebhook)
	}
	return domain.WebhookEvent{
		Type:              string(event.Type),
		CheckoutSessionID: id,
		Paid:              session.PaymentStatus == stripe.CheckoutSessionPaymentStatusPaid,
	}, nil
}

func shortID(id uuid.UUID) string {
	return id.String()[:8]
}
