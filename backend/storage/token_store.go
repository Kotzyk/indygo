package storage

import (
	"context"
	"errors"
	"time"
)

var ErrTokenNotFound = errors.New("character token not found")

// CharacterToken stores OAuth token data needed for authenticated ESI calls.
type CharacterToken struct {
	CharacterID   int64
	CharacterName string
	OwnerHash     string
	ClientID      string
	Scopes        []string
	AccessToken   string
	RefreshToken  string
	ExpiresAt     time.Time
	UpdatedAt     time.Time
}

// TokenStore persists character OAuth tokens.
type TokenStore interface {
	UpsertCharacterToken(ctx context.Context, token CharacterToken) error
	GetCharacterToken(ctx context.Context, characterID int64) (CharacterToken, error)
}
