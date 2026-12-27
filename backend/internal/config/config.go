package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port               string
	DatabaseURL        string
	AppEncryptionKey   string
	SpotifyID          string
	SpotifySecret      string
	SpotifyRedirectURL string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	YTMusicServiceURL  string
	YTMusicInternalKey string
	AppAPIKey          string
	CORSOrigin         string
	FrontendURL        string
}

func Load() (Config, error) {
	// Load local .env if present; ignore missing file because Docker injects env vars.
	_ = godotenv.Load()

	cfg := Config{
		Port:               envOrDefault("PORT", "8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		AppEncryptionKey:   os.Getenv("APP_ENCRYPTION_KEY"),
		SpotifyID:          os.Getenv("SPOTIFY_ID"),
		SpotifySecret:      os.Getenv("SPOTIFY_SECRET"),
		SpotifyRedirectURL: envOrDefault("SPOTIFY_REDIRECT_URL", "http://127.0.0.1:8080/api/auth/spotify/callback"),
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:  envOrDefault("GOOGLE_REDIRECT_URL", "http://127.0.0.1:8080/api/auth/youtube/callback"),
		YTMusicServiceURL:  envOrDefault("YTMUSIC_SERVICE_URL", "http://localhost:8001"),
		YTMusicInternalKey: os.Getenv("YTMUSIC_INTERNAL_KEY"),
		AppAPIKey:          os.Getenv("APP_API_KEY"),
		CORSOrigin:         envOrDefault("CORS_ORIGIN", "http://localhost:5173"),
		FrontendURL:        envOrDefault("FRONTEND_URL", "http://localhost:5173"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.AppEncryptionKey == "" {
		return Config{}, fmt.Errorf("APP_ENCRYPTION_KEY is required (32-byte hex or base64)")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
