// Package domain holds the Returns bounded context: return requests, their approval
// FSM, and the ports for refunding (payments) and restocking (inventory).
package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrReturnNotFound    = errors.New("return request not found")
	ErrIllegalTransition = errors.New("illegal return state transition")
	ErrNoLines           = errors.New("return must include at least one line")
	ErrForbidden         = errors.New("order does not belong to this user")
)

type Status string

const (
	StatusRequested Status = "requested"
	StatusApproved  Status = "approved"
	StatusRejected  Status = "rejected"
	StatusRefunded  Status = "refunded"
	StatusClosed    Status = "closed"
)

var transitions = map[Status]map[Status]bool{
	StatusRequested: {StatusApproved: true, StatusRejected: true},
	StatusApproved:  {StatusRefunded: true},
	StatusRefunded:  {StatusClosed: true},
	StatusRejected:  {},
	StatusClosed:    {},
}

func CanTransition(from, to Status) bool { return transitions[from][to] }

type Line struct {
	ID          uuid.UUID
	OrderLineID uuid.UUID
	SKUID       uuid.UUID
	Qty         int
	Restock     bool
}

type ReturnRequest struct {
	ID           uuid.UUID
	OrderID      uuid.UUID
	OrderNumber  string
	Status       Status
	Reason       string
	RefundAmount int64
	Currency     string
	ApprovedBy   *uuid.UUID
	Lines        []Line
	CreatedAt    time.Time
}

// ── Ports ───────────────────────────────────────────────────────────────────
type Repository interface {
	Create(ctx context.Context, r ReturnRequest) error
	ByID(ctx context.Context, id uuid.UUID) (ReturnRequest, error)
	ListByOrder(ctx context.Context, orderID uuid.UUID) ([]ReturnRequest, error)
	List(ctx context.Context, status string, page, perPage int) ([]ReturnRequest, int, error)
	Update(ctx context.Context, r ReturnRequest) error
}

type OrderAuthorizer interface {
	OwnedBy(ctx context.Context, orderID, userID uuid.UUID) (bool, error)
}

// Refunder issues a refund (mock payments adapter). Idempotent on key.
type Refunder interface {
	Refund(ctx context.Context, orderID uuid.UUID, amount int64, currency, idempotencyKey string) error
}

// Restocker returns units to inventory (satisfied by the inventory service).
type Restocker interface {
	Restock(ctx context.Context, skuID uuid.UUID, qty int, refID uuid.UUID) error
}

// ── Events ────────────────────────────────────────────────────────────────
type ReturnRequested struct {
	ReturnID uuid.UUID
	OrderID  uuid.UUID
	ActorID  *uuid.UUID
}

func (ReturnRequested) Topic() string { return "return.requested" }

type ReturnRefunded struct {
	ReturnID uuid.UUID
	Amount   int64
	ActorID  *uuid.UUID
}

func (ReturnRefunded) Topic() string { return "return.refunded" }

type ReturnApproved struct {
	ReturnID uuid.UUID
	ActorID  *uuid.UUID
}

func (ReturnApproved) Topic() string { return "return.approved" }

type ReturnRejected struct {
	ReturnID uuid.UUID
	ActorID  *uuid.UUID
}

func (ReturnRejected) Topic() string { return "return.rejected" }
