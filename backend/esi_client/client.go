package esiclient

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	goesi "github.com/fnt-eve/goesi-openapi"
	"github.com/fnt-eve/goesi-openapi/esi"
)

const defaultUserAgent = "indygo/0.1 (replace-with-contact-email)"

// Config configures the ESI/SSO client.
type Config struct {
	ClientID    string
	RedirectURI string
	Scopes      []string
	UserAgent   string
}

// OAuthIdentity is the normalized auth payload returned after code exchange.
type OAuthIdentity struct {
	CharacterID     int64
	CharacterName   string
	Scopes          []string
	OwnerHash       string
	ClientID        string
	AccessToken     string
	RefreshToken    string
	ExpiresAt       time.Time
	HasRefreshToken bool
}

// OAuthAuthenticator abstracts SSO login behavior.
type OAuthAuthenticator interface {
	AuthorizeURL(state string, scopes []string) string
	ExchangeCode(ctx context.Context, code, state, expectedState string) (OAuthIdentity, error)
}

// CharacterLookup abstracts character public profile retrieval.
type CharacterLookup interface {
	GetCharacterProfile(ctx context.Context, characterID int64) (CharacterProfile, error)
}

// Client wraps SSO + public ESI profile lookup.
type Client struct {
	oauth      OAuthAuthenticator
	characters CharacterLookup
	scopes     []string
}

// CharacterIdentity is extracted from EVE SSO JWT claims.
type CharacterIdentity struct {
	CharacterID   int64     `json:"character_id"`
	CharacterName string    `json:"character_name"`
	Scopes        []string  `json:"scopes"`
	OwnerHash     string    `json:"owner_hash"`
	ClientID      string    `json:"client_id"`
	ExpiresAt     time.Time `json:"expires_at"`
}

// CharacterProfile is the public character profile from ESI.
type CharacterProfile struct {
	CharacterID    int64     `json:"character_id"`
	Name           string    `json:"name"`
	CorporationID  int64     `json:"corporation_id"`
	AllianceID     *int64    `json:"alliance_id,omitempty"`
	Birthday       time.Time `json:"birthday"`
	SecurityStatus *float64  `json:"security_status,omitempty"`
	RaceID         int64     `json:"race_id"`
	BloodlineID    int64     `json:"bloodline_id"`
	Gender         string    `json:"gender"`
	Description    *string   `json:"description,omitempty"`
	Title          *string   `json:"title,omitempty"`
	FactionID      *int64    `json:"faction_id,omitempty"`
}

// TokenInfo includes minimal token metadata for debugging and storage decisions.
type TokenInfo struct {
	ExpiresAt       time.Time `json:"expires_at"`
	HasRefreshToken bool      `json:"has_refresh_token"`
	AccessToken     string    `json:"-"`
	RefreshToken    string    `json:"-"`
}

// LoginResult combines character identity and profile after OAuth callback handling.
type LoginResult struct {
	Character CharacterIdentity `json:"character"`
	Profile   CharacterProfile  `json:"profile"`
	Token     TokenInfo         `json:"token"`
}

// New creates a new client using goesi-openapi implementations.
func New(ctx context.Context, cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.ClientID) == "" {
		return nil, errors.New("missing EVE SSO client id")
	}
	if strings.TrimSpace(cfg.RedirectURI) == "" {
		return nil, errors.New("missing EVE SSO redirect URI")
	}

	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = defaultUserAgent
	}

	keyFunc, err := goesi.ESIDefaultKeyfunc(ctx)
	if err != nil {
		return nil, fmt.Errorf("create ESI JWT keyfunc: %w", err)
	}

	oauthConfig, err := goesi.NewConfig(strings.TrimSpace(cfg.ClientID), strings.TrimSpace(cfg.RedirectURI), &keyFunc)
	if err != nil {
		return nil, fmt.Errorf("create OAuth config: %w", err)
	}

	return NewWithDependencies(
		&goesiOAuthAuthenticator{cfg: oauthConfig},
		&goesiCharacterLookup{api: goesi.NewPublicESIClient(userAgent)},
		cfg.Scopes,
	)
}

// NewWithDependencies creates a client from injected interfaces (test-friendly).
func NewWithDependencies(oauth OAuthAuthenticator, characters CharacterLookup, scopes []string) (*Client, error) {
	if oauth == nil {
		return nil, errors.New("oauth authenticator is required")
	}
	if characters == nil {
		return nil, errors.New("character lookup is required")
	}

	cleanScopes := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if scope != "" {
			cleanScopes = append(cleanScopes, scope)
		}
	}

	return &Client{
		oauth:      oauth,
		characters: characters,
		scopes:     cleanScopes,
	}, nil
}

