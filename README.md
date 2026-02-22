# Indygo - an EVE Online industry helper

This repository currently contains a Go backend focused on EVE SSO login and token/session management.

## Project layout

- `backend/main.go`: HTTP server bootstrap and route handlers.
- `backend/config`: environment loading and typed runtime config.
- `backend/esi_client`: EVE SSO + public ESI profile client wrapper.
- `backend/storage/postgres`: Postgres token + character skills/assets stores.
- `backend/session`: Redis-backed OAuth state + browser session store.
- `backend/docs`: implementation notes and flow documentation.

## Runtime architecture

The backend uses three core services:

- Nginx (TLS termination, reverse proxy).
- Postgres (persistent token + character data).
- Redis (short-lived OAuth state + browser sessions).

Typical production topology for this repo:

- Nginx is internet-facing.
- Go backend listens on localhost (for example `127.0.0.1:8080`).
- Postgres and Redis are localhost-only and not exposed publicly.

## Configuration

Copy `.env.example` to `.env` and fill values.

Required:

- `DATABASE_URL`
- `EVE_ESI_CLIENT_ID`
- `EVE_ESI_REDIRECT_URI`

Recommended for VPS + Nginx:

- `COOKIE_SECURE=true`
- `TRUST_PROXY_HEADERS=true`
- `REDIS_URL=redis://localhost:6379/0`
- `SESSION_TTL=168h` (7 days)

Optional:

- `EVE_ESI_USER_AGENT`
- `EVE_ESI_SCOPES`
- `PORT` (defaults to `8080`)
- `ENV_FILE` (path override for env loading)

Notes:

- Environment variables already exported in your shell take precedence over `.env`.
- `SESSION_TTL` is parsed with Go duration format (`168h`, `24h`, etc.).

## Running backend

From `backend/`:

```bash
go run .
```

## Auth/session endpoints

- `GET /healthz`: simple health check.
- `GET /auth/login`: starts EVE SSO flow.
- `GET /auth/callback`: SSO callback, persists tokens, creates session cookie.
- `GET /auth/me`: returns current authenticated session data.
- `POST /auth/logout`: deletes session in Redis and clears cookie.

## Learning docs

For the detailed step-by-step auth design and rationale, read:

- `backend/docs/auth_token_flow.md`
