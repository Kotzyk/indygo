package esiclient

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type mockOAuth struct {
	lastState  string
	lastScopes []string
	identity   OAuthIdentity
	err        error
}

func (m *mockOAuth) AuthorizeURL(state string, scopes []string) string {
	m.lastState = state
	m.lastScopes = append([]string(nil), scopes...)
	return "https://login.example.test/authorize?state=" + state
}

func (m *mockOAuth) ExchangeCode(_ context.Context, code, state, expectedState string) (OAuthIdentity, error) {
	if m.err != nil {
		return OAuthIdentity{}, m.err
	}
	if code == "" {
		return OAuthIdentity{}, errors.New("missing code")
	}
	if state != expectedState {
		return OAuthIdentity{}, errors.New("invalid state")
	}
	return m.identity, nil
}

type mockCharacters struct {
	calledWith int64
	profile    CharacterProfile
	err        error
}

func (m *mockCharacters) GetCharacterProfile(_ context.Context, characterID int64) (CharacterProfile, error) {
	m.calledWith = characterID
	if m.err != nil {
		return CharacterProfile{}, m.err
	}
	return m.profile, nil
}

func TestClient_ExchangeCode_WithInterfaces(t *testing.T) {
	expiresAt := time.Date(2026, 2, 21, 20, 0, 0, 0, time.UTC)
	oauth := &mockOAuth{
		identity: OAuthIdentity{
			CharacterID:     90000001,
			CharacterName:   "Unit Test Pilot",
			Scopes:          []string{"esi-location.read_location.v1"},
			OwnerHash:       "owner-hash",
			ClientID:        "test-client",
			ExpiresAt:       expiresAt,
			HasRefreshToken: true,
		},
	}
	characters := &mockCharacters{
		profile: CharacterProfile{
			CharacterID:   90000001,
			Name:          "Unit Test Pilot",
			CorporationID: 1000001,
			Birthday:      time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
			RaceID:        1,
			BloodlineID:   2,
			Gender:        "male",
		},
	}

	client, err := NewWithDependencies(oauth, characters, []string{" esi-location.read_location.v1 "})
	if err != nil {
		t.Fatalf("NewWithDependencies() error = %v", err)
	}

	authURL, err := client.AuthorizeURL("state-123")
	if err != nil {
		t.Fatalf("AuthorizeURL() error = %v", err)
	}
	if !strings.Contains(authURL, "state=state-123") {
		t.Fatalf("AuthorizeURL() = %q, want state query", authURL)
	}
	if len(oauth.lastScopes) != 1 || oauth.lastScopes[0] != "esi-location.read_location.v1" {
		t.Fatalf("scopes = %#v, want trimmed scope", oauth.lastScopes)
	}

	result, err := client.ExchangeCode(context.Background(), "code-abc", "state-123", "state-123")
	if err != nil {
		t.Fatalf("ExchangeCode() error = %v", err)
	}

	if characters.calledWith != 90000001 {
		t.Fatalf("GetCharacterProfile called with %d, want 90000001", characters.calledWith)
	}
	if result.Character.CharacterID != 90000001 {
		t.Fatalf("character id = %d, want 90000001", result.Character.CharacterID)
	}
	if !result.Token.HasRefreshToken {
		t.Fatalf("HasRefreshToken = false, want true")
	}
	if !result.Token.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("ExpiresAt = %v, want %v", result.Token.ExpiresAt, expiresAt)
	}
}

func TestNewWithDependencies_RequiresDependencies(t *testing.T) {
	_, err := NewWithDependencies(nil, &mockCharacters{}, nil)
	if err == nil {
		t.Fatal("expected error when oauth is nil")
	}

	_, err = NewWithDependencies(&mockOAuth{}, nil, nil)
	if err == nil {
		t.Fatal("expected error when character lookup is nil")
	}
}
