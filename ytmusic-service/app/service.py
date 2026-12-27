import os
from functools import lru_cache
from typing import Any, Callable, Dict, List, Optional

from ytmusicapi import YTMusic

from app.models import PlaylistDetail, TrackModel

ClientFactory = Callable[[], Any]


@lru_cache(maxsize=1)
def _cached_client(location: str) -> YTMusic:
    return YTMusic(location=location) if location else YTMusic()


def default_client_factory() -> YTMusic:
    return _cached_client(os.getenv("YTMUSIC_LOCATION", "US"))


def parse_duration_ms(item: Dict[str, Any]) -> int:
    seconds = item.get("duration_seconds")
    if isinstance(seconds, (int, float)) and seconds > 0:
        return int(seconds * 1000)

    duration_str = item.get("duration")
    if not isinstance(duration_str, str) or ":" not in duration_str:
        return 0

    parts = duration_str.split(":")
    try:
        total_seconds = 0
        for part in parts:
            total_seconds = total_seconds * 60 + int(part)
        return total_seconds * 1000
    except ValueError:
        return 0


def normalize_track(item: Dict[str, Any]) -> Optional[TrackModel]:
    video_id = item.get("videoId")
    if not video_id:
        return None

    artists_raw = item.get("artists") or []
    artists = [a.get("name", "") for a in artists_raw if isinstance(a, dict) and a.get("name")]

    album_raw = item.get("album")
    album = album_raw.get("name", "") if isinstance(album_raw, dict) else ""

    return TrackModel(
        id=video_id,
        title=item.get("title") or "",
        artists=artists,
        album=album,
        duration_ms=parse_duration_ms(item),
        url=f"https://music.youtube.com/watch?v={video_id}",
    )


def normalize_playlist_detail(data: Dict[str, Any], fallback_id: str) -> PlaylistDetail:
    playlist_id = data.get("id") or fallback_id
    tracks: List[TrackModel] = []
    for raw in data.get("tracks") or []:
        track = normalize_track(raw)
        if track:
            tracks.append(track)

    return PlaylistDetail(
        id=playlist_id,
        name=data.get("title") or "",
        description=data.get("description") or "",
        is_public=str(data.get("privacy") or "PUBLIC").upper() == "PUBLIC",
        url=f"https://music.youtube.com/playlist?list={playlist_id}" if playlist_id else "",
        tracks=tracks,
    )
