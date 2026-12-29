# Free-Tier Hosting Guide

This guide deploys `playlist-sync` at $0/month without a credit card using:
- **PostgreSQL:** Neon
- **YT Music sidecar (`ytmusic-service`):** Render (free Docker web service)
- **Go API (`backend`):** Render (free Docker web service)
- **Frontend (`frontend`):** Cloudflare Pages (`*.pages.dev`)

See [ADR 0001](./adr/0001-free-tier-hosting-and-owner-api-key.md) and [ADR 0003](./adr/0003-ytmusic-service-on-render.md) for the rationale and trade-offs, and [ADR 0002](./adr/0002-multi-user-authentication.md) for future multi-user auth.

## 0. Generate Secrets

Run locally (never commit these values):

```sh
openssl rand -hex 32   # APP_ENCRYPTION_KEY
openssl rand -hex 24   # APP_API_KEY (owner gate for backend)
openssl rand -hex 24   # YTMUSIC_INTERNAL_KEY (shared secret with ytmusic-service)
```

## 1. Database (Neon)

1. Create a free account and project on Neon (PostgreSQL 16).
2. Copy the connection string and ensure it ends with `?sslmode=require` (or `&sslmode=require` if query params exist).
3. Schema migrations run automatically when `backend` boots.

## 2. Backend & YT Music Sidecar (Render Blueprint)

Koyeb halted new dashboard deployments during its Mistral transition, so both services run on Render via [render.yaml](../render.yaml). Both spin down after 15 min idle, and sleeping services do not burn Render's 750 active instance hours/month pool.

1. Push the latest `render.yaml` to GitHub.
2. Open https://dashboard.render.com -> New -> **Blueprint** -> select this repo.
3. For `playlist-sync-ytmusic-service`, set:
   - `YTMUSIC_INTERNAL_KEY`: generated value from step 0.
4. For `playlist-sync-backend`, set:
   - `PORT`: `8080`
   - `DATABASE_URL`: `DATABASE_URL_UNPOOLED` from your local `.env` (Neon TLS connection string)
   - `APP_ENCRYPTION_KEY`: 32-byte hex key from step 0
   - `APP_API_KEY`: owner key from step 0
   - `YTMUSIC_SERVICE_URL`: `https://<ytmusic-service>.onrender.com` (copy from the sidecar service URL after Blueprint creation)
   - `YTMUSIC_INTERNAL_KEY`: same value set on `playlist-sync-ytmusic-service`
   - `CORS_ORIGIN`: `https://<project>.pages.dev` (update after step 3)
   - `FRONTEND_URL`: `https://<project>.pages.dev`
   - `SPOTIFY_ID`, `SPOTIFY_SECRET`
   - `SPOTIFY_REDIRECT_URL`: `https://<backend>.onrender.com/api/auth/spotify/callback`
   - `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`
   - `GOOGLE_REDIRECT_URL`: `https://<backend>.onrender.com/api/auth/youtube/callback`
5. Verify both services:
   - `curl https://<ytmusic-service>.onrender.com/health` returns `{"status":"ok"}`.
   - `curl -H "X-Internal-Key: <key>" "https://<ytmusic-service>.onrender.com/search/songs?q=test&limit=1"` returns `200`.
   - `curl https://<backend>.onrender.com/health` returns `{"status":"ok"}`.

## 3. Frontend (Cloudflare Pages)

1. Create a Cloudflare Pages project connected to this GitHub repo.
2. Configure build settings:
   - Root directory: `frontend`
   - Build command: `npm run build`
   - Build output directory: `dist`
3. Add environment variable:
   - `VITE_API_URL`: `https://<backend>.onrender.com`
4. SPA fallback routing is handled automatically by `frontend/public/_redirects`.
5. Deploy and copy your `https://<project>.pages.dev` URL.
6. Ensure `CORS_ORIGIN` and `FRONTEND_URL` on Render match that exact origin (no trailing slash).

## 5. Update OAuth Provider Settings

- **Spotify Developer Dashboard:** Add `https://<backend>.onrender.com/api/auth/spotify/callback` verbatim. In Development Mode, add any tester emails (up to 5 additional users) under User Management.
- **Google Cloud Console:** Add `https://<backend>.onrender.com/api/auth/youtube/callback` to Authorized Redirect URIs. Note that apps left in Testing mode expire refresh tokens after 7 days.

## 6. First Login & Smoke Test

1. Open `https://<project>.pages.dev`.
2. Enter your `APP_API_KEY` when prompted.
3. Open **Settings**, connect Spotify and Google, and verify both show connected.
4. Run a preview sync on a small playlist to confirm end-to-end communication across all four services.

## Operational Notes

- Cold starts take ~30-60s when Render wakes either service from its 15 min idle sleep.
- Render's free tier provides 750 active instance hours/month shared across both services; sleeping services do not consume hours.
- Local development stays unchanged: leave `APP_API_KEY` and `YTMUSIC_INTERNAL_KEY` empty in `.env` when using `docker-compose.yml`.
