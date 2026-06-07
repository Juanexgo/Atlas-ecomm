package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/returns/app"
	"github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	store map[uuid.UUID]*domain.ReturnRequest
}

func newRepo() *fakeRepo { return &fakeRepo{store: map[uuid.UUID]*domain.ReturnRequest{}} }
func (f *fakeRepo) Create(_ context.Context, r domain.ReturnRequest) error {
	cp := r
	f.store[r.ID] = &cp
	return nil
}
func (f *fakeRepo) ByID(_ context.Context, id uuid.UUID) (domain.ReturnRequest, error) {
	r, ok := f.store[id]
	if !ok {
		return domain.ReturnRequest{}, domain.ErrReturnNotFound
	}
	return *r, nil
}
func (f *fakeRepo) ListByOrder(context.Context, uuid.UUID) ([]domain.ReturnRequest, error) {
	return nil, nil
}
func (f *fakeRepo) List(context.Context, string, int, int) ([]domain.ReturnRequest, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) Update(_ context.Context, r domain.ReturnRequest) error {
	cp := r
	f.store[r.ID] = &cp
	return nil
}

type fakeRefunder struct{ amount int64 }

func (f *fakeRefunder) Refund(_ context.Context, _ uuid.UUID, amount int64, _, _ string) error {
	f.amount = amount
	return nil
}

type fakeRestocker struct{ restocked int }

func (f *fakeRestocker) Restock(context.Context, uuid.UUID, int, uuid.UUID) error {
	f.restocked++
	return nil
}

type fakeOrders struct{ owns bool }

func (f fakeOrders) OwnedBy(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return f.owns, nil }

func newSvc(repo domain.Repository, ref domain.Refunder, rs domain.Restocker) *app.Service {
	return app.NewService(repo, ref, rs, nil, events.NewBus(), func() time.Time { return time.Unix(0, 0) })
}

func TestHappyPath_RequestApproveRefundRestocks(t *testing.T) {
	repo, ref, rs := newRepo(), &fakeRefunder{}, &fakeRestocker{}
	svc := newSvc(repo, ref, rs)
	ctx := context.Background()

	rr, err := svc.Request(ctx, app.RequestInput{
		OrderID: uuid.New(), Reason: "damaged",
		Lines: []domain.Line{
			{OrderLineID: uuid.New(), SKUID: uuid.New(), Qty: 1, Restock: true},
			{OrderLineID: uuid.New(), SKUID: uuid.New(), Qty: 2, Restock: false},
		},
	})
	require.NoError(t, err)
	require.Equal(t, domain.StatusRequested, rr.Status)

	_, err = svc.Approve(ctx, app.ApproveInput{ReturnID: rr.ID, RefundAmount: 4500, Currency: "USD"})
	require.NoError(t, err)

	refunded, err := svc.Refund(ctx, rr.ID, nil)
	require.NoError(t, err)
	require.Equal(t, domain.StatusRefunded, refunded.Status)
	require.Equal(t, int64(4500), ref.amount, "refund issued for approved amount")
	require.Equal(t, 1, rs.restocked, "only the restock=true line is returned to stock")
}

func TestCannotRefundWithoutApproval(t *testing.T) {
	repo, ref, rs := newRepo(), &fakeRefunder{}, &fakeRestocker{}
	svc := newSvc(repo, ref, rs)
	ctx := context.Background()

	rr, _ := svc.Request(ctx, app.RequestInput{
		OrderID: uuid.New(), Reason: "x",
		Lines: []domain.Line{{OrderLineID: uuid.New(), SKUID: uuid.New(), Qty: 1}},
	})
	_, err := svc.Refund(ctx, rr.ID, nil) // still 'requested', not 'approved'
	require.ErrorIs(t, err, domain.ErrIllegalTransition)
	require.Equal(t, int64(0), ref.amount)
}

func TestRejectedReturnCannotBeApproved(t *testing.T) {
	repo, ref, rs := newRepo(), &fakeRefunder{}, &fakeRestocker{}
	svc := newSvc(repo, ref, rs)
	ctx := context.Background()
	rr, _ := svc.Request(ctx, app.RequestInput{
		OrderID: uuid.New(), Reason: "x",
		Lines: []domain.Line{{OrderLineID: uuid.New(), SKUID: uuid.New(), Qty: 1}},
	})
	_, err := svc.Reject(ctx, rr.ID, nil)
	require.NoError(t, err)
	_, err = svc.Approve(ctx, app.ApproveInput{ReturnID: rr.ID, RefundAmount: 100, Currency: "USD"})
	require.ErrorIs(t, err, domain.ErrIllegalTransition)
}

func TestRequest_RejectsAnotherUsersOrder(t *testing.T) {
	repo, ref, rs := newRepo(), &fakeRefunder{}, &fakeRestocker{}
	svc := app.NewService(repo, ref, rs, fakeOrders{owns: false}, events.NewBus(), func() time.Time { return time.Unix(0, 0) })

	_, err := svc.Request(context.Background(), app.RequestInput{
		OrderID: uuid.New(), ActorID: uuid.New(), Reason: "not mine",
		Lines: []domain.Line{{OrderLineID: uuid.New(), Qty: 1}},
	})

	require.ErrorIs(t, err, domain.ErrForbidden)
	require.Empty(t, repo.store)
}

func TestRequest_PublishesCustomerActorForAudit(t *testing.T) {
	repo, ref, rs := newRepo(), &fakeRefunder{}, &fakeRestocker{}
	bus := events.NewBus()
	var got domain.ReturnRequested
	bus.Subscribe("return.requested", func(_ context.Context, event events.DomainEvent) {
		got = event.(domain.ReturnRequested)
	})
	svc := app.NewService(repo, ref, rs, fakeOrders{owns: true}, bus, func() time.Time { return time.Unix(0, 0) })
	actorID := uuid.New()

	request, err := svc.Request(context.Background(), app.RequestInput{
		OrderID: uuid.New(), ActorID: actorID, Reason: "damaged",
		Lines: []domain.Line{{OrderLineID: uuid.New(), Qty: 1}},
	})

	require.NoError(t, err)
	require.Equal(t, request.ID, got.ReturnID)
	require.NotNil(t, got.ActorID)
	require.Equal(t, actorID, *got.ActorID)
}
