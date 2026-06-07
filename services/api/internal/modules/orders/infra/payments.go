package infra

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecordedGateway stores an append-only payment observation after the configured
// provider succeeds. The idempotency key makes webhook retries a no-op.
type RecordedGateway struct {
	pool     *pgxpool.Pool
	provider string
}

func NewRecordedGateway(pool *pgxpool.Pool, provider string) *RecordedGateway {
	return &RecordedGateway{pool: pool, provider: provider}
}

func NewMockGateway(pool *pgxpool.Pool) *RecordedGateway { return NewRecordedGateway(pool, "mock") }

func (g *RecordedGateway) Capture(ctx context.Context, orderID uuid.UUID, amount int64, currency, idempotencyKey string) error {
	const q = `INSERT INTO payments (id, order_id, idempotency_key, provider, kind, amount, currency, status)
	           VALUES ($1,$2,$3,$4,'capture',$5,$6,'succeeded')
	           ON CONFLICT (idempotency_key) DO NOTHING`
	_, err := g.pool.Exec(ctx, q, uuid.New(), orderID, idempotencyKey, g.provider, amount, currency)
	return err
}
