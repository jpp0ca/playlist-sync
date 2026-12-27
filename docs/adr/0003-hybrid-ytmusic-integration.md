# 0003. Hybrid YouTube Music Integration

- **Status:** Accepted
- **Date:** 2026-12-27

## Context
YouTube Music has no official dedicated public API. There are two ways to integrate:

1. **YouTube Data API v3 (official Google OAuth2)** — safe, scoped OAuth tokens, and a familiar "Sign in with Google" flow, but subject to a default 10,000-unit/day quota (50 units per write, ~200 track writes/day; 100 units per search) and missing track metadata such as duration and album on playlist item reads.
2. **`ytmusicapi` (unofficial web client wrapper)** — avoids the 10,000-unit quota and returns richer YT Music metadata, but private account writes require pasting browser cookies/auth headers from DevTools, creating poor UX for non-technical users, elevated security risk (full Google session cookies), and fragility when cookies expire or internal endpoints change.

## Decision
Keep a **hybrid** architecture:
- Use **official Google OAuth2 + YouTube Data API v3** for user login, owned playlist reads, and all playlist writes (create, add, remove, reorder, cover upload).
- Use the **unauthenticated `ytmusic-service` sidecar (`ytmusicapi`)** for typed song search (saving 100 quota units per search) and public YouTube Music playlist reads (0 quota units).
- Optimize quota usage in the backend:
  - Cache `synced_cover_url` on `playlist_links` to avoid re-uploading unchanged covers and check `playlistImages.list` (1 unit) before choosing `POST` vs `PUT` on repair.
  - Track estimated daily YouTube Data API v3 units per Pacific Time day in PostgreSQL (`youtube_quota_usage`), expose `GET /api/quota/youtube`, warn in the UI before costly syncs/repairs, and translate `403 quotaExceeded` into a clear user message.
  - Allow repairing track order and cover independently.
  - Skip redundant YouTube reads when possible (e.g., public mirror reads via sidecar).

## Consequences
- Non-technical users sign in with standard Google OAuth and never touch DevTools or cookies.
- Normal daily syncing (5–20 tracks/day) fits comfortably inside the free 10,000-unit daily budget.
- Bulk migrations above ~200 track writes/day either span multiple days or require requesting a free quota increase in Google Cloud Console (*APIs & Services > YouTube Data API v3 > Quotas*).
- Unofficial authenticated `ytmusicapi` writes remain intentionally excluded unless added later as an opt-in local power-user mode in a new ADR.
