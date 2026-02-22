package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	esiclient "github.com/kotzyk/indygo/esi_client"
	"github.com/kotzyk/indygo/session"
	"github.com/kotzyk/indygo/storage"
)

type oauthStub struct {
	exchangeErr          error
	identity             esiclient.OAuthIdentity
	lastExchangeCode     string
	lastExchangeState    string
	lastExchangeExpected string
}

func (o *oauthStub) AuthorizeURL(state string, _ []string) string {
	return "https://login.example.test/authorize?state=" + state
}

func (o *oauthStub) ExchangeCode(_ context.Context, code, state, expectedState string) (esiclient.OAuthIdentity, error) {
	o.lastExchangeCode = code
	o.lastExchangeState = state
	o.lastExchangeExpected = expectedState
	if o.exchangeErr != nil {
		return esiclient.OAuthIdentity{}, o.exchangeErr
	}
	if state != expectedState {
		return esiclient.OAuthIdentity{}, errors.New("invalid state")
	}
	return o.identity, nil
}

type charactersStub struct {
	profile esiclient.CharacterProfile
}

func (c *charactersStub) GetCharacterProfile(_ context.Context, _ int64) (esiclient.CharacterProfile, error) {
	return c.profile, nil
}

type tokenStoreStub struct {
	lastToken storage.CharacterToken
	err       error
}

func (s *tokenStoreStub) UpsertCharacterToken(_ context.Context, token storage.CharacterToken) error {
	s.lastToken = token
	return s.err
}

func (s *tokenStoreStub) GetCharacterToken(_ context.Context, _ int64) (storage.CharacterToken, error) {
	return storage.CharacterToken{}, storage.ErrTokenNotFound
}

type sessionStoreStub struct {
	saveOAuthStateErr    error
	consumeOAuthStateErr error
	saveSessionErr       error
	getSessionErr        error
	touchSessionErr      error
	deleteSessionErr     error

	savedOAuthState    string
	savedOAuthStateTTL time.Duration
	consumedOAuthState string

	validStates map[string]bool
	sessions    map[string]session.Data

	savedSessionID   string
	savedSessionData session.Data
	savedSessionTTL  time.Duration
	touchedSessionID string
	touchedTTL       time.Duration
	deletedSessionID string
}

func newSessionStoreStub() *sessionStoreStub {
	return &sessionStoreStub{
		validStates: make(map[string]bool),
		sessions:    make(map[string]session.Data),
	}
}

func (s *sessionStoreStub) SaveOAuthState(_ context.Context, state string, ttl time.Duration) error {
	if s.saveOAuthStateErr != nil {
		return s.saveOAuthStateErr
	}
	s.savedOAuthState = state
	s.savedOAuthStateTTL = ttl
	s.validStates[state] = true
	return nil
}

func (s *sessionStoreStub) ConsumeOAuthState(_ context.Context, state string) (bool, error) {
	if s.consumeOAuthStateErr != nil {
		return false, s.consumeOAuthStateErr
	}
	s.consumedOAuthState = state
	if !s.validStates[state] {
		return false, nil
	}
	delete(s.validStates, state)
	return true, nil
}

func (s *sessionStoreStub) SaveSession(_ context.Context, sessionID string, data session.Data, ttl time.Duration) error {
	if s.saveSessionErr != nil {
		return s.saveSessionErr
	}
	s.savedSessionID = sessionID
	s.savedSessionData = data
	s.savedSessionTTL = ttl
	s.sessions[sessionID] = data
	return nil
}

func (s *sessionStoreStub) GetSession(_ context.Context, sessionID string) (session.Data, error) {
	if s.getSessionErr != nil {
		return session.Data{}, s.getSessionErr
	}
	data, ok := s.sessions[sessionID]
	if !ok {
		return session.Data{}, session.ErrSessionNotFound
	}
	return data, nil
}

func (s *sessionStoreStub) TouchSession(_ context.Context, sessionID string, ttl time.Duration) error {
	if s.touchSessionErr != nil {
		return s.touchSessionErr
	}
	if _, ok := s.sessions[sessionID]; !ok {
		return session.ErrSessionNotFound
	}
	s.touchedSessionID = sessionID
	s.touchedTTL = ttl
	return nil
}

