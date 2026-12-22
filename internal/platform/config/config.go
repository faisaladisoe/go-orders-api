package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Env               string
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func Load() (Config, error) {
	cfg := Config{
		Env:               envOrDefault("APP_ENV", "local"),
		Addr:              envOrDefault("HTTP_ADDR", ":8080"),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 & time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       1 * time.Minute,
		ShutdownTimeout:   10 * time.Second,
	}

	if v := os.Getenv("SHUTDOWN_TIMEOUT_SEC"); v != "" {
		sec, err := strconv.Atoi(v)
		if err != nil || sec <= 0 {
			return Config{}, errors.New("invalid SHUTDOWN_TIMEOUT_SEC")
		}
		cfg.ShutdownTimeout = time.Duration(sec) * time.Second
	}

	return cfg, nil
}
