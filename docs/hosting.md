# Free-Tier Hosting Guide

This guide deploys `playlist-sync` at $0/month without a credit card using:
- **PostgreSQL:** Neon
- **YT Music sidecar (`ytmusic-service`):** Koyeb
- **Go API (`backend`):** Render
- **Frontend (`frontend`):** Cloudflare Pages (`*.pages.dev`)

See [ADR 0001](./adr/0001-free-tier-hosting-and-owner-api-key.md) for the rationale and trade-offs, and [ADR 0002](./adr/0002-multi-user-authentication.md) for future multi-user auth.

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

## 2. YT Music Sidecar (Koyeb)

1. Create a free Koyeb Web Service connected to this GitHub repo.
2. Set build method to **Dockerfile**, work directory `ytmusic-service`, and Dockerfile path `ytmusic-service/Dockerfile`.
3. Add environment variable:
   - `YTMUSIC_INTERNAL_KEY`: generated value from step 0.
4. Set health check path to `/health`.
5. Deploy and note the HTTPS URL (e.g. `https://<service>.koyeb.app`).
6. Verify:
   - `curl https://<service>.koyeb.app/health` returns `{"status":"ok"}`.
   - `curl "https://<service>.koyeb.app/search/songs?q=test&limit=1"` returns `401`.
   - `curl -H "X-Internal-Key: <key>" "https://<service>.koyeb.app/search/songs?q=test&limit=1"` returns `200`.

Note: Test search early to verify YouTube Music does not rate-limit or block Koyeb's IP.

## 3. Go Backend API (Render)

1. Create a free Render Web Service (or import [render.yaml](../render.yaml) Blueprint).
2. Confirm `rootDir` is `backend`, runtime is Docker, plan is Free, and health check path is `/health`.
3. Set environment variables:
   - `PORT`: `8080`
   - `DATABASE_URL`: Neon TLS connection string
   - `APP_ENCRYPTION_KEY`: 32-byte hex key from step 0
   - `APP_API_KEY`: owner key from step 0
   - `YTMUSIC_SERVICE_URL`: `https://<service>.koyeb.app`
   - `YTMUSIC_INTERNAL_KEY`: same value set on Koyeb
   - `CORS_ORIGIN`: `https://<project>.pages.dev` (update after step 4 if needed)
   - `FRONTEND_URL`: `https://<project>.pages.dev`
   - `SPOTIFY_ID`, `SPOTIFY_SECRET`
   - `SPOTIFY_REDIRECT_URL`: `https://<backend>.onrender.com/api/auth/spotify/callback`
   - `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`
   - `GOOGLE_REDIRECT_URL`: `https://<backend>.onrender.com/api/auth/youtube/callback`
4. Deploy and check `https://<backend>.onrender.com/health` and `/swagger/index.html`.

## 4. Frontend (Cloudflare Pages)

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

- Cold starts take ~30-60s when Render (15 min idle) or Koyeb (1 hr idle) wake up.
- Render's free tier provides 750 active instance hours/month per workspace; keeping `ytmusic-service` on Koyeb avoids sharing that pool.
- Local development stays unchanged: leave `APP_API_KEY` and `YTMUSIC_INTERNAL_KEY` empty in `.env` when using `docker-compose.yml`.
