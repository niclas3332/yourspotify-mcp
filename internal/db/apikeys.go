package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// APIKey is an API key of a user as shown in the settings (never the key itself).
type APIKey struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// InsertAPIKey stores a new key (tokenHash = keyed hash of the key).
func InsertAPIKey(ctx context.Context, q Querier, userID, name, prefix, tokenHash string) (*APIKey, error) {
	k := &APIKey{Name: name, Prefix: prefix}
	err := q.QueryRow(ctx, `INSERT INTO api_keys (user_id, name, prefix, token_hash) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, userID, name, prefix, tokenHash).Scan(&k.ID, &k.CreatedAt)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// ListAPIKeys returns the active keys of the user, newest first.
func ListAPIKeys(ctx context.Context, q Querier, userID string) ([]APIKey, error) {
	rows, err := q.Query(ctx, `SELECT id, name, prefix, created_at, last_used_at FROM api_keys
		WHERE user_id = $1 AND revoked_at IS NULL ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (APIKey, error) {
		var k APIKey
		err := r.Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &k.LastUsedAt)
		return k, err
	})
	if out == nil {
		out = []APIKey{}
	}
	return out, err
}

// RevokeAPIKey revokes an active key of the user. Returns false when there is none.
func RevokeAPIKey(ctx context.Context, q Querier, userID string, id int64) (bool, error) {
	tag, err := q.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		id, userID)
	return tag.RowsAffected() > 0, err
}

// APIKeyOwner returns the user id of an active key and marks the key as used
// (at most once per minute). ErrNotFound for unknown or revoked keys.
func APIKeyOwner(ctx context.Context, q Querier, tokenHash string) (string, error) {
	var userID string
	var id int64
	var lastUsed *time.Time
	err := q.QueryRow(ctx, `SELECT id, user_id, last_used_at FROM api_keys WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash).Scan(&id, &userID, &lastUsed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if lastUsed == nil || time.Since(*lastUsed) > time.Minute {
		_, _ = q.Exec(ctx, `UPDATE api_keys SET last_used_at = now() WHERE id = $1`, id)
	}
	return userID, nil
}
