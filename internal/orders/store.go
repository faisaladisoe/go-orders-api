package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	Create(ctx context.Context, o Order) error
	GetByID(ctx context.Context, id string) (Order, error)
	List(ctx context.Context, afterCreatedAt *time.Time, afterID string, limit int) ([]Order, error)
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

func (s *PostgresStore) List(ctx context.Context, afterCreatedAt *time.Time, afterID string, limit int) ([]Order, error) {
	const query = `
		SELECT id, customer_id, total_cents, status, created_at
		FROM orders
		WHERE ($1::timestamptz IS NULL OR (created_at, id) < ($1::timestamptz, $2::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`

	if limit < 1 {
		limit = 1
	}
	var afterIDParam any
	if afterID != "" {
		afterIDParam = afterID
	}
	rows, err := s.pool.Query(ctx, query, afterCreatedAt, afterIDParam, limit+1)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	orders := make([]Order, 0)
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.CustomerID, &o.TotalCents, &o.Status, &o.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	return orders, nil
}
