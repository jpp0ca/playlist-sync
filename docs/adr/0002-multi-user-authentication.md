# ADR 0002: Multi-User Authentication

- **Status:** Proposed
- **Date:** 2026-12-27

## Context
`playlist-sync` currently scopes all records to a single hardcoded user (`models.DefaultUserID`) and uses a temporary shared `APP_API_KEY` when hosted publicly (see [ADR 0001](./0001-free-tier-hosting-and-owner-api-key.md)). The project may eventually support multiple independent users connecting their own Spotify and YouTube Music accounts.

All domain tables already carry a `user_id` column, and credentials in `platform_credentials` are encrypted at rest with AES-256-GCM.

## Decision (Proposed)
When multi-user support is prioritized, implement proper per-user authentication and remove the temporary `APP_API_KEY` gate:
1. Introduce a `users` table (UUID primary key, email/provider identity, created timestamp) and keep existing data associated with the seeded default user during migration.
2. Choose an auth mechanism (e.g., OAuth/OIDC via Google/Spotify or email/password with hashed passwords and signed `HttpOnly` session cookies or short-lived JWTs + refresh rotation).
3. Replace `Server.currentUserID()` in `backend/internal/routers/routers.go` with the authenticated user ID extracted from request context middleware.
4. Move the in-memory OAuth CSRF `states` map (`routers.go`) into PostgreSQL so login flows survive restarts/cold starts and bind each state token to the initiating `user_id`.
5. Enforce tenant isolation across every API endpoint (`/api/playlists`, `/api/links`, `/api/sync-runs`, `/api/auth/*`) and add integration tests asserting cross-user access is denied.
6. Handle external OAuth quotas and onboarding (Spotify Extended Quota Mode request or explicit allowlist management; Google OAuth verification/publishing so refresh tokens do not expire after 7 days).
7. Keep `ytmusic-service` protected by `YTMUSIC_INTERNAL_KEY` since it remains an internal stateless sidecar shared across users.

## Consequences
- Enables safe public multi-user operation without sharing a single secret key.
- Eliminates cold-start OAuth state loss by persisting CSRF state in PostgreSQL.
- Adds schema migrations, auth UI (sign in / sign out), and security review surface (session expiry, CSRF, rate limiting, account deletion).
- Until accepted and implemented, [ADR 0001](./0001-free-tier-hosting-and-owner-api-key.md)'s `APP_API_KEY` remains the active protection on hosted environments.
