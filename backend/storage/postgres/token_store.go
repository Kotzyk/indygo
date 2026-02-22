package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kotzyk/indygo/storage"
)

// TokenStore stores character OAuth tokens in Postgres.
type TokenStore struct {
	pool *pgxpool.Pool
}

func NewTokenStore(pool *pgxpool.Pool) (*TokenStore, error) {
	if pool == nil {
		return nil, errors.New("postgres pool is required")
	}
	return &TokenStore{pool: pool}, nil
}

func (s *TokenStore) EnsureSchema(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS character_tokens (
	character_id BIGINT PRIMARY KEY,
	character_name TEXT NOT NULL,
	owner_hash TEXT NOT NULL,
	client_id TEXT NOT NULL,
	scopes TEXT[] NOT NULL DEFAULT '{}',
	access_token TEXT NOT NULL DEFAULT '',
	refresh_token TEXT NOT NULL,
	expires_at TIMESTAMPTZ NOT NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);`

	_, err := s.pool.Exec(ctx, schema)
	if err != nil {
		return fmt.Errorf("ensure token schema: %w", err)
	}
	return nil
}

func (s *TokenStore) UpsertCharacterToken(ctx context.Context, token storage.CharacterToken) error {
	if token.CharacterID <= 0 {
		return errors.New("character id must be > 0")
	}
	if strings.TrimSpace(token.RefreshToken) == "" {
		return errors.New("refresh token is required")
	}

	const q = `
INSERT INTO character_tokens (
	character_id,
	character_name,
	owner_hash,
	client_id,
	scopes,
	access_token,
	refresh_token,
	expires_at,
	updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
ON CONFLICT (character_id)
DO UPDATE SET
	character_name = EXCLUDED.character_name,
	owner_hash = EXCLUDED.owner_hash,
	client_id = EXCLUDED.client_id,
	scopes = EXCLUDED.scopes,
	access_token = EXCLUDED.access_token,
	refresh_token = EXCLUDED.refresh_token,
	expires_at = EXCLUDED.expires_at,
	updated_at = NOW();`

	_, err := s.pool.Exec(
		ctx,
		q,
		token.CharacterID,
		token.CharacterName,
		token.OwnerHash,
		token.ClientID,
		token.Scopes,
		token.AccessToken,
		token.RefreshToken,
		token.ExpiresAt.UTC(),
	)
	if err != nil {
		return fmt.Errorf("upsert character token: %w", err)
	}
	return nil
}

func (s *TokenStore) GetCharacterToken(ctx context.Context, characterID int64) (storage.CharacterToken, error) {
	if characterID <= 0 {
		return storage.CharacterToken{}, errors.New("character id must be > 0")
	}

	const q = `
SELECT
	character_id,
	character_name,
	owner_hash,
	client_id,
	scopes,
	access_token,
	refresh_token,
	expires_at,
	updated_at
FROM character_tokens
WHERE character_id = $1;`

	var token storage.CharacterToken
	err := s.pool.QueryRow(ctx, q, characterID).Scan(
		&token.CharacterID,
		&token.CharacterName,
		&token.OwnerHash,
		&token.ClientID,
		&token.Scopes,
		&token.AccessToken,
		&token.RefreshToken,
		&token.ExpiresAt,
		&token.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.CharacterToken{}, storage.ErrTokenNotFound
		}
		return storage.CharacterToken{}, fmt.Errorf("get character token: %w", err)
	}

	return token, nil
}
