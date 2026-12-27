# playlist-sync AGENTS.md

## Overview
Monorepo for cross-platform playlist synchronization between Spotify and YouTube Music.

- `backend/` - Go + Gin REST API, PostgreSQL (`pgx/v5`), Swagger (`swaggo/gin-swagger`). Uses Spotify OAuth2 + Google OAuth2 (YouTube Data API v3).
- `ytmusic-service/` - Stateless, unauthenticated Python FastAPI sidecar wrapping `ytmusicapi` for typed song search and public playlist reads, Swagger at `/docs`.
- `frontend/` - React + Vite + TypeScript + Tailwind CSS dashboard.
- `docker-compose.yml` - Runs `postgres`, `ytmusic-service`, `backend`, and `frontend`.

## Global Rules
- Every API endpoint (Go and Python) must have accurate Swagger/OpenAPI documentation.
- Never log secrets, tokens, or browser auth cookies.
- Credentials stored in PostgreSQL must be encrypted with AES-256-GCM using `APP_ENCRYPTION_KEY`.
- Keep changes minimal and test non-trivial logic (crypto, diffing, matching, API handlers).
- All domain tables carry `user_id` so multi-user support can be added later (seeded with default local user `00000000-0000-0000-0000-000000000001`).
- Optional env vars `APP_API_KEY` (backend `X-API-Key` owner gate) and `YTMUSIC_INTERNAL_KEY` (sidecar `X-Internal-Key` shared secret) protect hosted deployments; when unset locally, auth gates are bypassed.

## Architecture Decision Records (ADRs)
- Record significant architectural, security, and hosting decisions in `docs/adr/` as sequential markdown files (`NNNN-short-title.md`).
- Follow the format and index rules in `docs/adr/README.md`, and keep the index table updated whenever an ADR is added or its status changes.
- Check existing ADRs before proposing changes that conflict with accepted decisions (or write a new ADR superseding the old one).

## Key Sync Semantics
- Owned links support `spotify_to_ytmusic`, `ytmusic_to_spotify`, and `two_way`.
- Owned links default to `additive_only`; `mirror_deletions` enables deletion propagation.
- Two-way sync diffs both sides against `sync_snapshots`; only true conflicts are flagged for user resolution in preview.
- Public playlist links mirror one-way into an owned target playlist. After the first sync, `keep_updating` controls whether subsequent syncs mirror adds and removals (`true`) or no-op (`false`).

## Service Guides
Read the relevant guide before editing inside a service:
- `backend/AGENTS.md`
- `ytmusic-service/AGENTS.md`
- `frontend/AGENTS.md`

## Task Workflow
Active PRD and task list live in `.gemini/tasks/playlist-sync/`.
