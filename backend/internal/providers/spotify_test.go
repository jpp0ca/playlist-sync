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

func TestSpotifyProviderItemsEndpointsAnd403Message(t *testing.T) {
	var addedURI, removedURI string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/me/playlists":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"id":     "pl_owned",
						"name":   "My Mix",
						"public": false,
						"owner":  map[string]any{"id": "user1"},
						"items":  map[string]any{"total": 3},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlists/pl_owned":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "pl_owned",
				"name":   "My Mix",
				"owner":  map[string]any{"id": "user1"},
				"images": []map[string]any{{"url": "https://img.example/cover.jpg"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlists/pl_owned/items":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{
						"item": map[string]any{
							"id":          "tr1",
							"name":        "Time",
							"artists":     []map[string]any{{"name": "Pink Floyd"}},
							"duration_ms": 414000,
						},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlists/pl_other":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "pl_other",
				"name":   "Someone Else",
				"public": true,
				"owner":  map[string]any{"id": "other_user"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/playlists/pl_other/items":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"status":403,"message":"Forbidden"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/me/playlists":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "pl_new", "name": "Created"})
		case r.Method == http.MethodPost && r.URL.Path == "/playlists/pl_new/items":
			var body struct {
				URIs []string `json:"uris"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			addedURI = body.URIs[0]
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodDelete && r.URL.Path == "/playlists/pl_new/items":
			var body struct {
				Items []struct {
					URI string `json:"uri"`
				} `json:"items"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			removedURI = body.Items[0].URI
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer srv.Close()

	p := NewSpotifyProvider(nil, srv.Client(), "user1")
	p.apiBase = srv.URL

	ctx := context.Background()
	lists, err := p.ListPlaylists(ctx)
	if err != nil || len(lists) != 1 || lists[0].TrackCount != 3 {
		t.Fatalf("ListPlaylists unexpected: %+v err=%v", lists, err)
	}

	detail, err := p.GetPlaylist(ctx, "pl_owned")
	if err != nil || len(detail.Tracks) != 1 || detail.Tracks[0].ID != "tr1" || detail.CoverURL != "https://img.example/cover.jpg" {
		t.Fatalf("GetPlaylist owned unexpected: %+v err=%v", detail, err)
	}

	_, err = p.GetPlaylist(ctx, "pl_other")
	if err == nil || !strings.Contains(err.Error(), "Development Mode") {
		t.Fatalf("expected clear Development Mode error, got: %v", err)
	}

	created, err := p.CreatePlaylist(ctx, "Created", "", false)
	if err != nil || created.ID != "pl_new" {
		t.Fatalf("CreatePlaylist unexpected: %+v err=%v", created, err)
	}
	if err := p.AddTracks(ctx, "pl_new", []models.Track{{ID: "tr1"}}); err != nil || addedURI != "spotify:track:tr1" {
		t.Fatalf("AddTracks unexpected: uri=%q err=%v", addedURI, err)
	}
	if err := p.RemoveTracks(ctx, "pl_new", []models.Track{{ID: "tr1"}}); err != nil || removedURI != "spotify:track:tr1" {
		t.Fatalf("RemoveTracks unexpected: uri=%q err=%v", removedURI, err)
	}
}
