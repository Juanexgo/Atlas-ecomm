package infra

import (
	"context"
	"encoding/json"

	"github.com/atlas-commerce/api/internal/modules/fraud/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

func (r *Repo) Save(ctx context.Context, s domain.Score) error {
	signals, _ := json.Marshal(s.Signals)
	const q = `INSERT INTO fraud_scores (order_id, score, level, signals)
	           VALUES ($1,$2,$3,$4)
	           ON CONFLICT (order_id) DO UPDATE SET score = $2, level = $3, signals = $4`
	_, err := r.pool.Exec(ctx, q, s.OrderID, s.Score, string(s.Level), signals)
	return err
}

func (r *Repo) List(ctx context.Context, level string) ([]domain.Score, error) {
	q := `SELECT order_id, score, level, signals FROM fraud_scores`
	args := []any{}
	if level != "" {
		q += ` WHERE level = $1`
		args = append(args, level)
	}
	q += ` ORDER BY score DESC LIMIT 200`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Score
	for rows.Next() {
		var s domain.Score
		var lvl string
		var signals []byte
		if err := rows.Scan(&s.OrderID, &s.Score, &lvl, &signals); err != nil {
			return nil, err
		}
		s.Level = domain.Level(lvl)
		_ = json.Unmarshal(signals, &s.Signals)
		out = append(out, s)
	}
	return out, rows.Err()
}
