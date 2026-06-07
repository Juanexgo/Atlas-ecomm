// Package auth provides JWT (RS256) issuance/verification, password hashing,
// the RBAC policy, and Gin middleware. It is platform infrastructure shared by
// every module's transport layer.
package auth

import (
	"crypto/rsa"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var ErrInvalidToken = errors.New("invalid or expired token")

// Claims is the access-token payload. SessionID ties the access token to a
// revocable refresh session.
type Claims struct {
	Role      string `json:"role"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// Issuer signs access tokens with an RSA private key; Verifier checks them with
// the public key. In production these live in different processes; here both.
type Issuer struct {
	priv *rsa.PrivateKey
	ttl  time.Duration
	now  func() time.Time
}

func NewIssuer(priv *rsa.PrivateKey, ttl time.Duration, now func() time.Time) *Issuer {
	return &Issuer{priv: priv, ttl: ttl, now: now}
}

func (i *Issuer) Sign(userID uuid.UUID, role, sessionID string) (string, time.Time, error) {
	now := i.now()
	exp := now.Add(i.ttl)
	claims := Claims{
		Role:      role,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "atlas-commerce",
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := tok.SignedString(i.priv)
	return signed, exp, err
}

type Verifier struct{ pub *rsa.PublicKey }

func NewVerifier(pub *rsa.PublicKey) *Verifier { return &Verifier{pub: pub} }

func (v *Verifier) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, ErrInvalidToken
		}
		return v.pub, nil
	})
	if err != nil {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
