package testutil

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// GetTestPool returns a connection pool to the test database.
// It uses the TEST_DATABASE_URL env var, falling back to the local Docker
// Postgres. Tests that use this are integration tests — they need a real DB.
func GetTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://fintech:fintech_dev@localhost:5432/bnpl?sslmode=disable"
	}

	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Skipf("Skipping integration test: cannot connect to database: %v", err)
	}

	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("Skipping integration test: cannot ping database: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
	})

	return pool
}

// CleanDB truncates all tables between tests for isolation.
func CleanDB(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	// Order matters — FK constraints.
	_, err := pool.Exec(ctx, "TRUNCATE installments, orders, customers, merchants CASCADE")
	if err != nil {
		t.Fatalf("Failed to clean database: %v", err)
	}
}
