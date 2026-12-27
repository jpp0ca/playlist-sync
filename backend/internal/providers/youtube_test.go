package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playlist-sync/internal/models"
)

func TestHybridYTMusicProviderCRUDAndSidecarSearch(t *testing.T) {
	var addedVideoID, deletedItemID string

	ytServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/playlists" && r.URL.Query().Get("mine") == "true":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":             "PL_YT_1",
						"snippet":        map[string]any{"title": "Roadtrip", "channelId": "CH1"},
						"contentDetails": map[string]any{"itemCount": 2},
						"status":         map[string]any{"privacyStatus": "private"},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":      "PL_YT_1",
						"snippet": map[string]any{"title": "Roadtrip", "channelId": "CH1"},
						"status":  map[string]any{"privacyStatus": "private"},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlistItems":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id": "ITEM_1",
						"snippet": map[string]any{
							"title":                  "Track One",
							"videoOwnerChannelTitle": "Artist A - Topic",
							"resourceId":             map[string]any{"videoId": "vid1"},
						},
						"contentDetails": map[string]any{"videoId": "vid1"},
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/playlists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      "PL_NEW",
				"snippet": map[string]any{"title": "Mirror"},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/playlistItems":
			if addedVideoID == "" {
				// Simulate transient YouTube 409 ABORTED lock once to verify retry succeeds.
				addedVideoID = "retried"
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":{"code":409,"status":"ABORTED"}}`))
				return
			}
			var body struct {
				Snippet struct {
					ResourceID struct {
						VideoID string `json:"videoId"`
					} `json:"resourceId"`
				} `json:"snippet"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			addedVideoID = body.Snippet.ResourceID.VideoID
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodDelete && r.URL.Path == "/playlistItems":
			deletedItemID = r.URL.Query().Get("id")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/playlistImages":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"img1"}`))
		default:
			t.Fatalf("unexpected youtube api request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer ytServer.Close()

	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/songs" {
			t.Fatalf("unexpected sidecar request: %s", r.URL.Path)
		}
		if r.Header.Get("X-YTMusic-Auth") != "" {
			t.Fatalf("expected unauthenticated sidecar search")
		}
		if r.Header.Get("X-Internal-Key") != "sidecar-secret" {
			t.Fatalf("expected X-Internal-Key header, got %q", r.Header.Get("X-Internal-Key"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"query": r.URL.Query().Get("q"),
			"tracks": []map[string]any{
				{"id": "vid_search", "title": "Song X", "artists": []string{"Artist X"}, "duration_ms": 200000},
			},
		})
	}))
	defer sidecar.Close()

	p := NewHybridYTMusicProvider(ytServer.Client(), sidecar.URL, "CH1").WithSidecarKey("sidecar-secret")
	p.ytAPIBase = ytServer.URL
	p.ytUploadBase = ytServer.URL

	ctx := context.Background()
	lists, err := p.ListPlaylists(ctx)
	if err != nil || len(lists) != 1 || lists[0].ID != "PL_YT_1" {
		t.Fatalf("ListPlaylists unexpected: %+v err=%v", lists, err)
	}

	detail, err := p.GetPlaylist(ctx, "PL_YT_1")
	if err != nil || len(detail.Tracks) != 1 || detail.Tracks[0].Artists[0] != "Artist A" || detail.Tracks[0].SetVideoID != "ITEM_1" {
		t.Fatalf("GetPlaylist unexpected: %+v err=%v", detail, err)
	}

	created, err := p.CreatePlaylist(ctx, "Mirror", "desc", false)
	if err != nil || created.ID != "PL_NEW" {
		t.Fatalf("CreatePlaylist unexpected: %+v err=%v", created, err)
	}

	if err := p.AddTracks(ctx, "PL_NEW", []models.Track{{ID: "vid_add"}}); err != nil || addedVideoID != "vid_add" {
		t.Fatalf("AddTracks unexpected: added=%q err=%v", addedVideoID, err)
	}

	if err := p.RemoveTracks(ctx, "PL_NEW", []models.Track{{ID: "vid1", SetVideoID: "ITEM_1"}}); err != nil || deletedItemID != "ITEM_1" {
		t.Fatalf("RemoveTracks unexpected: deleted=%q err=%v", deletedItemID, err)
	}

	found, err := p.SearchTracks(ctx, "Song X", 5)
	if err != nil || len(found) != 1 || found[0].ID != "vid_search" {
		t.Fatalf("SearchTracks unexpected: %+v err=%v", found, err)
	}

	if err := p.UploadCover(ctx, "PL_NEW", []byte("fakejpeg"), "image/jpeg"); err != nil {
		t.Fatalf("UploadCover failed: %v", err)
	}
}

func TestHybridYTMusicProviderUploadCoverUpdatesExisting(t *testing.T) {
	var listedParent string
	var updated bool

	ytServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/playlistImages":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":409,"message":"Playlist image type already exists.","errors":[{"reason":"imageTypeAlreadyExists"}]}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/playlistImages":
			listedParent = r.URL.Query().Get("parent")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"id": "IMG_HERO_1", "snippet": map[string]any{"type": "hero"}},
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/playlistImages":
			if r.URL.Query().Get("part") != "" {
				t.Fatalf("playlistImages.update must not include part query param, got %q", r.URL.RawQuery)
			}
			updated = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":"IMG_HERO_1"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer ytServer.Close()

	p := NewHybridYTMusicProvider(ytServer.Client(), "", "CH1")
	p.ytAPIBase = ytServer.URL
	p.ytUploadBase = ytServer.URL

	if err := p.UploadCover(context.Background(), "PL_EXISTING", []byte("fakejpeg"), "image/jpeg"); err != nil {
		t.Fatalf("UploadCover update failed: %v", err)
	}
	if listedParent != "PL_EXISTING" || !updated {
		t.Fatalf("expected list+update flow, listedParent=%q updated=%v", listedParent, updated)
	}
}

func TestHybridYTMusicProviderQuotaTrackingAndExceededError(t *testing.T) {
	var used int
	ytServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/playlistImages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"id": "IMG_1", "snippet": map[string]any{"type": "hero"}}},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/playlistImages":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"errors":[{"reason":"quotaExceeded"}]}}`))
		default:
			t.Fatalf("unexpected request (should not POST when image exists): %s %s", r.Method, r.URL.String())
		}
	}))
	defer ytServer.Close()

	p := NewHybridYTMusicProvider(ytServer.Client(), "", "CH1").WithQuotaTracker(func(u int) { used += u })
	p.ytAPIBase = ytServer.URL
	p.ytUploadBase = ytServer.URL

	err := p.UploadCoverExisting(context.Background(), "PL_1", []byte("jpeg"), "image/jpeg")
	if err == nil || !strings.Contains(err.Error(), "midnight Pacific Time") {
		t.Fatalf("expected friendly quotaExceeded error, got: %v", err)
	}
	if used != YouTubeQuotaReadUnit+YouTubeQuotaWriteUnit {
		t.Fatalf("expected %d quota units tracked, got %d", YouTubeQuotaReadUnit+YouTubeQuotaWriteUnit, used)
	}
}
