// Package payments wires hosted Checkout and webhook fulfillment.
package payments

import (
	"strings"
	"time"

	"github.com/atlas-commerce/api/internal/modules/payments/app"
	"github.com/atlas-commerce/api/internal/modules/payments/domain"
	"github.com/atlas-commerce/api/internal/modules/payments/infra"
	"github.com/atlas-commerce/api/internal/modules/payments/transport"
	"github.com/gin-gonic/gin"
)

type Module struct{ handler *transport.Handler }

type Deps struct {
	Checkout      domain.Checkout
	Orders        domain.OrderPlacer
	StripeKey     string
	WebhookSecret string
	StorefrontURL string
	Installments  bool
	Clock         func() time.Time
}

func New(d Deps) *Module {
	var processor domain.Processor
	if strings.TrimSpace(d.StripeKey) != "" {
		processor = infra.NewStripeProcessor(d.StripeKey, d.WebhookSecret, strings.TrimRight(d.StorefrontURL, "/"), d.Installments, d.Clock)
	}
	return &Module{handler: transport.NewHandler(app.NewService(d.Checkout, d.Orders, processor))}
}

func (m *Module) RegisterStorefront(rg *gin.RouterGroup) { m.handler.RegisterStorefront(rg) }
func (m *Module) RegisterPublic(rg *gin.RouterGroup)     { m.handler.RegisterPublic(rg) }
