package mocks

import (
	"context"

	"github.com/kotzyk/indygo/storage"
)

// TokenStore is a test double for storage.TokenStore.
type TokenStore struct {
	UpsertErr error
	GetErr    error
	Token     storage.CharacterToken
	LastToken storage.CharacterToken
}

func (s *TokenStore) UpsertCharacterToken(_ context.Context, token storage.CharacterToken) error {
	s.LastToken = token
	return s.UpsertErr
}

func (s *TokenStore) GetCharacterToken(_ context.Context, _ int64) (storage.CharacterToken, error) {
	if s.GetErr != nil {
		return storage.CharacterToken{}, s.GetErr
	}
	return s.Token, nil
}
