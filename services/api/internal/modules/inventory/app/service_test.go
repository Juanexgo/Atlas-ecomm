package app_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/atlas-commerce/api/internal/modules/inventory/app"
	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// fakeRepo is an in-memory, mutex-guarded Repository + UnitOfWork. It models the
// row lock by serializing all Within() calls, exactly like SELECT ... FOR UPDATE.
type fakeRepo struct {
	mu        sync.Mutex
	levels    map[uuid.UUID]*domain.Level
	res       map[uuid.UUID]*domain.Reservation
	transfers map[uuid.UUID]*domain.Transfer
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		levels: map[uuid.UUID]*domain.Level{}, res: map[uuid.UUID]*domain.Reservation{},
		transfers: map[uuid.UUID]*domain.Transfer{},
	}
}

func (f *fakeRepo) Within(ctx context.Context, fn func(domain.Repository) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fn(f)
}

func (f *fakeRepo) LockBestWarehouse(_ context.Context, skuID uuid.UUID, _ int) (domain.Level, error) {
	l, ok := f.levels[skuID]
	if !ok {
		return domain.Level{}, domain.ErrInsufficientStock
	}
	return *l, nil
}
func (f *fakeRepo) LockWarehouse(_ context.Context, skuID, _ uuid.UUID) (domain.Level, error) {
	return f.LockBestWarehouse(context.Background(), skuID, 0)
}
func (f *fakeRepo) ListLevels(context.Context) ([]domain.LevelView, error) { return nil, nil }
func (f *fakeRepo) SaveReservation(_ context.Context, r domain.Reservation) error {
	cp := r
	f.res[r.ID] = &cp
	f.recomputeHeld(r.SKUID)
	return nil
}

// UpdateLevelHeld only enforces the optimistic version + bumps it. Held is DERIVED
// from the reservations table (recomputeHeld), exactly like the Postgres adapter —
// so the service's in-memory Held bookkeeping is intentionally not persisted here.
func (f *fakeRepo) UpdateLevelHeld(_ context.Context, l domain.Level) error {
	cur := f.levels[l.SKUID]
	if cur.Version != l.Version {
		return domain.ErrConcurrentUpdate
	}
	cur.Version++
	return nil
}

// recomputeHeld sets the cached Held to the sum of currently-held reservations.
func (f *fakeRepo) recomputeHeld(skuID uuid.UUID) {
	held := 0
	for _, r := range f.res {
		if r.SKUID == skuID && r.Status == domain.StatusHeld {
			held += r.Qty
		}
	}
	if lvl := f.levels[skuID]; lvl != nil {
		lvl.Held = held
	}
}
func (f *fakeRepo) ReservationsByRef(_ context.Context, _ string, refID uuid.UUID) ([]domain.Reservation, error) {
	var out []domain.Reservation
	for _, r := range f.res {
		if r.RefID == refID {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *fakeRepo) UpdateReservationStatus(_ context.Context, id uuid.UUID, s domain.ReservationStatus, now time.Time) error {
	r := f.res[id]
	r.Status = s
	r.ResolvedAt = &now
	f.recomputeHeld(r.SKUID) // leaving 'held' frees the hold, like the SQL SUM
	return nil
}
func (f *fakeRepo) ExpiredHeld(_ context.Context, now time.Time, _ int) ([]domain.Reservation, error) {
	var out []domain.Reservation
	for _, r := range f.res {
		if r.IsExpired(now) {
			out = append(out, *r)
		}
	}
	return out, nil
}
func (f *fakeRepo) AppendLedger(context.Context, domain.LedgerEntry) error { return nil }
func (f *fakeRepo) AdjustOnHand(_ context.Context, skuID, _ uuid.UUID, delta int) error {
	f.levels[skuID].OnHand += delta
	return nil
}
func (f *fakeRepo) ListWarehouses(context.Context) ([]domain.WarehouseView, error) { return nil, nil }
func (f *fakeRepo) CreateTransfer(_ context.Context, transfer domain.Transfer) error {
	cp := transfer
	f.transfers[transfer.ID] = &cp
	return nil
}
func (f *fakeRepo) ListTransfers(context.Context, int) ([]domain.Transfer, error) { return nil, nil }
func (f *fakeRepo) LockTransfer(_ context.Context, id uuid.UUID) (domain.Transfer, error) {
	transfer, ok := f.transfers[id]
	if !ok {
		return domain.Transfer{}, domain.ErrTransferNotFound
	}
	return *transfer, nil
}
func (f *fakeRepo) EnsureLevel(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (f *fakeRepo) UpdateTransferStatus(_ context.Context, id uuid.UUID, status domain.TransferStatus, now time.Time) error {
	transfer := f.transfers[id]
	transfer.Status = status
	transfer.UpdatedAt = now
	transfer.ReceivedAt = &now
	return nil
}

func fixedClock(t time.Time) app.Clock { return func() time.Time { return t } }

func TestReserve_HoldsStock(t *testing.T) {
	sku := uuid.New()
	wh := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: wh, OnHand: 5}

	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), 15*time.Minute)
	got, err := svc.Reserve(context.Background(), app.ReserveInput{
		RefType: "checkout_session", RefID: uuid.New(),
		Lines: []domain.ReserveLine{{SKUID: sku, Qty: 3}},
	})

	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, 3, repo.levels[sku].Held)
	require.Equal(t, 2, repo.levels[sku].AvailableToSell())
}

