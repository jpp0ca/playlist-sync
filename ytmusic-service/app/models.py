from typing import List

from pydantic import BaseModel, Field


class HealthResponse(BaseModel):
    status: str = "ok"


class TrackModel(BaseModel):
    id: str
    title: str
    artists: List[str] = Field(default_factory=list)
    album: str = ""
    duration_ms: int = 0
    url: str = ""


class PlaylistDetail(BaseModel):
    id: str
    name: str
    description: str = ""
    is_public: bool = True
    url: str = ""
    tracks: List[TrackModel] = Field(default_factory=list)


class SearchSongsResponse(BaseModel):
    query: str
    tracks: List[TrackModel] = Field(default_factory=list)
