package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kotzyk/indygo/config"
	esiclient "github.com/kotzyk/indygo/esi_client"
	"github.com/kotzyk/indygo/session"
	"github.com/kotzyk/indygo/storage"
	storagepostgres "github.com/kotzyk/indygo/storage/postgres"
	"github.com/redis/go-redis/v9"
)

const (
	oauthStateTTL     = 10 * time.Minute
	sessionCookieName = "indygo_session"
	sessionIDBytes    = 32
)

type app struct {
	esi               *esiclient.Client
	tokens            storage.TokenStore
	characterData     storage.CharacterDataStore
	sessions          session.Store
	sessionTTL        time.Duration
	cookieSecure      bool
	trustProxyHeaders bool
}

type healthResponse struct {
	Status string `json:"status"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type sessionResponse struct {
	Session session.Data `json:"session"`
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	esiClient, err := esiclient.New(context.Background(), cfg.ESI)
	if err != nil {
		log.Fatalf("initialize ESI client: %v", err)
	}

	dbPool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer dbPool.Close()

	tokenStore, err := storagepostgres.NewTokenStore(dbPool)
	if err != nil {
		log.Fatalf("initialize token store: %v", err)
	}
	if err := tokenStore.EnsureSchema(context.Background()); err != nil {
		log.Fatalf("initialize token schema: %v", err)
	}
	characterDataStore, err := storagepostgres.NewCharacterDataStore(dbPool)
	if err != nil {
		log.Fatalf("initialize character data store: %v", err)
	}
	if err := characterDataStore.EnsureSchema(context.Background()); err != nil {
		log.Fatalf("initialize character data schema: %v", err)
	}

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("parse redis URL: %v", err)
	}
	redisClient := redis.NewClient(redisOpts)
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("close redis client: %v", err)
		}
	}()
	pingCtx, cancelPing := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelPing()
	if err := redisClient.Ping(pingCtx).Err(); err != nil {
		log.Fatalf("connect redis: %v", err)
	}

	sessionStore, err := session.NewRedisStore(redisClient)
	if err != nil {
		log.Fatalf("initialize session store: %v", err)
	}

	a := &app{
		esi:               esiClient,
		tokens:            tokenStore,
		characterData:     characterDataStore,
		sessions:          sessionStore,
		sessionTTL:        cfg.SessionTTL,
		cookieSecure:      cfg.CookieSecure,
		trustProxyHeaders: cfg.TrustProxyHeaders,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", a.handleHealth)
	mux.HandleFunc("/auth/login", a.handleAuthLogin)
	mux.HandleFunc("/auth/callback", a.handleAuthCallback)
	mux.HandleFunc("/auth/me", a.handleAuthMe)
	mux.HandleFunc("/auth/logout", a.handleAuthLogout)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("indygo backend listening on http://localhost:%s", cfg.Port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}

	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (a *app) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	setNoStore(w)

	state, err := generateOpaqueID(32)
	if err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to create login flow", "generate oauth state", err)
		return
	}
	if err := a.sessions.SaveOAuthState(r.Context(), state, oauthStateTTL); err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to create login flow", "persist oauth state", err)
		return
	}

	authURL, err := a.esi.AuthorizeURL(state)
	if err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to create login flow", "create auth URL", err)
		return
	}

	http.Redirect(w, r, authURL, http.StatusFound)
}

func (a *app) handleAuthCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	setNoStore(w)

	q := r.URL.Query()
	if authErr := strings.TrimSpace(q.Get("error")); authErr != "" {
		desc := strings.TrimSpace(q.Get("error_description"))
		if desc != "" {
			log.Printf("sso provider error: %s: %s", authErr, desc)
		} else {
			log.Printf("sso provider error: %s", authErr)
		}
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "authentication failed"})
		return
	}

	code := strings.TrimSpace(q.Get("code"))
	state := strings.TrimSpace(q.Get("state"))
	if code == "" || state == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "missing code or state query parameter"})
		return
	}

	validState, err := a.sessions.ConsumeOAuthState(r.Context(), state)
	if err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to verify login flow", "consume oauth state", err)
		return
	}
	if !validState {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "authentication failed"})
		return
	}

	result, err := a.esi.ExchangeCode(r.Context(), code, state, state)
	if err != nil {
		writeLoggedError(w, http.StatusBadRequest, "authentication failed", "exchange callback code", err)
		return
	}
	if err := a.tokens.UpsertCharacterToken(r.Context(), storage.CharacterToken{
		CharacterID:   result.Character.CharacterID,
		CharacterName: result.Character.CharacterName,
		OwnerHash:     result.Character.OwnerHash,
		ClientID:      result.Character.ClientID,
		Scopes:        append([]string(nil), result.Character.Scopes...),
		AccessToken:   "",
		RefreshToken:  result.Token.RefreshToken,
		ExpiresAt:     result.Token.ExpiresAt.UTC(),
	}); err != nil {
		writeLoggedError(
			w,
			http.StatusInternalServerError,
			"failed to persist authentication",
			fmt.Sprintf("persist oauth token for character_id=%d", result.Character.CharacterID),
			err,
		)
		return
	}

	sessionID, err := generateOpaqueID(sessionIDBytes)
	if err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to create session", "generate session id", err)
		return
	}
	sessionData := session.Data{
		CharacterID:   result.Character.CharacterID,
		CharacterName: result.Character.CharacterName,
		OwnerHash:     result.Character.OwnerHash,
		ClientID:      result.Character.ClientID,
		Scopes:        append([]string(nil), result.Character.Scopes...),
		CreatedAt:     time.Now().UTC(),
	}
	if err := a.sessions.SaveSession(r.Context(), sessionID, sessionData, a.sessionTTL); err != nil {
		writeLoggedError(w, http.StatusInternalServerError, "failed to create session", "persist browser session", err)
		return
	}
	a.setSessionCookie(w, r, sessionID)

	writeJSON(w, http.StatusOK, result)
}

func (a *app) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	setNoStore(w)

	sessionID, err := readSessionCookie(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "not authenticated"})
		return
	}
	data, err := a.sessions.GetSession(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) {
			a.clearSessionCookie(w, r)
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "not authenticated"})
			return
		}
		writeLoggedError(w, http.StatusInternalServerError, "failed to load session", "read browser session", err)
		return
	}
	if err := a.sessions.TouchSession(r.Context(), sessionID, a.sessionTTL); err != nil {
		if errors.Is(err, session.ErrSessionNotFound) {
			a.clearSessionCookie(w, r)
			writeJSON(w, http.StatusUnauthorized, errorResponse{Error: "not authenticated"})
			return
		}
		writeLoggedError(w, http.StatusInternalServerError, "failed to refresh session", "touch browser session", err)
		return
	}
	a.setSessionCookie(w, r, sessionID)

	writeJSON(w, http.StatusOK, sessionResponse{Session: data})
}

func (a *app) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	setNoStore(w)

	sessionID, err := readSessionCookie(r)
	if err == nil {
		if err := a.sessions.DeleteSession(r.Context(), sessionID); err != nil {
			writeLoggedError(w, http.StatusInternalServerError, "failed to clear session", "delete browser session", err)
			return
		}
	}
	a.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json response: %v", err)
	}
}

func writeLoggedError(w http.ResponseWriter, status int, publicMessage, logMessage string, err error) {
	log.Printf("%s: %v", logMessage, err)
	writeJSON(w, status, errorResponse{Error: publicMessage})
}

func setNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func (a *app) shouldUseSecureCookies(r *http.Request) bool {
	if a.cookieSecure {
		return true
	}
	if r.TLS != nil {
		return true
	}
	if !a.trustProxyHeaders {
		return false
	}
	for _, proto := range strings.Split(r.Header.Get("X-Forwarded-Proto"), ",") {
		if strings.EqualFold(strings.TrimSpace(proto), "https") {
			return true
		}
	}
	return false
}

func readSessionCookie(r *http.Request) (string, error) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(cookie.Value)
	if value == "" {
		return "", errors.New("empty session cookie")
	}
	return value, nil
}

func sessionCookieMaxAge(ttl time.Duration) int {
	return int(ttl / time.Second)
}

func (a *app) setSessionCookie(w http.ResponseWriter, r *http.Request, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.shouldUseSecureCookies(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   sessionCookieMaxAge(a.sessionTTL),
		Expires:  time.Now().Add(a.sessionTTL),
	})
}

func (a *app) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.shouldUseSecureCookies(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func generateOpaqueID(n int) (string, error) {
	if n <= 0 {
		return "", errors.New("id length must be > 0")
	}

	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}
