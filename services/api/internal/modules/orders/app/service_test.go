package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/orders/app"
	"github.com/atlas-commerce/api/internal/modules/orders/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeRepo struct {
	orders      map[uuid.UUID]*domain.Order
	created     int
	transitions int
	seq         int
}

func newFakeRepo() *fakeRepo { return &fakeRepo{orders: map[uuid.UUID]*domain.Order{}} }

func (f *fakeRepo) NextNumber(context.Context) (string, error) {
	f.seq++
	return "ATL-" + itoa(10000+f.seq), nil
}
func (f *fakeRepo) Create(_ context.Context, o domain.Order, first domain.TimelineEntry) error {
	o.Timeline = []domain.TimelineEntry{first}
	cp := o
	f.orders[o.ID] = &cp
	f.created++
	return nil
}
func (f *fakeRepo) ByID(_ context.Context, id uuid.UUID) (domain.Order, error) {
	o, ok := f.orders[id]
	if !ok {
		return domain.Order{}, domain.ErrOrderNotFound
	}
	return *o, nil
}
func (f *fakeRepo) List(context.Context, string, int, int) ([]domain.Order, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) ListByUser(context.Context, uuid.UUID, int, int) ([]domain.Order, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) Transition(_ context.Context, id uuid.UUID, to domain.Status, e domain.TimelineEntry, version int) error {
	o := f.orders[id]
	if o.Version != version {
		return domain.ErrIllegalTransition
	}
	o.Status = to
	o.Version++
	o.Timeline = append(o.Timeline, e)
	f.transitions++
	return nil
}
func (f *fakeRepo) AppendNote(_ context.Context, id uuid.UUID, e domain.TimelineEntry) error {
	o, ok := f.orders[id]
	if !ok {
		return domain.ErrOrderNotFound
	}
	o.Timeline = append(o.Timeline, e)
	return nil
}

type fakeCommitter struct{ committed bool }

func (f *fakeCommitter) Commit(context.Context, string, uuid.UUID) error {
	f.committed = true
	return nil
}

type fakeCheckout struct {
	view      domain.CheckoutView
	completed bool
}

func (f *fakeCheckout) Load(context.Context, uuid.UUID) (domain.CheckoutView, error) {
	return f.view, nil
}
func (f *fakeCheckout) MarkCompleted(context.Context, uuid.UUID) error {
	f.completed = true
	return nil
}

type fakePayments struct{ captured int64 }

func (f *fakePayments) Capture(_ context.Context, _ uuid.UUID, amount int64, _, _ string) error {
	f.captured = amount
	return nil
}

func newSvc(repo domain.Repository, com domain.Committer, chk domain.Checkout, pay domain.PaymentGateway) *app.Service {
	return app.NewService(repo, com, chk, pay, events.NewBus(), func() time.Time { return time.Unix(0, 0) })
}

func TestPlace_CommitsCapturesPersistsCompletes(t *testing.T) {
	repo := newFakeRepo()
	com := &fakeCommitter{}
	pay := &fakePayments{}
	chk := &fakeCheckout{view: domain.CheckoutView{
		ID: uuid.New(), Status: "open", Currency: "USD", Subtotal: 3000, Total: 3000,
		Lines: []domain.CheckoutLine{{SKUID: uuid.New(), UnitPrice: 1000, Qty: 3}},
	}}
	svc := newSvc(repo, com, chk, pay)

	order, err := svc.Place(context.Background(), app.PlaceInput{CheckoutSessionID: chk.view.ID})
	require.NoError(t, err)
	require.Equal(t, domain.StatusCreated, order.Status)
	require.Equal(t, "ATL-10001", order.Number)
	require.True(t, com.committed, "inventory must be committed")
	require.Equal(t, int64(3000), pay.captured, "payment captured for total")
	require.True(t, chk.completed, "checkout session closed")
	require.Equal(t, 1, repo.created)
}

func TestPlace_RejectsNonOpenCheckout(t *testing.T) {
	chk := &fakeCheckout{view: domain.CheckoutView{ID: uuid.New(), Status: "completed"}}
	svc := newSvc(newFakeRepo(), &fakeCommitter{}, chk, &fakePayments{})

	_, err := svc.Place(context.Background(), app.PlaceInput{CheckoutSessionID: chk.view.ID})
	require.ErrorIs(t, err, domain.ErrCheckoutNotOpen)
}

func TestPlace_RejectsAnotherUsersCheckout(t *testing.T) {
	ownerID := uuid.New()
	actorID := uuid.New()
	chk := &fakeCheckout{view: domain.CheckoutView{
		ID: uuid.New(), UserID: &ownerID, Status: "open",
	}}
	svc := newSvc(newFakeRepo(), &fakeCommitter{}, chk, &fakePayments{})

	_, err := svc.Place(context.Background(), app.PlaceInput{
		CheckoutSessionID: chk.view.ID,
		ActorID:           &actorID,
	})

	require.ErrorIs(t, err, domain.ErrForbidden)
}

func TestTransition_RejectsIllegalMove(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.New()
	repo.orders[id] = &domain.Order{ID: id, Status: domain.StatusCreated, Version: 1}
	svc := newSvc(repo, &fakeCommitter{}, &fakeCheckout{}, &fakePayments{})

	// created → shipped is illegal (must go through processing/packed)
	_, err := svc.Transition(context.Background(), app.TransitionInput{OrderID: id, To: domain.StatusShipped})
	require.ErrorIs(t, err, domain.ErrIllegalTransition)
	require.Equal(t, 0, repo.transitions)
}

func TestTransition_LegalMoveRecordsTimeline(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.New()
	repo.orders[id] = &domain.Order{ID: id, Status: domain.StatusCreated, Version: 1}
	svc := newSvc(repo, &fakeCommitter{}, &fakeCheckout{}, &fakePayments{})

	order, err := svc.Transition(context.Background(), app.TransitionInput{OrderID: id, To: domain.StatusProcessing, Note: "picking"})
	require.NoError(t, err)
	require.Equal(t, domain.StatusProcessing, order.Status)
	require.Len(t, order.Timeline, 1)
	require.Equal(t, domain.StatusProcessing, order.Timeline[0].To)
}

func TestAddNote_AppendsTimelineEntry(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.New()
	repo.orders[id] = &domain.Order{ID: id, Status: domain.StatusProcessing}
	svc := newSvc(repo, &fakeCommitter{}, &fakeCheckout{}, &fakePayments{})

	order, err := svc.AddNote(context.Background(), id, "Waiting for carrier pickup", nil)

	require.NoError(t, err)
	require.Len(t, order.Timeline, 1)
	require.Equal(t, "Waiting for carrier pickup", order.Timeline[0].Note)
	require.Equal(t, domain.StatusProcessing, order.Timeline[0].To)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
