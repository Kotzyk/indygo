# Auth, Token, and Session Flow

This document explains **how authentication works in this backend today** and **why it is designed this way**.

It is written for engineers who are new to the codebase.

## 1) What problem this flow solves

After a user logs in with EVE SSO, the backend needs to:

- Verify the callback is legitimate (OAuth state check).
- Exchange the auth code for EVE tokens.
- Persist long-lived token data in Postgres.
- Create a browser session so future requests do not repeat OAuth.

## 2) Data stores and responsibilities

- Postgres (`character_tokens` table): persistent token + character metadata.
- Postgres (`character_skills`, `character_assets` tables): persistent snapshots of character skills and assets.
- Postgres (`character_asset_location_selections` table): per-character selected asset locations used for profitability counting.
- Redis:
  - OAuth state nonce cache (short TTL, one-time use).
  - Browser sessions (7-day TTL, refreshed on activity).

Why split this way:

- Postgres is durable system-of-record storage.
- Redis is fast and ideal for expiring/session-like data.

## 3) Endpoint flow

## `GET /auth/login`

Implemented in `backend/main.go`.

Steps:

1. Generate random OAuth state.
2. Store state in Redis with 10-minute TTL (`SaveOAuthState`).
3. Generate EVE SSO authorize URL.
4. Redirect browser to EVE login.

If Redis write fails, login flow fails early.

## `GET /auth/callback`

Steps:

1. Validate `code` and `state` query params.
2. Atomically consume state from Redis (`ConsumeOAuthState`):
   - missing/expired/already-used state => reject.
3. Exchange code with EVE SSO (`esi_client`).
4. Persist character token data in Postgres (`UpsertCharacterToken`).
5. Create random session ID.
6. Save session payload in Redis with configured TTL (`SESSION_TTL`, default `168h`).
7. Set `indygo_session` cookie and return login result.

Important behavior:

- OAuth state is one-time use because consume removes it.
- Access token is not persisted for new writes (`AccessToken: ""`), refresh token is persisted.

## `GET /auth/me`

Steps:

1. Read `indygo_session` cookie.
2. Load session payload from Redis.
3. Refresh TTL (sliding session expiration) via `TouchSession`.
4. Re-set session cookie and return session payload.

If session is missing, endpoint returns `401 not authenticated` and clears cookie.

## `POST /auth/logout`

Steps:

1. Read session cookie (if present).
2. Delete session key in Redis.
3. Clear cookie in response.
4. Return `{ "status": "ok" }`.

## 4) Session payload shape

`backend/session/store.go` defines `session.Data`:

- `character_id`
- `character_name`
- `owner_hash`
- `client_id`
- `scopes`
- `created_at`

This is intentionally minimal identity context for API auth.

## 5) Cookie behavior

Session cookie name:

- `indygo_session`

Cookie flags:

- `HttpOnly=true`
- `SameSite=Lax`
- `Secure` determined by `COOKIE_SECURE` and proxy settings.

`Secure` rules in `shouldUseSecureCookies`:

- Always secure if `COOKIE_SECURE=true`.
- Otherwise secure if direct TLS is detected.
- Otherwise secure only when `TRUST_PROXY_HEADERS=true` and `X-Forwarded-Proto=https`.

For VPS behind Nginx TLS termination, use:

- `COOKIE_SECURE=true`
- `TRUST_PROXY_HEADERS=true`

## 6) Config knobs involved

Loaded in `backend/config/config.go`.

- `DATABASE_URL`
- `REDIS_URL` (default `redis://localhost:6379/0`)
- `SESSION_TTL` (default `168h`)
- `COOKIE_SECURE` (default `true`)
- `TRUST_PROXY_HEADERS` (default `false`)
- EVE SSO vars (`EVE_ESI_*`)

## 7) Error handling policy

Auth endpoints return generic user-facing errors for internal failures.
Detailed causes are logged server-side.

All auth/session endpoints set:

- `Cache-Control: no-store`

This avoids caching auth responses in browsers/proxies.

## 8) Where to modify behavior safely

- Change session lifetime: `SESSION_TTL` env.
- Change session payload fields: `session.Data` + handlers.
- Change Redis key patterns: `backend/session/redis_store.go` constants.
- Change cookie policy: helper methods in `backend/main.go`.

## 9) Known limitations (intentional for now)

- No CSRF token for logout endpoint yet.
- No refresh-token encryption at rest (currently plaintext in Postgres).
- No Redis-backed rate limiting.

These are reasonable for current non-enterprise scope, but should be revisited if risk profile grows.
