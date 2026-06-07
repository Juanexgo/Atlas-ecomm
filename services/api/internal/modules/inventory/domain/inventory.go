// Package domain holds the Inventory bounded context's business rules.
// It depends on NOTHING external — no gin, no sql, no json tags. This is the business.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ── Errors (domain language, mapped to HTTP at the edge) ──────────────────
var (
	ErrInsufficientStock   = errors.New("insufficient available stock")
	ErrReservationNotFound = errors.New("reservation not found")
	ErrConcurrentUpdate    = errors.New("inventory level changed concurrently")
	ErrInvalidAdjustment   = errors.New("inventory adjustment must be non-zero")
	ErrNegativeStock       = errors.New("inventory adjustment would make on-hand stock negative")
	ErrInvalidTransfer     = errors.New("inventory transfer is invalid")
	ErrTransferNotFound    = errors.New("inventory transfer not found")
	ErrTransferNotOpen     = errors.New("inventory transfer is not in transit")
)

// ── Value objects ─────────────────────────────────────────────────────────

type ReservationStatus string

const (
	StatusHeld      ReservationStatus = "held"
	StatusCommitted ReservationStatus = "committed"
	StatusReleased  ReservationStatus = "released"
	StatusExpired   ReservationStatus = "expired"
)

// ReserveLine is a request to hold qty of a SKU.
type ReserveLine struct {
	SKUID uuid.UUID
	Qty   int
}

// ── Entities ────────────────────────────────────────────────────────────────

// Level is the maintained on-hand cache for a (sku, warehouse), with a version
// for optimistic concurrency. AvailableToSell is computed against held reservations.
type Level struct {
	SKUID        uuid.UUID
	WarehouseID  uuid.UUID
	OnHand       int
	Held         int // sum of currently-held reservation qty
	ReorderPoint int
	Version      int
}

func (l Level) AvailableToSell() int { return l.OnHand - l.Held }

func (l Level) IsLow() bool { return l.AvailableToSell() <= l.ReorderPoint }

type LevelView struct {
	SKUID         uuid.UUID
	SKUCode       string
	ProductTitle  string
	WarehouseID   uuid.UUID
	WarehouseCode string
	OnHand        int
	Held          int
	ReorderPoint  int
}

func (l LevelView) AvailableToSell() int { return l.OnHand - l.Held }

type WarehouseView struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

type TransferStatus string

const (
	TransferStatusInTransit TransferStatus = "in_transit"
	TransferStatusReceived  TransferStatus = "received"
)

type TransferLine struct {
	ID      uuid.UUID `json:"id"`
	SKUID   uuid.UUID `json:"sku_id"`
	SKUCode string    `json:"sku"`
	Qty     int       `json:"qty"`
}

type Transfer struct {
	ID            uuid.UUID      `json:"id"`
	FromWarehouse WarehouseView  `json:"from_warehouse"`
	ToWarehouse   WarehouseView  `json:"to_warehouse"`
	Status        TransferStatus `json:"status"`
	Lines         []TransferLine `json:"lines"`
	CreatedBy     *uuid.UUID     `json:"created_by"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	ReceivedAt    *time.Time     `json:"received_at"`
}

// Reservation is a temporary hold against available stock during checkout.
type Reservation struct {
	ID          uuid.UUID
	SKUID       uuid.UUID
	WarehouseID uuid.UUID
	Qty         int
	Status      ReservationStatus
	RefType     string
	RefID       uuid.UUID
	ExpiresAt   time.Time
	CreatedAt   time.Time
	ResolvedAt  *time.Time
}

func (r Reservation) IsExpired(now time.Time) bool {
	return r.Status == StatusHeld && now.After(r.ExpiresAt)
}

// ── Ports (repository interfaces) — implemented in infra/ ─────────────────

// UnitOfWork runs fn inside a single DB transaction; the repos handed to fn
// share that transaction. This is where the oversell-safe locking happens.
type UnitOfWork interface {
	Within(ctx context.Context, fn func(repo Repository) error) error
}

type Repository interface {
	// LockLevel selects a (sku,warehouse) level FOR UPDATE so concurrent
	// reservations serialize. Picks the warehouse with the most availability.
	LockBestWarehouse(ctx context.Context, skuID uuid.UUID, qty int) (Level, error)
	LockWarehouse(ctx context.Context, skuID, warehouseID uuid.UUID) (Level, error)
	ListLevels(ctx context.Context) ([]LevelView, error)
	SaveReservation(ctx context.Context, r Reservation) error
	UpdateLevelHeld(ctx context.Context, l Level) error
	ReservationsByRef(ctx context.Context, refType string, refID uuid.UUID) ([]Reservation, error)
	UpdateReservationStatus(ctx context.Context, id uuid.UUID, status ReservationStatus, now time.Time) error
	ExpiredHeld(ctx context.Context, now time.Time, limit int) ([]Reservation, error)
	AppendLedger(ctx context.Context, e LedgerEntry) error
	// AdjustOnHand applies a signed delta to on_hand for a specific (sku, warehouse)
	// and bumps its version. Used by Commit (sale) and adjustments.
	AdjustOnHand(ctx context.Context, skuID, warehouseID uuid.UUID, delta int) error
	ListWarehouses(ctx context.Context) ([]WarehouseView, error)
	CreateTransfer(ctx context.Context, transfer Transfer) error
	ListTransfers(ctx context.Context, limit int) ([]Transfer, error)
	LockTransfer(ctx context.Context, id uuid.UUID) (Transfer, error)
	EnsureLevel(ctx context.Context, skuID, warehouseID uuid.UUID) error
	UpdateTransferStatus(ctx context.Context, id uuid.UUID, status TransferStatus, now time.Time) error
}

type LedgerEntry struct {
	ID          uuid.UUID
	SKUID       uuid.UUID
	WarehouseID uuid.UUID
	QtyDelta    int
	Reason      string
	RefType     string
	RefID       uuid.UUID
	ActorID     *uuid.UUID
}

// ── Domain events ───────────────────────────────────────────────────────────

type StockReserved struct {
	ReservationID uuid.UUID
	SKUID         uuid.UUID
	Qty           int
	RefType       string
	RefID         uuid.UUID
}

func (StockReserved) Topic() string { return "inventory.reserved" }

type ReservationExpired struct {
	ReservationID uuid.UUID
	SKUID         uuid.UUID
	Qty           int
}

func (ReservationExpired) Topic() string { return "inventory.reservation_expired" }

type StockCommitted struct {
	SKUID   uuid.UUID
	Qty     int
	RefType string
	RefID   uuid.UUID
}

func (StockCommitted) Topic() string { return "inventory.committed" }

type LevelChanged struct {
	SKUID       uuid.UUID
	WarehouseID uuid.UUID
	Available   int
	IsLow       bool
}

func (LevelChanged) Topic() string { return "inventory.level_changed" }

type StockAdjusted struct {
	SKUID       uuid.UUID
	WarehouseID uuid.UUID
	QtyDelta    int
	ActorID     *uuid.UUID
}

func (StockAdjusted) Topic() string { return "inventory.adjusted" }

type TransferCreated struct {
	TransferID uuid.UUID
	ActorID    *uuid.UUID
}

func (TransferCreated) Topic() string { return "inventory.transfer_created" }

type TransferReceived struct {
	TransferID uuid.UUID
	ActorID    *uuid.UUID
}

func (TransferReceived) Topic() string { return "inventory.transfer_received" }
