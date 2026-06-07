package app_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/identity/app"
	"github.com/atlas-commerce/api/internal/modules/identity/domain"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// ── fakes ───────────────────────────────────────────────────────────────────
type fakeUsers struct{ byEmail map[string]domain.User }

func (f *fakeUsers) Create(_ context.Context, u domain.User) error {
	f.byEmail[u.Email] = u
	return nil
}
func (f *fakeUsers) ByEmail(_ context.Context, e string) (domain.User, error) {
	u, ok := f.byEmail[e]
	if !ok {
		return domain.User{}, domain.ErrUserNotFound
	}
	return u, nil
}
func (f *fakeUsers) ByID(_ context.Context, id uuid.UUID) (domain.User, error) {
	for _, u := range f.byEmail {
		if u.ID == id {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrUserNotFound
}
func (f *fakeUsers) ByExternalID(_ context.Context, ext string) (domain.User, error) {
	for _, u := range f.byEmail {
		if u.ExternalID != nil && *u.ExternalID == ext {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrUserNotFound
}

type fakeSessions struct{ byID map[uuid.UUID]domain.Session }

func (f *fakeSessions) Create(_ context.Context, s domain.Session) error {
	f.byID[s.ID] = s
	return nil
}
func (f *fakeSessions) ByID(_ context.Context, id uuid.UUID) (domain.Session, error) {
	s, ok := f.byID[id]
	if !ok {
		return domain.Session{}, domain.ErrSessionNotFound
	}
	return s, nil
}
func (f *fakeSessions) Rotate(_ context.Context, id uuid.UUID, h string, exp, now time.Time) error {
	s := f.byID[id]
	s.RefreshTokenHash, s.ExpiresAt, s.LastUsedAt = h, exp, now
	f.byID[id] = s
	return nil
}
func (f *fakeSessions) Revoke(_ context.Context, id uuid.UUID, now time.Time) error {
	s := f.byID[id]
	s.RevokedAt = &now
	f.byID[id] = s
	return nil
}
func (f *fakeSessions) RevokeAllForUser(context.Context, uuid.UUID, time.Time) error { return nil }

func newSvc(t *testing.T) *app.Service {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	issuer := auth.NewIssuer(key, 15*time.Minute, time.Now)
	return app.NewService(
		&fakeUsers{byEmail: map[string]domain.User{}},
		&fakeSessions{byID: map[uuid.UUID]domain.Session{}},
		auth.NewBcryptHasher(), issuer, events.NewBus(), time.Now, 168*time.Hour,
	)
}

// ── tests ───────────────────────────────────────────────────────────────────
func TestRegisterThenLogin(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()

	_, err := svc.Register(ctx, app.RegisterInput{Email: "a@x.com", Password: "supersecret", FullName: "A"})
	require.NoError(t, err)

	// duplicate
	_, err = svc.Register(ctx, app.RegisterInput{Email: "a@x.com", Password: "supersecret", FullName: "A"})
	require.ErrorIs(t, err, domain.ErrEmailTaken)

	pair, err := svc.Login(ctx, app.LoginInput{Email: "a@x.com", Password: "supersecret"})
	require.NoError(t, err)
	require.NotEmpty(t, pair.AccessToken)
	require.NotEmpty(t, pair.RefreshToken)

	_, err = svc.Login(ctx, app.LoginInput{Email: "a@x.com", Password: "wrong"})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestRefreshRotatesAndOldTokenFails(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	pair, err := svc.Register(ctx, app.RegisterInput{Email: "b@x.com", Password: "supersecret", FullName: "B"})
	require.NoError(t, err)

	rotated, err := svc.Refresh(ctx, pair.RefreshToken)
	require.NoError(t, err)
	require.NotEqual(t, pair.RefreshToken, rotated.RefreshToken, "refresh token must rotate")

	// Reusing the OLD refresh token must fail (one-time use).
	_, err = svc.Refresh(ctx, pair.RefreshToken)
	require.ErrorIs(t, err, domain.ErrSessionExpired)

	// The new one still works.
	_, err = svc.Refresh(ctx, rotated.RefreshToken)
	require.NoError(t, err)
}

func TestProvisionExternal_IsIdempotent(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()

	id1, role, err := svc.ProvisionExternal(ctx, "provider_abc", "ext@x.com", "Ext User")
	require.NoError(t, err)
	require.Equal(t, domain.RoleCustomer, role)

	// Same external id resolves to the same user (no duplicate).
	id2, _, err := svc.ProvisionExternal(ctx, "provider_abc", "ext@x.com", "Ext User")
	require.NoError(t, err)
	require.Equal(t, id1, id2)
}

func TestLogoutRevokesSession(t *testing.T) {
	svc := newSvc(t)
	ctx := context.Background()
	pair, err := svc.Register(ctx, app.RegisterInput{Email: "c@x.com", Password: "supersecret", FullName: "C"})
	require.NoError(t, err)

	require.NoError(t, svc.Logout(ctx, pair.RefreshToken))
	_, err = svc.Refresh(ctx, pair.RefreshToken)
	require.ErrorIs(t, err, domain.ErrSessionExpired)
}
