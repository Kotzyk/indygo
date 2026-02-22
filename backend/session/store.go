package session

import (
	"context"
	"errors"
	"time"
)

var ErrSessionNotFound = errors.New("session not found")

// Data is the minimal authenticated identity attached to a browser session.
type Data struct {
	CharacterID   int64     `json:"character_id"`
	CharacterName string    `json:"character_name"`
	OwnerHash     string    `json:"owner_hash"`
	ClientID      string    `json:"client_id"`
	Scopes        []string  `json:"scopes"`
	CreatedAt     time.Time `json:"created_at"`
}

// Store persists OAuth state nonces and browser sessions.
type Store interface {
	SaveOAuthState(ctx context.Context, state string, ttl time.Duration) error
	ConsumeOAuthState(ctx context.Context, state string) (bool, error)
	SaveSession(ctx context.Context, sessionID string, data Data, ttl time.Duration) error
	GetSession(ctx context.Context, sessionID string) (Data, error)
	TouchSession(ctx context.Context, sessionID string, ttl time.Duration) error
	DeleteSession(ctx context.Context, sessionID string) error
}
