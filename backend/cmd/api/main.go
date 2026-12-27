package main

import (
	"context"
	"log"
	"time"

	_ "playlist-sync/docs"
	"playlist-sync/internal/config"
	"playlist-sync/internal/crypto"
	"playlist-sync/internal/db"
	"playlist-sync/internal/providers"
	"playlist-sync/internal/routers"
	"playlist-sync/internal/services"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	cipher, err := crypto.NewCipher(cfg.AppEncryptionKey)
	if err != nil {
		log.Fatalf("crypto error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connect error: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migrate error: %v", err)
	}

	store := db.NewStore(pool, cipher)
	if err := store.FailStuckSyncRuns(ctx); err != nil {
		log.Printf("warning: failed to clear stuck sync runs: %v", err)
	}
	spotifyOAuth := providers.NewSpotifyOAuth(cfg.SpotifyID, cfg.SpotifySecret, cfg.SpotifyRedirectURL)
	youtubeOAuth := providers.NewYouTubeOAuth(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL)
	syncService := services.NewSyncService(store, spotifyOAuth, youtubeOAuth, cfg.YTMusicServiceURL)
	syncService.SetYTMusicInternalKey(cfg.YTMusicInternalKey)
	server := routers.NewServer(cfg, store, spotifyOAuth, youtubeOAuth, syncService)

	log.Printf("starting playlist-sync API on :%s", cfg.Port)
	if err := server.SetupRouter().Run(":" + cfg.Port); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
