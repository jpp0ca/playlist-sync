# playlist-sync

Monorepo web application for synchronizing playlists between Spotify and YouTube Music (one-way, two-way, and public playlist mirroring).

## Architecture (Hybrid YouTube Music Integration)

- `backend/` - Go + Gin REST API with Swagger UI (`/swagger/index.html`), PostgreSQL (`pgx/v5`), AES-256-GCM encrypted OAuth2 tokens, snapshot-based diffing, and confidence-scored track matching.
- `ytmusic-service/` - Stateless, **unauthenticated** Python FastAPI sidecar wrapping `ytmusicapi` with Swagger UI (`/docs`). Used purely for typed YouTube Music `songs` search and reading public playlists without consuming YouTube Data API v3's 100-unit search quota (no browser cookies required).
- `frontend/` - React + Vite + TypeScript + Tailwind CSS dashboard.
- `docker-compose.yml` - Runs `postgres`, `ytmusic-service`, `backend`, and `frontend`.

Users sign in with standard OAuth2 callbacks on **both** platforms:
- **Spotify**: OAuth2 Authorization Code flow + Spotify Web API.
- **YouTube Music**: Google OAuth2 Authorization Code flow + YouTube Data API v3 for playlist reads/writes, paired with unauthenticated `ytmusic-service` for song matching.

## Current Features

- Connect/disconnect Spotify and YouTube Music (Google) via OAuth2 callbacks; tokens auto-refresh and are stored encrypted with AES-256-GCM in PostgreSQL.
- Link owned playlists (`spotify_to_ytmusic`, `ytmusic_to_spotify`, or `two_way`), optionally auto-creating the counterpart playlist.
- Snapshot-based diffing with `additive_only` default or `mirror_deletions` toggle; two-way sync flags only true conflicts for user choice.
- Mirror public playlists one-way into an owned playlist on the target platform, with a `keep_updating` toggle after the first sync (adds and removals mirror one-way when enabled; no-op when paused).
- Sync preview with confidence-scored auto-matching, cached cross-platform `track_mappings`, manual match picker for low-confidence/unmatched tracks, and sync run history.

## Quickstart (Docker Compose)

1. Copy `.env.example` to `.env` and fill in your credentials:
   ```sh
   cp .env.example .env
   openssl rand -hex 32   # paste into APP_ENCRYPTION_KEY
   ```
2. Configure OAuth2 redirect URIs:
   - **Spotify Developer Dashboard**: add `http://127.0.0.1:8080/api/auth/spotify/callback` (Spotify requires `127.0.0.1`, not `localhost`, for loopback HTTP redirect URIs).
   - **Google Cloud Console**: enable **YouTube Data API v3**, create an OAuth 2.0 Web Client, and add `http://127.0.0.1:8080/api/auth/youtube/callback` to Authorized Redirect URIs.
3. Start all four services:
   ```sh
   docker compose up --build
   ```
4. Open:
   - Frontend: http://localhost:5173
   - Go API Swagger: http://localhost:8080/swagger/index.html
   - YT Music Sidecar Swagger: http://localhost:8001/docs

## Running Tests

```sh
cd backend && go test -v ./... && go build ./cmd/api
cd frontend && npm run build
docker compose run --rm --no-deps -v "$PWD/ytmusic-service/tests:/app/tests" ytmusic-service python -m pytest -v
```

## Notes & Known Limits

- Single-user MVP today, but all domain tables carry `user_id` (seeded with default local user `00000000-0000-0000-0000-000000000001`) so multi-user accounts can be added later.
- OAuth CSRF state is stored in memory in `backend/internal/routers/routers.go` (single-instance only).
- YouTube Data API v3 defaults to 10,000 quota units/day per Google Cloud project. Song searches use unauthenticated `ytmusic-service` (0 quota units), and playlist inserts cost 50 units each.
- Scheduled background polling and rate-limit retries are planned as a follow-up phase.

See `AGENTS.md` files at the root and inside each service directory for contributor and agent conventions.
