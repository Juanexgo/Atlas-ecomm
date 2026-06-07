// Package domain holds the Orders bounded context: the order aggregate, its
// finite-state machine, lines (immutable snapshots), and an immutable timeline.
// Pure Go; depends on no other module.
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrOrderNotFound     = errors.New("order not found")
	ErrIllegalTransition = errors.New("illegal order state transition")
	ErrCheckoutNotOpen   = errors.New("checkout session is not open")
	ErrForbidden         = errors.New("resource does not belong to this user")
	ErrNoteRequired      = errors.New("order note is required")
)

// Status is the order lifecycle state.
type Status string

const (
	StatusCreated    Status = "created"
	StatusProcessing Status = "processing"
	StatusPacked     Status = "packed"
	StatusShipped    Status = "shipped"
	StatusDelivered  Status = "delivered"
	StatusReturned   Status = "returned"
	StatusCancelled  Status = "cancelled"
)

// transitions defines the FSM. A state maps to the set of states reachable from it.
var transitions = map[Status]map[Status]bool{
	StatusCreated:    {StatusProcessing: true, StatusCancelled: true},
	StatusProcessing: {StatusPacked: true, StatusCancelled: true},
	StatusPacked:     {StatusShipped: true, StatusCancelled: true},
	StatusShipped:    {StatusDelivered: true},
	StatusDelivered:  {StatusReturned: true},
	StatusReturned:   {},
	StatusCancelled:  {},
}

// CanTransition reports whether from→to is a legal move.
func CanTransition(from, to Status) bool { return transitions[from][to] }

// OrderLine is an immutable snapshot taken at placement (title/sku/price frozen).
type OrderLine struct {
	ID            uuid.UUID
	SKUID         uuid.UUID
	TitleSnapshot string
	SKUSnapshot   string
	UnitPrice     int64
	Qty           int
	LineTotal     int64
}

// TimelineEntry is one immutable state-change record.
type TimelineEntry struct {
	From      *Status
	To        Status
	Note      string
	ActorID   *uuid.UUID
	CreatedAt time.Time
}

// Order is the aggregate root.
type Order struct {
	ID       uuid.UUID
	Number   string
	UserID   *uuid.UUID
	Status   Status
	Subtotal int64
	Discount int64
	Shipping int64
	Tax      int64
	Total    int64
	Currency string
	CouponID *uuid.UUID
	Lines    []OrderLine
	Timeline []TimelineEntry
	Version  int
	PlacedAt time.Time
}

// ── Ports ───────────────────────────────────────────────────────────────────

type Repository interface {
	Create(ctx context.Context, o Order, first TimelineEntry) error
	ByID(ctx context.Context, id uuid.UUID) (Order, error)
	List(ctx context.Context, status string, page, perPage int) ([]Order, int, error)
	ListByUser(ctx context.Context, userID uuid.UUID, page, perPage int) ([]Order, int, error)
	// Transition atomically checks version, updates status, and appends a timeline row.
	Transition(ctx context.Context, id uuid.UUID, to Status, entry TimelineEntry, version int) error
	AppendNote(ctx context.Context, id uuid.UUID, entry TimelineEntry) error
	NextNumber(ctx context.Context) (string, error)
}

// Committer is satisfied by the Inventory context (adapter in composition root).
type Committer interface {
	Commit(ctx context.Context, refType string, refID uuid.UUID) error
}

// CheckoutView is the read projection Orders needs from the Checkout context.
type CheckoutView struct {
	ID       uuid.UUID
	UserID   *uuid.UUID
	Status   string
	Lines    []CheckoutLine
	Subtotal int64
	Discount int64
	Total    int64
	Currency string
	CouponID *uuid.UUID
}

type CheckoutLine struct {
	SKUID     uuid.UUID
	UnitPrice int64
	Qty       int
}

// Checkout is satisfied by an adapter over the Checkout service.
type Checkout interface {
	Load(ctx context.Context, sessionID uuid.UUID) (CheckoutView, error)
	MarkCompleted(ctx context.Context, sessionID uuid.UUID) error
}

// PaymentGateway is the (mock) payment port: idempotent capture.
type PaymentGateway interface {
	Capture(ctx context.Context, orderID uuid.UUID, amount int64, currency, idempotencyKey string) error
}

// ── Domain events ─────────────────────────────────────────────────────────
type OrderPlaced struct {
	OrderID uuid.UUID
	UserID  *uuid.UUID
	Total   int64
}

func (OrderPlaced) Topic() string { return "order.placed" }

type OrderStateChanged struct {
	OrderID uuid.UUID
	From    Status
	To      Status
	ActorID *uuid.UUID
}

func (OrderStateChanged) Topic() string { return "order.state_changed" }
