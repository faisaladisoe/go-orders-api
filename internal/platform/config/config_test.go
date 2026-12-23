package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRequiresDatabaseURL(t *testing.T) {
	for _, value := range []string{"", "  "} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("DATABASE_URL", value)

			_, err := Load()
			if err == nil || err.Error() != "DATABASE_URL is required" {
				t.Fatalf("Load() error = %v, want DATABASE_URL is required", err)
			}
		})
	}
}

func TestLoadReadsDatabaseURL(t *testing.T) {
	const databaseURL = "postgres://user:password@localhost:5432/orders"
	t.Setenv("DATABASE_URL", databaseURL)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != databaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, databaseURL)
	}
}

func TestLoadReadsDotEnvFile(t *testing.T) {
	const databaseURL = "postgres://dotenv:dotenv@localhost:5432/orders"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("DATABASE_URL="+databaseURL+"\n"), 0600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("change to temporary directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(originalDir); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})

	originalURL, hadURL := os.LookupEnv("DATABASE_URL")
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatalf("unset DATABASE_URL: %v", err)
	}
	t.Cleanup(func() {
		var err error
		if hadURL {
			err = os.Setenv("DATABASE_URL", originalURL)
		} else {
			err = os.Unsetenv("DATABASE_URL")
		}
		if err != nil {
			t.Errorf("restore DATABASE_URL: %v", err)
		}
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.DatabaseURL != databaseURL {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, databaseURL)
	}
}
