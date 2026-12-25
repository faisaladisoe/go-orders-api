package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	Create(ctx context.Context, o Order, key string, requestHash [32]byte, responseStatus int, responseBody []byte, expiresAt time.Time) (CreateOrderResult, error)
	GetByID(ctx context.Context, id string) (Order, error)
	List(ctx context.Context, afterCreatedAt *time.Time, afterID string, limit int) ([]Order, error)
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Create(ctx context.Context, o Order, key string, requestHash [32]byte, responseStatus int, responseBody []byte, expiresAt time.Time) (CreateOrderResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CreateOrderResult{}, fmt.Errorf("begin idempotent order transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		DELETE FROM idempotency_keys
		WHERE customer_id = $1 AND key = $2 AND expires_at <= NOW()
	`, o.CustomerID, key); err != nil {
		return CreateOrderResult{}, fmt.Errorf("delete expired idempotency key: %w", err)
	}

	const query = `
		INSERT INTO orders (id, customer_id, total_cents, status, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := tx.Exec(ctx, query, o.ID, o.CustomerID, o.TotalCents, o.Status, o.CreatedAt); err != nil {
		return CreateOrderResult{}, fmt.Errorf("insert order: %w", err)
	}

	const insertKeyQuery = `
		INSERT INTO idempotency_keys (
			customer_id, key, request_hash, response_status, response_body, order_id, expires_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (customer_id, key) DO NOTHING
	`
	tag, err := tx.Exec(ctx, insertKeyQuery, o.CustomerID, key, requestHash[:], responseStatus, responseBody, o.ID, expiresAt)
	if err != nil {
		return CreateOrderResult{}, fmt.Errorf("insert idempotency key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		if err := tx.Commit(ctx); err != nil {
			return CreateOrderResult{}, fmt.Errorf("commit idempotent order: %w", err)
		}
		return CreateOrderResult{StatusCode: responseStatus, Body: responseBody}, nil
	}

	const existingKeyQuery = `
		SELECT request_hash, response_status, response_body
		FROM idempotency_keys
		WHERE customer_id = $1 AND key = $2
	`
	var existingHash, existingBody []byte
	var existingStatus int
	if err := tx.QueryRow(ctx, existingKeyQuery, o.CustomerID, key).Scan(&existingHash, &existingStatus, &existingBody); err != nil {
		return CreateOrderResult{}, fmt.Errorf("query existing idempotency key: %w", err)
	}
	if !bytes.Equal(existingHash, requestHash[:]) {
		return CreateOrderResult{}, ErrIdempotencyConflict
	}
	if err := tx.Rollback(ctx); err != nil {
		return CreateOrderResult{}, fmt.Errorf("rollback duplicate order: %w", err)
	}
	return CreateOrderResult{StatusCode: existingStatus, Body: existingBody, Replayed: true}, nil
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
