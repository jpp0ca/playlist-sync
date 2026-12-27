package routers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"playlist-sync/internal/config"

	"github.com/gin-gonic/gin"
)

func TestOwnerAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("disabled when APP_API_KEY is empty", func(t *testing.T) {
		srv := NewServer(config.Config{CORSOrigin: "https://app.pages.dev"}, nil, nil, nil, nil)
		r := srv.SetupRouter()

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login", nil)
		r.ServeHTTP(rec, req)
		// Reaches handler validation (400 missing SPOTIFY_ID) rather than 401.
		if rec.Code == http.StatusUnauthorized {
			t.Fatalf("expected request to bypass auth when APP_API_KEY is empty, got 401")
		}
	})

	t.Run("enforces X-API-Key on protected routes and allows callbacks/health/CORS", func(t *testing.T) {
		srv := NewServer(config.Config{
			AppAPIKey:  "owner-secret",
			CORSOrigin: "https://app.pages.dev",
		}, nil, nil, nil, nil)
		r := srv.SetupRouter()

		// /health is always open.
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected /health 200, got %d", rec.Code)
		}

		// CORS preflight permits X-API-Key.
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodOptions, "/api/auth/status", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected OPTIONS 204, got %d", rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-API-Key") {
			t.Fatalf("expected X-API-Key in Access-Control-Allow-Headers, got %q", rec.Header().Get("Access-Control-Allow-Headers"))
		}

		// Missing key returns 401.
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 without key, got %d", rec.Code)
		}

		// Wrong key returns 401.
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login", nil)
		req.Header.Set("X-API-Key", "wrong-key")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 with wrong key, got %d", rec.Code)
		}

		// Valid key passes middleware (reaches handler -> 400 missing SPOTIFY_ID).
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/auth/spotify/login", nil)
		req.Header.Set("X-API-Key", "owner-secret")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 from handler with valid key, got %d", rec.Code)
		}

		// OAuth callbacks bypass X-API-Key (protected by CSRF state -> 400 invalid state).
		for _, path := range []string{"/api/auth/spotify/callback?state=bad", "/api/auth/youtube/callback?state=bad"} {
			rec = httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 from callback %s, got %d", path, rec.Code)
			}
		}
	})
}
