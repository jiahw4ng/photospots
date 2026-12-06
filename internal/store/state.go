package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Checkpoints that let ingests resume, stored as key/value pairs.

// GetState returns the value stored under key, or "" when there is none.
func (s *Store) GetState(ctx context.Context, key string) (string, error) {
	var v string
	err := s.DB.QueryRow(ctx, `SELECT value FROM ingest_state WHERE key = $1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetState stores value under key, replacing any earlier value.
func (s *Store) SetState(ctx context.Context, key, value string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO ingest_state (key, value) VALUES ($1,$2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value)
	return err
}

// ClearState removes every checkpoint whose key starts with prefix.
func (s *Store) ClearState(ctx context.Context, prefix string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM ingest_state WHERE starts_with(key, $1)`, prefix)
	return err
}

// StateKeys returns every checkpoint key starting with prefix.
func (s *Store) StateKeys(ctx context.Context, prefix string) (map[string]bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT key FROM ingest_state WHERE starts_with(key, $1)`, prefix)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out, err
}
