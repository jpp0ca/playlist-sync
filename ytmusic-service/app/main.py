from fastapi import FastAPI, HTTPException, Query

from app.models import HealthResponse, PlaylistDetail, SearchSongsResponse
from app.service import (
    ClientFactory,
    default_client_factory,
    normalize_playlist_detail,
    normalize_track,
)


def create_app(client_factory: ClientFactory = default_client_factory) -> FastAPI:
    app = FastAPI(
        title="YT Music Search Sidecar API",
        version="2.0.0",
        description="Stateless unauthenticated FastAPI wrapper around ytmusicapi for typed YouTube Music song search and public playlist reads.",
    )

    @app.get("/health", response_model=HealthResponse, tags=["health"], summary="Health check")
    def health() -> HealthResponse:
        return HealthResponse(status="ok")

    @app.get(
        "/playlists/{playlist_id}",
        response_model=PlaylistDetail,
        tags=["playlists"],
        summary="Get a public YouTube Music playlist and its tracks",
    )
    def get_playlist(playlist_id: str) -> PlaylistDetail:
        try:
            client = client_factory()
            data = client.get_playlist(playlist_id, limit=None)
        except Exception as exc:
            raise HTTPException(status_code=502, detail=f"Failed to fetch playlist: {exc}") from exc
        if not isinstance(data, dict):
            raise HTTPException(status_code=404, detail="Playlist not found")
        return normalize_playlist_detail(data, fallback_id=playlist_id)

    @app.get(
        "/search/songs",
        response_model=SearchSongsResponse,
        tags=["search"],
        summary="Search YouTube Music songs with structured metadata (unauthenticated)",
    )
    def search_songs(
        q: str = Query(..., min_length=1),
        limit: int = Query(default=5, ge=1, le=20),
    ) -> SearchSongsResponse:
        try:
            client = client_factory()
            raw_items = client.search(q, filter="songs", limit=limit) or []
        except Exception as exc:
            raise HTTPException(status_code=502, detail=f"Failed to search songs: {exc}") from exc
        tracks = [t for t in (normalize_track(item) for item in raw_items) if t is not None][:limit]
        return SearchSongsResponse(query=q, tracks=tracks)

    return app


app = create_app()
