package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/faisaladisoe/go-orders-api/internal/platform/config"
	"github.com/faisaladisoe/go-orders-api/internal/platform/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}

	databaseURL := cfg.DatabaseURL
	if databaseURL == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		logger.Error("connect db failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		logger.Error("migration failed", "err", err)
		os.Exit(1)
	}

	logger.Info("migrations up to date")
}
