package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestJWTRoundTrip(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	issuer := auth.NewIssuer(key, time.Minute, time.Now)
	verifier := auth.NewVerifier(&key.PublicKey)

	uid := uuid.New()
	tok, exp, err := issuer.Sign(uid, "operations_manager", "sess-1")
	require.NoError(t, err)
	require.True(t, exp.After(time.Now()))

	claims, err := verifier.Parse(tok)
	require.NoError(t, err)
	require.Equal(t, uid.String(), claims.Subject)
	require.Equal(t, "operations_manager", claims.Role)
	require.Equal(t, "sess-1", claims.SessionID)
}

func TestJWTRejectsWrongKey(t *testing.T) {
	k1, _ := rsa.GenerateKey(rand.Reader, 2048)
	k2, _ := rsa.GenerateKey(rand.Reader, 2048)
	tok, _, _ := auth.NewIssuer(k1, time.Minute, time.Now).Sign(uuid.New(), "customer", "s")

	_, err := auth.NewVerifier(&k2.PublicKey).Parse(tok)
	require.ErrorIs(t, err, auth.ErrInvalidToken)
}

func TestRBACPolicy(t *testing.T) {
	// super_admin can do anything.
	require.True(t, auth.Can(domain.RoleSuperAdmin, auth.PermUserManage))
	require.True(t, auth.Can(domain.RoleSuperAdmin, auth.PermInventoryWrite))

	// warehouse manager: inventory yes, user management no.
	require.True(t, auth.Can(domain.RoleWarehouseMgr, auth.PermInventoryWrite))
	require.False(t, auth.Can(domain.RoleWarehouseMgr, auth.PermUserManage))

	// customer: no admin permissions at all.
	require.False(t, auth.Can(domain.RoleCustomer, auth.PermOrderRead))

	// customer support: orders + returns, but not product writes.
	require.True(t, auth.Can(domain.RoleCustomerSupport, auth.PermReturnWrite))
	require.False(t, auth.Can(domain.RoleCustomerSupport, auth.PermProductWrite))
}
