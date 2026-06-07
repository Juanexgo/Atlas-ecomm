// Package app holds Inventory use cases. It orchestrates the domain + ports and
// owns the transaction boundary. No HTTP, no SQL dialect here.
package app

import (
	"context"
	"time"

	"github.com/atlas-commerce/api/internal/modules/inventory/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/google/uuid"
)

// Clock is injected so tests are deterministic (no time.Now() in business logic).
type Clock func() time.Time

type Service struct {
	uow   domain.UnitOfWork
	bus   *events.Bus
	clock Clock
	ttl   time.Duration
}

func NewService(uow domain.UnitOfWork, bus *events.Bus, clock Clock, ttl time.Duration) *Service {
	return &Service{uow: uow, bus: bus, clock: clock, ttl: ttl}
}

// ── DTOs ──────────────────────────────────────────────────────────────────
type ReserveInput struct {
	RefType string
	RefID   uuid.UUID
	Lines   []domain.ReserveLine
}

type ReservationDTO struct {
	ID          uuid.UUID `json:"id"`
	SKUID       uuid.UUID `json:"sku_id"`
	WarehouseID uuid.UUID `json:"warehouse_id"`
	Qty         int       `json:"qty"`
	Status      string    `json:"status"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type LevelDTO struct {
	SKUID         uuid.UUID `json:"sku_id"`
	SKUCode       string    `json:"sku"`
	ProductTitle  string    `json:"product_title"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseCode string    `json:"warehouse"`
	OnHand        int       `json:"on_hand"`
	Held          int       `json:"held"`
	Available     int       `json:"available"`
	ReorderPoint  int       `json:"reorder_point"`
}

type AdjustInput struct {
	SKUID       uuid.UUID
	WarehouseID uuid.UUID
	QtyDelta    int
	ActorID     *uuid.UUID
}

func (s *Service) List(ctx context.Context) ([]LevelDTO, error) {
	var out []LevelDTO
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		levels, err := repo.ListLevels(ctx)
		if err != nil {
			return err
		}
		out = make([]LevelDTO, 0, len(levels))
		for _, level := range levels {
			out = append(out, LevelDTO{
				SKUID: level.SKUID, SKUCode: level.SKUCode, ProductTitle: level.ProductTitle,
				WarehouseID: level.WarehouseID, WarehouseCode: level.WarehouseCode,
				OnHand: level.OnHand, Held: level.Held, Available: level.AvailableToSell(),
				ReorderPoint: level.ReorderPoint,
			})
		}
		return nil
	})
	return out, err
}

func (s *Service) Adjust(ctx context.Context, in AdjustInput) error {
	if in.QtyDelta == 0 {
		return domain.ErrInvalidAdjustment
	}
	var ev events.DomainEvent
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		level, err := repo.LockWarehouse(ctx, in.SKUID, in.WarehouseID)
		if err != nil {
			return err
		}
		if level.OnHand+in.QtyDelta < 0 {
			return domain.ErrNegativeStock
		}
		refID := uuid.New()
		if err := repo.AppendLedger(ctx, domain.LedgerEntry{
			ID: uuid.New(), SKUID: in.SKUID, WarehouseID: in.WarehouseID,
			QtyDelta: in.QtyDelta, Reason: "adjustment", RefType: "adjustment",
			RefID: refID, ActorID: in.ActorID,
		}); err != nil {
			return err
		}
		if err := repo.AdjustOnHand(ctx, in.SKUID, in.WarehouseID, in.QtyDelta); err != nil {
			return err
		}
		level.OnHand += in.QtyDelta
		ev = domain.LevelChanged{
			SKUID: level.SKUID, WarehouseID: level.WarehouseID,
			Available: level.AvailableToSell(), IsLow: level.IsLow(),
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.bus.Publish(ctx, ev)
	s.bus.Publish(ctx, domain.StockAdjusted{
		SKUID: in.SKUID, WarehouseID: in.WarehouseID, QtyDelta: in.QtyDelta, ActorID: in.ActorID,
	})
	return nil
}

type CreateTransferInput struct {
	FromWarehouseID uuid.UUID
	ToWarehouseID   uuid.UUID
	SKUID           uuid.UUID
	Qty             int
	ActorID         *uuid.UUID
}

func (s *Service) ListWarehouses(ctx context.Context) ([]domain.WarehouseView, error) {
	var out []domain.WarehouseView
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		var err error
		out, err = repo.ListWarehouses(ctx)
		return err
	})
	return out, err
}

func (s *Service) ListTransfers(ctx context.Context) ([]domain.Transfer, error) {
	out := []domain.Transfer{}
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		var err error
		out, err = repo.ListTransfers(ctx, 50)
		if out == nil {
			out = []domain.Transfer{}
		}
		return err
	})
	return out, err
}