func TestReserve_RejectsOversell(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 2}

	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), 15*time.Minute)
	_, err := svc.Reserve(context.Background(), app.ReserveInput{
		RefType: "checkout_session", RefID: uuid.New(),
		Lines: []domain.ReserveLine{{SKUID: sku, Qty: 5}},
	})
	require.ErrorIs(t, err, domain.ErrInsufficientStock)
}

// Two concurrent buyers, 1 unit left: exactly one must win.
func TestReserve_ConcurrentNoOversell(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 1}
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), 15*time.Minute)

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = svc.Reserve(context.Background(), app.ReserveInput{
				RefType: "checkout_session", RefID: uuid.New(),
				Lines: []domain.ReserveLine{{SKUID: sku, Qty: 1}},
			})
		}(i)
	}
	wg.Wait()

	wins, losses := 0, 0
	for _, e := range results {
		if e == nil {
			wins++
		} else {
			losses++
		}
	}
	require.Equal(t, 1, wins, "exactly one buyer should win the last unit")
	require.Equal(t, 1, losses)
	require.Equal(t, 1, repo.levels[sku].Held)
}

func TestCommit_DecrementsOnHandAndKeepsAvailableConsistent(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 10}
	ref := uuid.New()
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), 15*time.Minute)

	_, err := svc.Reserve(context.Background(), app.ReserveInput{
		RefType: "checkout_session", RefID: ref,
		Lines: []domain.ReserveLine{{SKUID: sku, Qty: 3}},
	})
	require.NoError(t, err)
	require.Equal(t, 7, repo.levels[sku].AvailableToSell()) // 10 - 3 held

	require.NoError(t, svc.Commit(context.Background(), "checkout_session", ref))
	require.Equal(t, 7, repo.levels[sku].OnHand, "on_hand drops by committed qty")
	require.Equal(t, 0, repo.levels[sku].Held, "held drops to 0 after commit")
	require.Equal(t, 7, repo.levels[sku].AvailableToSell(), "available stays consistent")
}

func TestSweepExpired_ReleasesHolds(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 5}
	start := time.Unix(1000, 0)
	svc := app.NewService(repo, events.NewBus(), fixedClock(start), time.Minute)

	_, err := svc.Reserve(context.Background(), app.ReserveInput{
		RefType: "checkout_session", RefID: uuid.New(),
		Lines: []domain.ReserveLine{{SKUID: sku, Qty: 4}},
	})
	require.NoError(t, err)
	require.Equal(t, 4, repo.levels[sku].Held)

	// Advance past TTL and sweep.
	later := app.NewService(repo, events.NewBus(), fixedClock(start.Add(2*time.Minute)), time.Minute)
	n, err := later.SweepExpired(context.Background(), 100)
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 0, repo.levels[sku].Held, "expired hold must return to available")
}

func TestAdjust_ChangesOnHand(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 5}
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), time.Minute)

	require.NoError(t, svc.Adjust(context.Background(), app.AdjustInput{
		SKUID: sku, WarehouseID: repo.levels[sku].WarehouseID, QtyDelta: 7,
	}))
	require.Equal(t, 12, repo.levels[sku].OnHand)
}

func TestAdjust_RejectsNegativeOnHand(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 2}
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), time.Minute)

	err := svc.Adjust(context.Background(), app.AdjustInput{
		SKUID: sku, WarehouseID: repo.levels[sku].WarehouseID, QtyDelta: -3,
	})
	require.ErrorIs(t, err, domain.ErrNegativeStock)
}

func TestCreateTransfer_MovesStockIntoTransit(t *testing.T) {
	sku := uuid.New()
	from, to := uuid.New(), uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: from, OnHand: 8}
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), time.Minute)

	transfer, err := svc.CreateTransfer(context.Background(), app.CreateTransferInput{
		FromWarehouseID: from, ToWarehouseID: to, SKUID: sku, Qty: 3,
	})

	require.NoError(t, err)
	require.Equal(t, domain.TransferStatusInTransit, transfer.Status)
	require.Equal(t, 5, repo.levels[sku].OnHand)
	require.Contains(t, repo.transfers, transfer.ID)
}

func TestCreateTransfer_RejectsOversell(t *testing.T) {
	sku := uuid.New()
	repo := newFakeRepo()
	repo.levels[sku] = &domain.Level{SKUID: sku, WarehouseID: uuid.New(), OnHand: 2}
	svc := app.NewService(repo, events.NewBus(), fixedClock(time.Unix(0, 0)), time.Minute)

	_, err := svc.CreateTransfer(context.Background(), app.CreateTransferInput{
		FromWarehouseID: repo.levels[sku].WarehouseID, ToWarehouseID: uuid.New(), SKUID: sku, Qty: 3,
	})

	require.ErrorIs(t, err, domain.ErrInsufficientStock)
}
