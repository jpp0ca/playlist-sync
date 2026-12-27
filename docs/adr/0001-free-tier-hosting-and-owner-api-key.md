# ADR 0001: Free-Tier Hosting Stack and Temporary Owner API Key

- **Status:** Accepted
- **Date:** 2026-12-27

## Context
`playlist-sync` consists of four services: a React/Vite SPA (`frontend`), a Go/Gin API (`backend`), a stateless Python FastAPI sidecar (`ytmusic-service`), and PostgreSQL (`postgres`). We want to host the app publicly at $0/month without requiring a credit card, while keeping an eye on future multi-user support.

Currently `backend` always operates as `models.DefaultUserID` (`00000000-0000-0000-0000-000000000001`) with no user login system, and `ytmusic-service` is unauthenticated. Exposing either service directly on public URLs without protection would allow anyone to view playlists, trigger sync jobs, disconnect linked Spotify/YouTube accounts, or abuse the sidecar.

## Decision
1. **Hosting stack (no credit card, free provider HTTPS subdomains):**
   - Frontend: **Cloudflare Pages** (`*.pages.dev`, static build with `frontend/public/_redirects` SPA fallback).
   - Database: **Neon** free tier (PostgreSQL with `sslmode=require`, auto-wake).
   - Backend API: **Render** free Docker web service (`*.onrender.com`, 512 MB RAM, sleeps after 15 min idle).
   - YT Music sidecar: **Koyeb** free Docker instance (`*.koyeb.app`, 512 MB RAM, sleeps after 1 hr idle) so it does not share Render's 750 free workspace hours/month with `backend`.
2. **Temporary owner gate on `backend` (`APP_API_KEY`):**
   - Add optional constant-time `X-API-Key` middleware to `/api/*` routes (excluding OAuth callback redirects, which are protected by CSRF `state`).
   - Disabled automatically when `APP_API_KEY` is empty so local development stays frictionless.
   - Frontend prompts for the owner key on `401` and uses `/api/auth/{spotify,youtube}/login?format=json` via `fetch` so no API key is ever placed in query strings.
3. **Optional shared secret on `ytmusic-service` (`YTMUSIC_INTERNAL_KEY`):**
   - Add optional constant-time `X-Internal-Key` check on `/playlists/{playlist_id}` and `/search/songs`; `/health` remains open for platform health checks.
   - Disabled automatically when `YTMUSIC_INTERNAL_KEY` is empty locally.

## Consequences
- Zero monthly hosting cost and no credit card required; free `*.pages.dev`, `*.onrender.com`, and `*.koyeb.app` subdomains provide HTTPS out of the box and can be replaced with a custom domain later.
- Cold starts (~30-60s) occur when Render or Koyeb wake from sleep; this is accepted for now.
- `APP_API_KEY` only protects a single owner account. It must be replaced before opening the app to multiple users (see [ADR 0002](./0002-multi-user-authentication.md)).
- Existing `user_id` columns across domain tables remain intact for seamless migration to multi-user auth later.
- External OAuth limits still apply: Spotify Development Mode requires HTTPS redirect URIs and limits access to the owner plus 5 allowlisted users; Google OAuth apps left in Testing mode expire refresh tokens after 7 days.
