package orders

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	Create(ctx context.Context, o Order) error
	GetByID(ctx context.Context, id string) (Order, error)
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Create(ctx context.Context, o Order) error {
	const query = `
		INSERT INTO orders (id, customer_id, total_cents, status, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := s.pool.Exec(ctx, query, o.ID, o.CustomerID, o.TotalCents, o.Status, o.CreatedAt); err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetByID(ctx context.Context, id string) (Order, error) {
	const query = `
		SELECT id, customer_id, total_cents, status, created_at
		FROM orders
		WHERE id = $1
	`
	var o Order
	err := s.pool.QueryRow(ctx, query, id).Scan(
		&o.ID, &o.CustomerID, &o.TotalCents, &o.Status, &o.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}
		return Order{}, fmt.Errorf("query order %s: %w", id, err)
	}
	return o, nil
}
