package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	oauthStatePrefix = "indygo:oauth_state:"
	sessionPrefix    = "indygo:session:"
)

// RedisStore persists OAuth state and session data in Redis.
type RedisStore struct {
	client *redis.Client
}

func NewRedisStore(client *redis.Client) (*RedisStore, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	return &RedisStore{client: client}, nil
}

func (s *RedisStore) SaveOAuthState(ctx context.Context, state string, ttl time.Duration) error {
	state = strings.TrimSpace(state)
	if state == "" {
		return errors.New("state is required")
	}
	if ttl <= 0 {
		return errors.New("state ttl must be > 0")
	}
	ok, err := s.client.SetNX(ctx, oauthStatePrefix+state, "1", ttl).Result()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("state already exists")
	}
	return nil
}

func (s *RedisStore) ConsumeOAuthState(ctx context.Context, state string) (bool, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return false, errors.New("state is required")
	}
	_, err := s.client.GetDel(ctx, oauthStatePrefix+state).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *RedisStore) SaveSession(ctx context.Context, sessionID string, data Data, ttl time.Duration) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return errors.New("session id is required")
	}
	if ttl <= 0 {
		return errors.New("session ttl must be > 0")
	}
	if data.CharacterID <= 0 {
		return errors.New("session character id must be > 0")
	}

	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	return s.client.Set(ctx, sessionPrefix+sessionID, payload, ttl).Err()
}

func (s *RedisStore) GetSession(ctx context.Context, sessionID string) (Data, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return Data{}, errors.New("session id is required")
	}

	payload, err := s.client.Get(ctx, sessionPrefix+sessionID).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return Data{}, ErrSessionNotFound
		}
		return Data{}, err
	}

	var data Data
	if err := json.Unmarshal(payload, &data); err != nil {
		return Data{}, fmt.Errorf("unmarshal session: %w", err)
	}
	return data, nil
}

func (s *RedisStore) TouchSession(ctx context.Context, sessionID string, ttl time.Duration) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return errors.New("session id is required")
	}
	if ttl <= 0 {
		return errors.New("session ttl must be > 0")
	}

	ok, err := s.client.Expire(ctx, sessionPrefix+sessionID, ttl).Result()
	if err != nil {
		return err
	}
	if !ok {
		return ErrSessionNotFound
	}
	return nil
}

func (s *RedisStore) DeleteSession(ctx context.Context, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}
	return s.client.Del(ctx, sessionPrefix+sessionID).Err()
}
