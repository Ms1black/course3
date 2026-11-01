// Package postgres contains PostgreSQL infrastructure, not application rules.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates a lazy pool. Readiness checks database availability separately,
// so liveness stays available during database outages.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		// Driver errors can contain connection strings and credentials.
		return nil, errors.New("invalid database configuration")
	}
	return pool, nil
}
