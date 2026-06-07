// Package identity is the module composition root for auth & RBAC.
package identity

import (
	"context"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/app"
	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/atlas-commerce/api/internal/modules/identity/infra"
	"github.com/atlas-commerce/api/internal/modules/identity/transport"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	svc      *app.Service
	handler  *transport.Handler
	Verifier *auth.Verifier
}

type Deps struct {
	Pool       *pgxpool.Pool
	Bus        *events.Bus
	Issuer     *auth.Issuer
	Verifier   *auth.Verifier
	Clock      func() time.Time
	RefreshTTL time.Duration
}

func New(d Deps) *Module {
	svc := app.NewService(
		infra.NewUserRepo(d.Pool),
		infra.NewSessionRepo(d.Pool),
		auth.NewBcryptHasher(),
		d.Issuer, d.Bus, d.Clock, d.RefreshTTL,
	)
	return &Module{svc: svc, handler: transport.NewHandler(svc), Verifier: d.Verifier}
}

// RegisterRoutes mounts public auth endpoints (no auth middleware — these issue tokens).
func (m *Module) RegisterRoutes(rg *gin.RouterGroup) { m.handler.Register(rg) }

// ProvisionExternal satisfies auth.ExternalProvisioner so a federated authenticator
// can map a federated identity to a local user without importing this module.
func (m *Module) ProvisionExternal(ctx context.Context, externalID, email, name string) (uuid.UUID, domain.Role, error) {
	return m.svc.ProvisionExternal(ctx, externalID, email, name)
}
