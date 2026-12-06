// Package store is the PostGIS-backed persistence layer.
package store

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

// Store wraps the database connection pool. Callers use DB directly for
// queries specific to them.
type Store struct{ DB *pgxpool.Pool }

// Open connects to the database at dsn and checks the connection works.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &Store{DB: pool}, nil
}

// Close closes every connection in the pool.
func (s *Store) Close() { s.DB.Close() }

// Migrate applies schema.sql. It is safe to run repeatedly, since every
// statement is IF NOT EXISTS or ON CONFLICT DO NOTHING; that also means it
// never changes a table or genre that already exists.
func (s *Store) Migrate(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, schema)
	return err
}
