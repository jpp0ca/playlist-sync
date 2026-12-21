# ytmusic-service AGENTS.md

## Stack & Purpose
Stateless, **unauthenticated** Python FastAPI sidecar wrapping `ytmusicapi`. Exists so the Go backend gets typed YouTube Music `songs` search and public playlist reads without consuming YouTube Data API v3's 100-unit search quota or asking users for browser cookies.

- `app/main.py` - FastAPI app, routes, OpenAPI metadata (Swagger UI at `/docs`).
- `app/models.py` - Pydantic request/response schemas.
- `app/service.py` - `ytmusicapi` adapter, duration parsing, track normalization.
- `tests/test_api.py` - Unit tests with mocked `YTMusic` client.

## Endpoints
- `GET /health`
- `GET /playlists/{playlist_id}` - public YT Music playlist read
- `GET /search/songs?q=...&limit=5` - typed `songs` search

## Verification
```sh
python -m pytest -v
```
