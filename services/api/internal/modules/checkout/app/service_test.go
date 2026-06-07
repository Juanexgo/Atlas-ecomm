package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/checkout/app"
	"github.com/atlas-commerce/api/internal/modules/checkout/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct{ saved int }

func (f *fakeRepo) Save(context.Context, domain.CheckoutSession) error { f.saved++; return nil }
func (f *fakeRepo) ByID(context.Context, uuid.UUID) (domain.CheckoutSession, error) {
	return domain.CheckoutSession{}, domain.ErrSessionNotFound
}
func (f *fakeRepo) SetStatus(context.Context, uuid.UUID, domain.SessionStatus) error { return nil }

type fakePrices struct{ price int64 }

func (f fakePrices) PriceOf(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Money, error) {
	m := map[uuid.UUID]domain.Money{}
	for _, id := range ids {
		m[id] = domain.Money{Amount: f.price, Currency: "USD"}
	}
	return m, nil
}

type fakeCoupons struct{ c domain.Coupon }

func (f fakeCoupons) FindByCode(context.Context, string) (domain.Coupon, error) { return f.c, nil }

type fakeReserver struct {
	reserved  bool
	released  bool
	failWith  error
}

func (f *fakeReserver) Reserve(context.Context, string, uuid.UUID, []domain.ReserveLine) error {
	if f.failWith != nil {
		return f.failWith
	}
	f.reserved = true
	return nil
}
func (f *fakeReserver) Release(context.Context, string, uuid.UUID) error { f.released = true; return nil }

func newSvc(repo *fakeRepo, res *fakeReserver, coupon domain.Coupon) *app.Service {
	return app.NewService(repo, fakePrices{price: 1000}, fakeCoupons{c: coupon},
		res, events.NewBus(), func() time.Time { return time.Unix(0, 0) }, 15*time.Minute)
}

func TestStart_PricesReservesPersists(t *testing.T) {
	repo := &fakeRepo{}
	res := &fakeReserver{}
	svc := newSvc(repo, res, domain.Coupon{})

	sku := uuid.New()
	sess, err := svc.Start(context.Background(), app.StartInput{
		Items: []domain.LineItem{{SKUID: sku, Qty: 3}},
	})
	require.NoError(t, err)
	require.Equal(t, int64(3000), sess.Subtotal)
	require.Equal(t, int64(3000), sess.Total)
	require.True(t, res.reserved, "stock must be reserved")
	require.Equal(t, 1, repo.saved)
}

func TestStart_AppliesPercentageCoupon(t *testing.T) {
	repo := &fakeRepo{}
	res := &fakeReserver{}
	coupon := domain.Coupon{ID: uuid.New(), Code: "SAVE10", Kind: domain.DiscountPercentage, Value: 10, Active: true}
	svc := newSvc(repo, res, coupon)

	sess, err := svc.Start(context.Background(), app.StartInput{
		Items:      []domain.LineItem{{SKUID: uuid.New(), Qty: 2}},
		CouponCode: "SAVE10",
	})
	require.NoError(t, err)
	require.Equal(t, int64(2000), sess.Subtotal)
	require.Equal(t, int64(200), sess.Discount)
	require.Equal(t, int64(1800), sess.Total)
}

// The critical invariant: if reservation fails (oversold), NO session is persisted.
func TestStart_NoSessionWhenStockFails(t *testing.T) {
	repo := &fakeRepo{}
	res := &fakeReserver{failWith: errors.New("insufficient available stock")}
	svc := newSvc(repo, res, domain.Coupon{})

	_, err := svc.Start(context.Background(), app.StartInput{
		Items: []domain.LineItem{{SKUID: uuid.New(), Qty: 99}},
	})
	require.Error(t, err)
	require.Equal(t, 0, repo.saved, "must not persist a session when stock can't be held")
}

func TestStart_EmptyCartRejected(t *testing.T) {
	svc := newSvc(&fakeRepo{}, &fakeReserver{}, domain.Coupon{})
	_, err := svc.Start(context.Background(), app.StartInput{})
	require.ErrorIs(t, err, domain.ErrEmptyCart)
}

func TestStart_ExpiredCouponRejected(t *testing.T) {
	past := time.Unix(-100, 0)
	coupon := domain.Coupon{ID: uuid.New(), Kind: domain.DiscountFixed, Value: 500, Active: true, ExpiresAt: &past}
	svc := newSvc(&fakeRepo{}, &fakeReserver{}, coupon)
	_, err := svc.Start(context.Background(), app.StartInput{
		Items: []domain.LineItem{{SKUID: uuid.New(), Qty: 1}}, CouponCode: "OLD",
	})
	require.ErrorIs(t, err, domain.ErrCouponInvalid)
}