func (s *sessionStoreStub) DeleteSession(_ context.Context, sessionID string) error {
	if s.deleteSessionErr != nil {
		return s.deleteSessionErr
	}
	s.deletedSessionID = sessionID
	delete(s.sessions, sessionID)
	return nil
}

func TestHandleAuthLogin_PersistsStateAndNoStore(t *testing.T) {
	sessionStore := newSessionStoreStub()
	app := newTestApp(t, &oauthStub{}, &tokenStoreStub{}, sessionStore, true, false, 7*24*time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
	rec := httptest.NewRecorder()
	app.handleAuthLogin(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusFound)
	}
	if got := res.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect location: %v", err)
	}
	state := location.Query().Get("state")
	if state == "" {
		t.Fatal("redirect state query is empty")
	}
	if sessionStore.savedOAuthState != state {
		t.Fatalf("saved state = %q, want %q", sessionStore.savedOAuthState, state)
	}
	if sessionStore.savedOAuthStateTTL != oauthStateTTL {
		t.Fatalf("saved state ttl = %v, want %v", sessionStore.savedOAuthStateTTL, oauthStateTTL)
	}
}

func TestHandleAuthCallback_UsesRedisStateAndCreatesSessionCookie(t *testing.T) {
	oauth := &oauthStub{
		identity: esiclient.OAuthIdentity{
			CharacterID:     90000001,
			CharacterName:   "Unit Test Pilot",
			Scopes:          []string{"esi-assets.read_assets.v1"},
			OwnerHash:       "owner-hash",
			ClientID:        "test-client",
			RefreshToken:    "refresh-token",
			AccessToken:     "access-token",
			HasRefreshToken: true,
			ExpiresAt:       time.Date(2026, 2, 22, 12, 0, 0, 0, time.UTC),
		},
	}
	tokenStore := &tokenStoreStub{}
	sessionStore := newSessionStoreStub()
	app := newTestApp(t, oauth, tokenStore, sessionStore, true, false, 7*24*time.Hour)

	const state = "state123"
	sessionStore.validStates[state] = true

	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code=code-abc&state="+state, nil)
	rec := httptest.NewRecorder()
	app.handleAuthCallback(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if got := res.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if oauth.lastExchangeExpected != state {
		t.Fatalf("expectedState = %q, want %q", oauth.lastExchangeExpected, state)
	}
	if sessionStore.consumedOAuthState != state {
		t.Fatalf("consumed state = %q, want %q", sessionStore.consumedOAuthState, state)
	}
	if tokenStore.lastToken.CharacterID != 90000001 {
		t.Fatalf("stored character id = %d, want 90000001", tokenStore.lastToken.CharacterID)
	}
	if tokenStore.lastToken.AccessToken != "" {
		t.Fatalf("stored access token = %q, want empty", tokenStore.lastToken.AccessToken)
	}
	if tokenStore.lastToken.RefreshToken != "refresh-token" {
		t.Fatalf("stored refresh token = %q, want refresh-token", tokenStore.lastToken.RefreshToken)
	}
	if sessionStore.savedSessionID == "" {
		t.Fatal("saved session id is empty")
	}
	if sessionStore.savedSessionTTL != 7*24*time.Hour {
		t.Fatalf("saved session ttl = %v, want 168h", sessionStore.savedSessionTTL)
	}
	if sessionStore.savedSessionData.CharacterID != 90000001 {
		t.Fatalf("saved session character id = %d, want 90000001", sessionStore.savedSessionData.CharacterID)
	}

	cookie := findCookieByName(res.Cookies(), sessionCookieName)
	if cookie == nil {
		t.Fatalf("missing %q cookie", sessionCookieName)
	}
	if cookie.Value == "" {
		t.Fatal("session cookie value is empty")
	}
	if !cookie.Secure {
		t.Fatal("session cookie Secure = false, want true")
	}
}

func TestHandleAuthCallback_FailsWhenStateIsInvalid(t *testing.T) {
	sessionStore := newSessionStoreStub()
	app := newTestApp(t, &oauthStub{}, &tokenStoreStub{}, sessionStore, true, false, 7*24*time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code=code-abc&state=missing", nil)
	rec := httptest.NewRecorder()
	app.handleAuthCallback(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusBadRequest)
	}
	var payload errorResponse
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error != "authentication failed" {
		t.Fatalf("error message = %q, want authentication failed", payload.Error)
	}
}

func TestHandleAuthCallback_ReturnsGenericErrorOnExchangeFailure(t *testing.T) {
	oauth := &oauthStub{exchangeErr: errors.New("sso provider rejected code: low-level details")}
	sessionStore := newSessionStoreStub()
	sessionStore.validStates["state123"] = true
	app := newTestApp(t, oauth, &tokenStoreStub{}, sessionStore, true, false, 7*24*time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/auth/callback?code=code-abc&state=state123", nil)
	rec := httptest.NewRecorder()
	app.handleAuthCallback(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusBadRequest)
	}
	var payload errorResponse
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error != "authentication failed" {
		t.Fatalf("error message = %q, want generic message", payload.Error)
	}
	if strings.Contains(payload.Error, "low-level details") {
		t.Fatalf("error message leaked internals: %q", payload.Error)
	}
}

func TestHandleAuthMe_ReturnsSessionAndTouchesTTL(t *testing.T) {
	sessionStore := newSessionStoreStub()
	sessionStore.sessions["sess123"] = session.Data{
		CharacterID:   90000001,
		CharacterName: "Unit Test Pilot",
	}
	app := newTestApp(t, &oauthStub{}, &tokenStoreStub{}, sessionStore, true, false, 7*24*time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "sess123"})
	rec := httptest.NewRecorder()
	app.handleAuthMe(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if sessionStore.touchedSessionID != "sess123" {
		t.Fatalf("touched session id = %q, want sess123", sessionStore.touchedSessionID)
	}
	if sessionStore.touchedTTL != 7*24*time.Hour {
		t.Fatalf("touch ttl = %v, want 168h", sessionStore.touchedTTL)
	}
	cookie := findCookieByName(res.Cookies(), sessionCookieName)
	if cookie == nil {
		t.Fatalf("missing %q cookie", sessionCookieName)
	}
	if cookie.Value != "sess123" {
		t.Fatalf("session cookie = %q, want sess123", cookie.Value)
	}
}

func TestHandleAuthLogout_DeletesSessionAndClearsCookie(t *testing.T) {
	sessionStore := newSessionStoreStub()
	sessionStore.sessions["sess123"] = session.Data{CharacterID: 90000001}
	app := newTestApp(t, &oauthStub{}, &tokenStoreStub{}, sessionStore, true, false, 7*24*time.Hour)

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "sess123"})
	rec := httptest.NewRecorder()
	app.handleAuthLogout(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if sessionStore.deletedSessionID != "sess123" {
		t.Fatalf("deleted session id = %q, want sess123", sessionStore.deletedSessionID)
	}
	cookie := findCookieByName(res.Cookies(), sessionCookieName)
	if cookie == nil {
		t.Fatalf("missing %q cookie", sessionCookieName)
	}
	if cookie.MaxAge != -1 {
		t.Fatalf("cookie MaxAge = %d, want -1", cookie.MaxAge)
	}
}

func newTestApp(
	t *testing.T,
	oauth esiclient.OAuthAuthenticator,
	tokenStore storage.TokenStore,
	sessionStore session.Store,
	cookieSecure bool,
	trustProxyHeaders bool,
	sessionTTL time.Duration,
) *app {
	t.Helper()

	client, err := esiclient.NewWithDependencies(
		oauth,
		&charactersStub{
			profile: esiclient.CharacterProfile{
				CharacterID:   90000001,
				Name:          "Unit Test Pilot",
				CorporationID: 1000001,
				Birthday:      time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
				RaceID:        1,
				BloodlineID:   2,
				Gender:        "male",
			},
		},
		[]string{"esi-assets.read_assets.v1"},
	)
	if err != nil {
		t.Fatalf("NewWithDependencies() error = %v", err)
	}

	return &app{
		esi:               client,
		tokens:            tokenStore,
		sessions:          sessionStore,
		sessionTTL:        sessionTTL,
		cookieSecure:      cookieSecure,
		trustProxyHeaders: trustProxyHeaders,
	}
}

func findCookieByName(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}