func (s *Service) CreateTransfer(ctx context.Context, in CreateTransferInput) (domain.Transfer, error) {
	if in.FromWarehouseID == in.ToWarehouseID || in.Qty <= 0 {
		return domain.Transfer{}, domain.ErrInvalidTransfer
	}
	now := s.clock()
	transfer := domain.Transfer{
		ID: uuid.New(), FromWarehouse: domain.WarehouseView{ID: in.FromWarehouseID},
		ToWarehouse: domain.WarehouseView{ID: in.ToWarehouseID}, Status: domain.TransferStatusInTransit,
		CreatedBy: in.ActorID, CreatedAt: now, UpdatedAt: now,
		Lines: []domain.TransferLine{{ID: uuid.New(), SKUID: in.SKUID, Qty: in.Qty}},
	}
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		level, err := repo.LockWarehouse(ctx, in.SKUID, in.FromWarehouseID)
		if err != nil {
			return err
		}
		if level.AvailableToSell() < in.Qty {
			return domain.ErrInsufficientStock
		}
		if err := repo.CreateTransfer(ctx, transfer); err != nil {
			return err
		}
		if err := repo.AppendLedger(ctx, domain.LedgerEntry{
			ID: uuid.New(), SKUID: in.SKUID, WarehouseID: in.FromWarehouseID,
			QtyDelta: -in.Qty, Reason: "transfer_out", RefType: "transfer",
			RefID: transfer.ID, ActorID: in.ActorID,
		}); err != nil {
			return err
		}
		return repo.AdjustOnHand(ctx, in.SKUID, in.FromWarehouseID, -in.Qty)
	})
	if err != nil {
		return domain.Transfer{}, err
	}
	s.bus.Publish(ctx, domain.TransferCreated{TransferID: transfer.ID, ActorID: in.ActorID})
	return transfer, nil
}

func (s *Service) ReceiveTransfer(ctx context.Context, id uuid.UUID, actorID *uuid.UUID) (domain.Transfer, error) {
	now := s.clock()
	var transfer domain.Transfer
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		var err error
		transfer, err = repo.LockTransfer(ctx, id)
		if err != nil {
			return err
		}
		if transfer.Status != domain.TransferStatusInTransit {
			return domain.ErrTransferNotOpen
		}
		for _, line := range transfer.Lines {
			if err := repo.EnsureLevel(ctx, line.SKUID, transfer.ToWarehouse.ID); err != nil {
				return err
			}
			if _, err := repo.LockWarehouse(ctx, line.SKUID, transfer.ToWarehouse.ID); err != nil {
				return err
			}
			if err := repo.AppendLedger(ctx, domain.LedgerEntry{
				ID: uuid.New(), SKUID: line.SKUID, WarehouseID: transfer.ToWarehouse.ID,
				QtyDelta: line.Qty, Reason: "transfer_in", RefType: "transfer",
				RefID: transfer.ID, ActorID: actorID,
			}); err != nil {
				return err
			}
			if err := repo.AdjustOnHand(ctx, line.SKUID, transfer.ToWarehouse.ID, line.Qty); err != nil {
				return err
			}
		}
		if err := repo.UpdateTransferStatus(ctx, id, domain.TransferStatusReceived, now); err != nil {
			return err
		}
		transfer.Status = domain.TransferStatusReceived
		transfer.UpdatedAt = now
		transfer.ReceivedAt = &now
		return nil
	})
	if err != nil {
		return domain.Transfer{}, err
	}
	s.bus.Publish(ctx, domain.TransferReceived{TransferID: id, ActorID: actorID})
	return transfer, nil
}

// Reserve atomically holds stock for every line against available_to_sell.
// All lines succeed or the whole transaction rolls back (no partial holds).
// Concurrency-safe: LockBestWarehouse takes a row lock so two buyers can't
// both reserve the last unit.
func (s *Service) Reserve(ctx context.Context, in ReserveInput) ([]ReservationDTO, error) {
	now := s.clock()
	expiresAt := now.Add(s.ttl)
	var out []ReservationDTO
	var emitted []events.DomainEvent

	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		out = out[:0]
		emitted = emitted[:0]
		for _, line := range in.Lines {
			level, err := repo.LockBestWarehouse(ctx, line.SKUID, line.Qty)
			if err != nil {
				return err // ErrInsufficientStock bubbles up → 409
			}
			if level.AvailableToSell() < line.Qty {
				return domain.ErrInsufficientStock
			}

			res := domain.Reservation{
				ID:          uuid.New(),
				SKUID:       line.SKUID,
				WarehouseID: level.WarehouseID,
				Qty:         line.Qty,
				Status:      domain.StatusHeld,
				RefType:     in.RefType,
				RefID:       in.RefID,
				ExpiresAt:   expiresAt,
				CreatedAt:   now,
			}
			if err := repo.SaveReservation(ctx, res); err != nil {
				return err
			}

			level.Held += line.Qty
			if err := repo.UpdateLevelHeld(ctx, level); err != nil {
				return err // includes ErrConcurrentUpdate on version mismatch
			}

			out = append(out, toDTO(res))
			emitted = append(emitted,
				domain.StockReserved{ReservationID: res.ID, SKUID: res.SKUID, Qty: res.Qty, RefType: res.RefType, RefID: res.RefID},
				domain.LevelChanged{SKUID: level.SKUID, WarehouseID: level.WarehouseID, Available: level.AvailableToSell(), IsLow: level.IsLow()},
			)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Publish only after commit succeeded.
	for _, e := range emitted {
		s.bus.Publish(ctx, e)
	}
	return out, nil
}

// Release frees all held reservations for a ref (e.g. checkout cancelled/expired).
func (s *Service) Release(ctx context.Context, refType string, refID uuid.UUID) error {
	now := s.clock()
	return s.uow.Within(ctx, func(repo domain.Repository) error {
		rs, err := repo.ReservationsByRef(ctx, refType, refID)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if r.Status != domain.StatusHeld {
				continue
			}
			if err := repo.UpdateReservationStatus(ctx, r.ID, domain.StatusReleased, now); err != nil {
				return err
			}
			level, err := repo.LockBestWarehouse(ctx, r.SKUID, 0)
			if err != nil {
				return err
			}
			level.Held -= r.Qty
			if err := repo.UpdateLevelHeld(ctx, level); err != nil {
				return err
			}
		}
		return nil
	})
}

