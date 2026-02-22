package esiclient_test

import (
	"context"
	"testing"
	"time"

	esiclient "github.com/kotzyk/indygo/esi_client"
	"github.com/kotzyk/indygo/mocks"
)

func TestClient_ExchangeCode_WithInterfaces(t *testing.T) {
	expiresAt := time.Date(2026, 2, 21, 20, 0, 0, 0, time.UTC)
	oauth := &mocks.OAuthAuthenticator{
		Identity: esiclient.OAuthIdentity{
			CharacterID:     90000001,
			CharacterName:   "Unit Test Pilot",
			Scopes:          []string{"esi-location.read_location.v1"},
			OwnerHash:       "owner-hash",
			ClientID:        "test-client",
			ExpiresAt:       expiresAt,
			HasRefreshToken: true,
		},
	}
	characters := &mocks.CharacterLookup{
		Profile: esiclient.CharacterProfile{
			CharacterID:   90000001,
			Name:          "Unit Test Pilot",
			CorporationID: 1000001,
			Birthday:      time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
			RaceID:        1,
			BloodlineID:   2,
			Gender:        "male",
		},
	}

	client, err := esiclient.NewWithDependencies(oauth, characters, []string{" esi-location.read_location.v1 "})
	if err != nil {
		t.Fatalf("NewWithDependencies() error = %v", err)
	}

	authURL, err := client.AuthorizeURL("state-123")
	if err != nil {
		t.Fatalf("AuthorizeURL() error = %v", err)
	}
	if authURL != "https://login.example.test/authorize?state=state-123" {
		t.Fatalf("AuthorizeURL() = %q, want mocked URL", authURL)
	}
	if len(oauth.LastScopes) != 1 || oauth.LastScopes[0] != "esi-location.read_location.v1" {
		t.Fatalf("scopes = %#v, want trimmed scope", oauth.LastScopes)
	}

	result, err := client.ExchangeCode(context.Background(), "code-abc", "state-123", "state-123")
	if err != nil {
		t.Fatalf("ExchangeCode() error = %v", err)
	}

	if characters.CalledWith != 90000001 {
		t.Fatalf("GetCharacterProfile called with %d, want 90000001", characters.CalledWith)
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
	_, err := esiclient.NewWithDependencies(nil, &mocks.CharacterLookup{}, nil)
	if err == nil {
		t.Fatal("expected error when oauth is nil")
	}

	_, err = esiclient.NewWithDependencies(&mocks.OAuthAuthenticator{}, nil, nil)
	if err == nil {
		t.Fatal("expected error when character lookup is nil")
	}
}
