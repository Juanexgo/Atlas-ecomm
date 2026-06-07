// Package domain holds the Fraud bounded context: a pure, deterministic risk
// scorer plus the score aggregate. Scoring is a pure function → trivially testable.
package domain

import (
	"context"

	"github.com/google/uuid"
)

type Level string

const (
	LevelLow    Level = "low"
	LevelMedium Level = "medium"
	LevelHigh   Level = "high"
)

// Signal is one weighted risk indicator that fired.
type Signal struct {
	Code   string  `json:"code"`
	Weight float64 `json:"weight"`
	Detail string  `json:"detail"`
}

// Score is the fraud assessment for an order.
type Score struct {
	OrderID uuid.UUID
	Score   float64 // 0.0 – 1.0
	Level   Level
	Signals []Signal
}

// Assessment is the input to the scorer (built from the order.placed event +
// any context the module gathers, e.g. recent order velocity for the customer).
type Assessment struct {
	OrderID        uuid.UUID
	Total          int64 // minor units
	IsGuest        bool
	RecentOrders   int // orders by this customer in the last hour
}

// Compute is the deterministic scoring rule set. Weights sum is clamped to [0,1].
func Compute(a Assessment) Score {
	var signals []Signal
	add := func(code string, w float64, detail string) {
		signals = append(signals, Signal{Code: code, Weight: w, Detail: detail})
	}

	switch {
	case a.Total > 200_000: // > $2,000
		add("very_high_value", 0.45, "order total exceeds $2,000")
	case a.Total > 50_000: // > $500
		add("high_value", 0.25, "order total exceeds $500")
	}
	if a.IsGuest {
		add("guest_checkout", 0.20, "no authenticated customer")
	}
	if a.Total%10_000 == 0 && a.Total > 0 {
		add("round_amount", 0.10, "suspiciously round order total")
	}
	if a.RecentOrders >= 3 {
		add("velocity", 0.35, "3+ orders from customer within the hour")
	}

	var total float64
	for _, s := range signals {
		total += s.Weight
	}
	if total > 1 {
		total = 1
	}

	return Score{OrderID: a.OrderID, Score: round3(total), Level: levelFor(total), Signals: signals}
}

func levelFor(score float64) Level {
	switch {
	case score >= 0.7:
		return LevelHigh
	case score >= 0.3:
		return LevelMedium
	default:
		return LevelLow
	}
}

func round3(f float64) float64 {
	return float64(int(f*1000+0.5)) / 1000
}

// ── Port + event ────────────────────────────────────────────────────────────
type Repository interface {
	Save(ctx context.Context, s Score) error
	List(ctx context.Context, level string) ([]Score, error)
}

// Scored is emitted after an order is assessed (consumed by the realtime Command
// Center in a later phase).
type Scored struct {
	OrderID uuid.UUID
	Level   Level
	Score   float64
}

func (Scored) Topic() string { return "fraud.scored" }
