from fastapi.testclient import TestClient

from app.main import create_app


class FakeYTMusic:
    def get_playlist(self, playlist_id, limit=None):
        return {
            "id": playlist_id,
            "title": "Public Mix",
            "description": "Shared songs",
            "privacy": "PUBLIC",
            "tracks": [
                {
                    "videoId": "vid1",
                    "title": "Track One",
                    "artists": [{"name": "Artist A"}],
                    "album": {"name": "Album A"},
                    "duration": "3:30",
                }
            ],
        }

    def search(self, query, filter="songs", limit=5):
        assert filter == "songs"
        return [
            {
                "videoId": "vid_match",
                "title": query,
                "artists": [{"name": "Artist B"}],
                "album": {"name": "Album B"},
                "duration_seconds": 215,
            }
        ]


def test_health():
    client = TestClient(create_app(FakeYTMusic))
    resp = client.get("/health")
    assert resp.status_code == 200
    assert resp.json() == {"status": "ok"}


def test_public_playlist_and_song_search():
    client = TestClient(create_app(FakeYTMusic))

    detail = client.get("/playlists/PL123")
    assert detail.status_code == 200
    assert detail.json()["name"] == "Public Mix"
    assert detail.json()["tracks"][0]["duration_ms"] == 210000

    search = client.get("/search/songs", params={"q": "Track Two", "limit": 3})
    assert search.status_code == 200
    assert search.json()["tracks"][0]["id"] == "vid_match"
    assert search.json()["tracks"][0]["duration_ms"] == 215000


def test_internal_key_optional_guard():
    open_client = TestClient(create_app(FakeYTMusic, internal_key=""))
    assert open_client.get("/playlists/PL123").status_code == 200

    locked_client = TestClient(create_app(FakeYTMusic, internal_key="secret-123"))
    assert locked_client.get("/health").status_code == 200
    assert locked_client.get("/playlists/PL123").status_code == 401
    assert locked_client.get("/search/songs", params={"q": "Test"}).status_code == 401
    assert (
        locked_client.get("/playlists/PL123", headers={"X-Internal-Key": "wrong"}).status_code == 401
    )
    assert (
        locked_client.get("/playlists/PL123", headers={"X-Internal-Key": "secret-123"}).status_code
        == 200
    )
    assert (
        locked_client.get(
            "/search/songs", params={"q": "Test"}, headers={"X-Internal-Key": "secret-123"}
        ).status_code
        == 200
    )