// Commit converts held reservations for a ref into an actual stock decrement:
// reservation held→committed, on_hand reduced, and a sale ledger entry appended.
// Called when an order is placed. on_hand drops with held, so available is unchanged.
func (s *Service) Commit(ctx context.Context, refType string, refID uuid.UUID) error {
	now := s.clock()
	var emitted []events.DomainEvent
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		emitted = emitted[:0]
		rs, err := repo.ReservationsByRef(ctx, refType, refID)
		if err != nil {
			return err
		}
		for _, r := range rs {
			if r.Status != domain.StatusHeld {
				continue
			}
			if err := repo.UpdateReservationStatus(ctx, r.ID, domain.StatusCommitted, now); err != nil {
				return err
			}
			if err := repo.AppendLedger(ctx, domain.LedgerEntry{
				ID: uuid.New(), SKUID: r.SKUID, WarehouseID: r.WarehouseID,
				QtyDelta: -r.Qty, Reason: "sale", RefType: refType, RefID: refID,
			}); err != nil {
				return err
			}
			if err := repo.AdjustOnHand(ctx, r.SKUID, r.WarehouseID, -r.Qty); err != nil {
				return err
			}
			emitted = append(emitted, domain.StockCommitted{SKUID: r.SKUID, Qty: r.Qty, RefType: refType, RefID: refID})
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, e := range emitted {
		s.bus.Publish(ctx, e)
	}
	return nil
}

// Restock returns units to stock (e.g. an approved return). It adds to the
// warehouse holding the SKU and appends a "return" ledger entry.
func (s *Service) Restock(ctx context.Context, skuID uuid.UUID, qty int, refID uuid.UUID) error {
	if qty <= 0 {
		return nil
	}
	var ev events.DomainEvent
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		level, err := repo.LockBestWarehouse(ctx, skuID, 0)
		if err != nil {
			return err
		}
		if err := repo.AppendLedger(ctx, domain.LedgerEntry{
			ID: uuid.New(), SKUID: skuID, WarehouseID: level.WarehouseID,
			QtyDelta: qty, Reason: "return", RefType: "return", RefID: refID,
		}); err != nil {
			return err
		}
		if err := repo.AdjustOnHand(ctx, skuID, level.WarehouseID, qty); err != nil {
			return err
		}
		level.OnHand += qty
		ev = domain.LevelChanged{SKUID: skuID, WarehouseID: level.WarehouseID, Available: level.AvailableToSell(), IsLow: level.IsLow()}
		return nil
	})
	if err != nil {
		return err
	}
	if ev != nil {
		s.bus.Publish(ctx, ev)
	}
	return nil
}

// SweepExpired is run by the background sweeper. It releases stale holds and emits
// ReservationExpired so the stock returns to available automatically.
func (s *Service) SweepExpired(ctx context.Context, limit int) (int, error) {
	now := s.clock()
	var expired []domain.Reservation
	err := s.uow.Within(ctx, func(repo domain.Repository) error {
		var err error
		expired, err = repo.ExpiredHeld(ctx, now, limit)
		if err != nil {
			return err
		}
		for _, r := range expired {
			if err := repo.UpdateReservationStatus(ctx, r.ID, domain.StatusExpired, now); err != nil {
				return err
			}
			level, err := repo.LockBestWarehouse(ctx, r.SKUID, 0)
			if err != nil {
				return err
			}
			level.Held -= r.Qty
			if err := repo.UpdateLevelHeld(ctx, level); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, r := range expired {
		s.bus.Publish(ctx, domain.ReservationExpired{ReservationID: r.ID, SKUID: r.SKUID, Qty: r.Qty})
	}
	return len(expired), nil
}

func toDTO(r domain.Reservation) ReservationDTO {
	return ReservationDTO{
		ID: r.ID, SKUID: r.SKUID, WarehouseID: r.WarehouseID,
		Qty: r.Qty, Status: string(r.Status), ExpiresAt: r.ExpiresAt,
	}
}
