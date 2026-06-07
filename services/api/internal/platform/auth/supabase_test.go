package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func signSupabase(t *testing.T, key *ecdsa.PrivateKey, issuer, kid string, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = kid
	s, err := tok.SignedString(key)
	require.NoError(t, err)
	return s
}

func TestSupabaseVerifier_VerifiesSignedToken(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v := NewSupabaseVerifier("https://demo.supabase.co")
	v.keys["kid-1"] = &key.PublicKey
	token := signSupabase(t, key, "https://demo.supabase.co/auth/v1", "kid-1", jwt.MapClaims{
		"iss": "https://demo.supabase.co/auth/v1", "sub": "user_123",
		"email": "person@example.com", "user_metadata": map[string]any{"full_name": "Person"},
		"aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix(),
	})

	claims, err := v.Verify(token)
	require.NoError(t, err)
	require.Equal(t, "user_123", claims.Subject)
	require.Equal(t, "person@example.com", claims.Email)
	require.Equal(t, "Person", claims.Name)
}

func TestSupabaseVerifier_RejectsWrongIssuer(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v := NewSupabaseVerifier("https://demo.supabase.co")
	v.keys["kid-1"] = &key.PublicKey
	token := signSupabase(t, key, "https://evil.example.com/auth/v1", "kid-1", jwt.MapClaims{
		"iss": "https://evil.example.com/auth/v1", "sub": "x", "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix(),
	})
	_, err := v.Verify(token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

type fakeExternalProvisioner struct {
	called     int
	externalID string
}

func (f *fakeExternalProvisioner) ProvisionExternal(_ context.Context, ext, _, _ string) (uuid.UUID, domain.Role, error) {
	f.called++
	f.externalID = ext
	return uuid.New(), domain.RoleCustomer, nil
}

func TestSupabaseAuthenticator_ProducesCustomerPrincipal(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v := NewSupabaseVerifier("https://demo.supabase.co")
	v.keys["kid-1"] = &key.PublicKey
	prov := &fakeExternalProvisioner{}
	authn := NewSupabaseAuthenticator(v, prov)
	token := signSupabase(t, key, "https://demo.supabase.co/auth/v1", "kid-1", jwt.MapClaims{
		"iss": "https://demo.supabase.co/auth/v1", "sub": "user_abc", "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix(),
	})

	pr, err := authn.Authenticate(context.Background(), token)
	require.NoError(t, err)
	require.Equal(t, domain.RoleCustomer, pr.Role)
	require.Equal(t, "supabase:user_abc", pr.SessionID)
	require.Equal(t, 1, prov.called)
	require.Equal(t, "supabase:user_abc", prov.externalID)
}
