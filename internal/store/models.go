package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ModelImage returns meta.profile_image_url from Open WebUI's model table, or
// "" when the model has no entry (e.g. deleted), no image, or unparseable
// meta. The value is unvalidated: a data: URL, a remote URL or a path.
func (s *Store) ModelImage(ctx context.Context, id string) (string, error) {
	// meta is JSON stored as text; parse it here so one malformed row cannot
	// fail the query.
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
