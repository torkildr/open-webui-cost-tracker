package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ModelImage returns model.meta.profile_image_url unvalidated, or "" when missing.
func (s *Store) ModelImage(ctx context.Context, id string) (string, error) {
	// meta is JSON text; parsed in Go so a malformed row cannot fail the query.
	var meta *string
	err := s.pool.QueryRow(ctx, `SELECT meta::text FROM model WHERE id = $1`, id).Scan(&meta)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil || meta == nil {
		return "", err
	}
	var m struct {
		ProfileImageURL string `json:"profile_image_url"`
	}
	if json.Unmarshal([]byte(*meta), &m) != nil {
		return "", nil
	}
	return m.ProfileImageURL, nil
}
