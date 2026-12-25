package orders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	platformdb "github.com/faisaladisoe/go-orders-api/internal/platform/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestPostgresStoreIntegration(t *testing.T) {
	testPool, store := newIntegrationStore(t)
	ctx := context.Background()

	want := Order{
		ID:         "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d11",
		CustomerID: "customer-integration-test",
		TotalCents: 7250,
		Status:     StatusPending,
		CreatedAt:  time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC),
	}

	if err := store.Create(ctx, want); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := store.GetByID(ctx, want.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.ID != want.ID ||
		got.CustomerID != want.CustomerID ||
		got.TotalCents != want.TotalCents ||
		got.Status != want.Status ||
		!got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("GetByID() = %+v, want %+v", got, want)
	}

	const missingID = "9c463f81-6c8c-4dd1-93b0-7e8d2804a334"
	if _, err := store.GetByID(ctx, missingID); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetByID() for missing order error = %v, want %v", err, ErrNotFound)
	}

	if err := testPool.Ping(ctx); err != nil {
		t.Errorf("database connection lost during test: %v", err)
	}
}

func TestPostgresStoreListIntegration(t *testing.T) {
	_, store := newIntegrationStore(t)
	ctx := context.Background()

	orders := []Order{
		{
			ID:         "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d21",
			CustomerID: "customer-list-1",
			TotalCents: 1000,
			Status:     StatusPending,
			CreatedAt:  time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC),
		},
		{
			ID:         "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d22",
			CustomerID: "customer-list-2",
			TotalCents: 2000,
			Status:     StatusPending,
			CreatedAt:  time.Date(2026, time.December, 25, 11, 0, 0, 0, time.UTC),
		},
		{
			ID:         "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d23",
			CustomerID: "customer-list-3",
			TotalCents: 3000,
			Status:     StatusPending,
			CreatedAt:  time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC),
		},
	}
	for _, order := range orders {
		if err := store.Create(ctx, order); err != nil {
			t.Fatalf("Create(%s) error = %v", order.ID, err)
		}
	}

	firstPage, err := store.List(ctx, nil, "", 2)
	if err != nil {
		t.Fatalf("first List() error = %v", err)
	}
	if len(firstPage) != 3 {
		t.Fatalf("first List() rows = %d, want limit + 1 = 3", len(firstPage))
	}
	if firstPage[0].ID != orders[0].ID || firstPage[1].ID != orders[1].ID {
		t.Errorf("first page ordering = [%s %s], want newest two [%s %s]",
			firstPage[0].ID, firstPage[1].ID, orders[0].ID, orders[1].ID)
	}

	after := orders[1].CreatedAt
	secondPage, err := store.List(ctx, &after, orders[1].ID, 2)
	if err != nil {
		t.Fatalf("second List() error = %v", err)
	}
	if len(secondPage) != 1 {
		t.Fatalf("second List() rows = %d, want 1", len(secondPage))
	}
	if secondPage[0].ID != orders[2].ID {
		t.Errorf("second page ID = %s, want %s", secondPage[0].ID, orders[2].ID)
	}
}

func newIntegrationStore(t *testing.T) (*pgxpool.Pool, *PostgresStore) {
	t.Helper()

	if err := godotenv.Load(filepath.Join("..", "..", ".env")); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("load test environment: %v", err)
	}

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("create admin database pool: %v", err)
	}

	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Fatalf("ping test database: %v", err)
	}

	schema := fmt.Sprintf("orders_it_%d", time.Now().UnixNano())
	schemaIdentifier := pgx.Identifier{schema}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schemaIdentifier); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated test schema: %v", err)
	}

	var testPool *pgxpool.Pool
	t.Cleanup(func() {
		if testPool != nil {
			testPool.Close()
		}
		if _, err := adminPool.Exec(context.Background(), "DROP SCHEMA "+schemaIdentifier+" CASCADE"); err != nil {
			t.Errorf("drop isolated test schema: %v", err)
		}
		adminPool.Close()
	})

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	poolConfig.ConnConfig.RuntimeParams["search_path"] = schemaIdentifier

	testPool, err = pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create isolated test pool: %v", err)
	}
	if err := testPool.Ping(ctx); err != nil {
		t.Fatalf("ping isolated test pool: %v", err)
	}

	if err := platformdb.Migrate(ctx, testPool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	if err := platformdb.Migrate(ctx, testPool); err != nil {
		t.Fatalf("reapply migrations: %v", err)
	}

	return testPool, NewPostgresStore(testPool)
}
