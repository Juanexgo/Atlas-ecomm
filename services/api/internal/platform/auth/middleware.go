package auth

import (
	"net/http"
	"strings"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const ctxPrincipal = "atlas.principal"

// Principal is the authenticated caller, attached to the request context.
type Principal struct {
	UserID    uuid.UUID
	Role      domain.Role
	SessionID string
}

// PrincipalFrom returns the authenticated principal, if any.
func PrincipalFrom(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(ctxPrincipal)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

// Authenticate validates the Bearer token and attaches the Principal. It first
// tries an Atlas-issued access token; if that fails and an external authenticator
// is configured, it falls back to a federated token and provisions the local user
// on first sight. Pass external=nil to disable federated auth. 401 on failure.
func Authenticate(v *Verifier, external ExternalAuthenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			unauthorized(c)
			return
		}
		token := strings.TrimPrefix(raw, "Bearer ")

		// 1. Atlas token (the common path).
		if claims, err := v.Parse(token); err == nil {
			if uid, err := uuid.Parse(claims.Subject); err == nil {
				c.Set(ctxPrincipal, Principal{UserID: uid, Role: domain.Role(claims.Role), SessionID: claims.SessionID})
				c.Next()
				return
			}
		}

		// 2. External session token (federated sign-in).
		if external != nil {
			if pr, err := external.Authenticate(c.Request.Context(), token); err == nil {
				c.Set(ctxPrincipal, pr)
				c.Next()
				return
			}
		}

		unauthorized(c)
	}
}

// RequirePermission enforces RBAC. Must run after Authenticate. 403 if denied.
func RequirePermission(p Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		pr, ok := PrincipalFrom(c)
		if !ok {
			unauthorized(c)
			return
		}
		if !Can(pr.Role, p) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": "forbidden", "message": "insufficient permissions"})
			return
		}
		c.Next()
	}
}

func unauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized", "message": "authentication required"})
}
