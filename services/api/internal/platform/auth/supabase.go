package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ExternalProvisioner find-or-creates a local user for a federated identity.
type ExternalProvisioner interface {
	ProvisionExternal(ctx context.Context, externalID, email, name string) (uuid.UUID, domain.Role, error)
}

// ExternalAuthenticator converts a verified external JWT into an Atlas principal.
type ExternalAuthenticator interface {
	Authenticate(ctx context.Context, token string) (Principal, error)
}

// SupabaseVerifier validates ES256 access tokens against the project's public JWKS.
type SupabaseVerifier struct {
	issuer  string
	jwksURL string
	http    *http.Client
	mu      sync.RWMutex
	keys    map[string]*ecdsa.PublicKey
}

func NewSupabaseVerifier(projectURL string) *SupabaseVerifier {
	issuer := strings.TrimRight(projectURL, "/") + "/auth/v1"
	return &SupabaseVerifier{
		issuer:  issuer,
		jwksURL: issuer + "/.well-known/jwks.json",
		http:    &http.Client{Timeout: 5 * time.Second},
		keys:    map[string]*ecdsa.PublicKey{},
	}
}

type SupabaseClaims struct {
	Subject string
	Email   string
	Name    string
}

func (v *SupabaseVerifier) Verify(token string) (SupabaseClaims, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(token, claims, v.keyfunc,
		jwt.WithValidMethods([]string{"ES256"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience("authenticated"),
	)
	if err != nil {
		return SupabaseClaims{}, ErrInvalidToken
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return SupabaseClaims{}, ErrInvalidToken
	}
	email, _ := claims["email"].(string)
	name := metadataName(claims["user_metadata"])
	return SupabaseClaims{Subject: sub, Email: email, Name: name}, nil
}

func (v *SupabaseVerifier) keyfunc(t *jwt.Token) (any, error) {
	kid, _ := t.Header["kid"].(string)
	if k := v.get(kid); k != nil {
		return k, nil
	}
	if err := v.refresh(); err != nil {
		return nil, err
	}
	if k := v.get(kid); k != nil {
		return k, nil
	}
	return nil, errors.New("unknown signing key")
}

func (v *SupabaseVerifier) get(kid string) *ecdsa.PublicKey {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.keys[kid]
}

type supabaseJWK struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func (v *SupabaseVerifier) refresh() error {
	resp, err := v.http.Get(v.jwksURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks request failed: %s", resp.Status)
	}
	var doc struct {
		Keys []supabaseJWK `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return err
	}
	parsed := map[string]*ecdsa.PublicKey{}
	for _, k := range doc.Keys {
		pk, err := jwkToECDSA(k)
		if err == nil {
			parsed[k.Kid] = pk
		}
	}
	v.mu.Lock()
	v.keys = parsed
	v.mu.Unlock()
	return nil
}

func jwkToECDSA(k supabaseJWK) (*ecdsa.PublicKey, error) {
	if k.Kty != "EC" || k.Crv != "P-256" {
		return nil, errors.New("unsupported jwk")
	}
	x, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil {
		return nil, err
	}
	y, err := base64.RawURLEncoding.DecodeString(k.Y)
	if err != nil {
		return nil, err
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}, nil
}

func metadataName(raw any) string {
	meta, _ := raw.(map[string]any)
	for _, key := range []string{"full_name", "name"} {
		if value, ok := meta[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

// SupabaseAuthenticator provisions a local customer on first successful sign-in.
type SupabaseAuthenticator struct {
	verifier    *SupabaseVerifier
	provisioner ExternalProvisioner
}

func NewSupabaseAuthenticator(v *SupabaseVerifier, p ExternalProvisioner) *SupabaseAuthenticator {
	return &SupabaseAuthenticator{verifier: v, provisioner: p}
}

func (a *SupabaseAuthenticator) Authenticate(ctx context.Context, token string) (Principal, error) {
	claims, err := a.verifier.Verify(token)
	if err != nil {
		return Principal{}, err
	}
	email := claims.Email
	if email == "" {
		email = "supabase_" + claims.Subject + "@atlas.local"
	}
	name := claims.Name
	if name == "" {
		name = "Supabase User"
	}
	externalID := "supabase:" + claims.Subject
	uid, role, err := a.provisioner.ProvisionExternal(ctx, externalID, email, name)
	if err != nil {
		return Principal{}, err
	}
	return Principal{UserID: uid, Role: role, SessionID: externalID}, nil
}