// AuthorizeURL returns the EVE SSO authorization URL.
func (c *Client) AuthorizeURL(state string) (string, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return "", errors.New("state is required")
	}

	return c.oauth.AuthorizeURL(state, c.scopes), nil
}

// ExchangeCode exchanges the callback code and returns character identity + public profile.
func (c *Client) ExchangeCode(ctx context.Context, code, state, expectedState string) (LoginResult, error) {
	identity, err := c.oauth.ExchangeCode(ctx, code, state, expectedState)
	if err != nil {
		return LoginResult{}, fmt.Errorf("exchange callback code: %w", err)
	}

	profile, err := c.characters.GetCharacterProfile(ctx, identity.CharacterID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("fetch character public profile: %w", err)
	}

	return LoginResult{
		Character: CharacterIdentity{
			CharacterID:   identity.CharacterID,
			CharacterName: identity.CharacterName,
			Scopes:        append([]string(nil), identity.Scopes...),
			OwnerHash:     identity.OwnerHash,
			ClientID:      identity.ClientID,
			ExpiresAt:     identity.ExpiresAt.UTC(),
		},
		Profile: profile,
		Token: TokenInfo{
			ExpiresAt:       identity.ExpiresAt.UTC(),
			HasRefreshToken: identity.HasRefreshToken,
			AccessToken:     identity.AccessToken,
			RefreshToken:    identity.RefreshToken,
		},
	}, nil
}

type goesiOAuthAuthenticator struct {
	cfg *goesi.Config
}

func (a *goesiOAuthAuthenticator) AuthorizeURL(state string, scopes []string) string {
	return a.cfg.AuthURL(state, scopes)
}

func (a *goesiOAuthAuthenticator) ExchangeCode(ctx context.Context, code, state, expectedState string) (OAuthIdentity, error) {
	token, claims, err := a.cfg.Exchange(ctx, code, state, expectedState)
	if err != nil {
		return OAuthIdentity{}, err
	}

	characterID, err := claims.CharacterID()
	if err != nil {
		return OAuthIdentity{}, err
	}

	expiresAt := token.Expiry.UTC()
	if claims.ExpiresAt != nil {
		expiresAt = claims.ExpiresAt.Time.UTC()
	}

	return OAuthIdentity{
		CharacterID:     characterID,
		CharacterName:   claims.Name,
		Scopes:          append([]string(nil), claims.Scopes...),
		OwnerHash:       claims.Owner,
		ClientID:        claims.Azp,
		AccessToken:     token.AccessToken,
		RefreshToken:    token.RefreshToken,
		ExpiresAt:       expiresAt,
		HasRefreshToken: token.RefreshToken != "",
	}, nil
}

type goesiCharacterLookup struct {
	api *esi.APIClient
}

func (c *goesiCharacterLookup) GetCharacterProfile(ctx context.Context, characterID int64) (CharacterProfile, error) {
	if characterID <= 0 {
		return CharacterProfile{}, errors.New("characterID must be > 0")
	}

	publicData, _, err := c.api.CharacterAPI.GetCharactersCharacterId(ctx, characterID).Execute()
	if err != nil {
		return CharacterProfile{}, err
	}

	return mapPublicProfile(characterID, publicData), nil
}

func mapPublicProfile(characterID int64, src *esi.CharactersDetail) CharacterProfile {
	if src == nil {
		return CharacterProfile{CharacterID: characterID}
	}

	profile := CharacterProfile{
		CharacterID:   characterID,
		Name:          src.GetName(),
		CorporationID: src.GetCorporationId(),
		Birthday:      src.GetBirthday().UTC(),
		RaceID:        src.GetRaceId(),
		BloodlineID:   src.GetBloodlineId(),
		Gender:        src.GetGender(),
	}

	if v, ok := src.GetAllianceIdOk(); ok {
		vv := *v
		profile.AllianceID = &vv
	}
	if v, ok := src.GetSecurityStatusOk(); ok {
		vv := *v
		profile.SecurityStatus = &vv
	}
	if v, ok := src.GetDescriptionOk(); ok {
		vv := *v
		profile.Description = &vv
	}
	if v, ok := src.GetTitleOk(); ok {
		vv := *v
		profile.Title = &vv
	}
	if v, ok := src.GetFactionIdOk(); ok {
		vv := *v
		profile.FactionID = &vv
	}

	return profile
}
