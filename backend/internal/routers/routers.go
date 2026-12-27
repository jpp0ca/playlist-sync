package routers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"playlist-sync/internal/config"
	"playlist-sync/internal/db"
	"playlist-sync/internal/models"
	"playlist-sync/internal/providers"
	"playlist-sync/internal/services"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type Server struct {
	cfg          config.Config
	store        *db.Store
	spotifyOAuth *providers.SpotifyOAuth
	youtubeOAuth *providers.YouTubeOAuth
	syncService  *services.SyncService

	stateMu sync.Mutex
	states  map[string]time.Time // shortcut: in-memory OAuth state map; move to DB/Redis for multi-instance deployment.
}

func NewServer(
	cfg config.Config,
	store *db.Store,
	spotifyOAuth *providers.SpotifyOAuth,
	youtubeOAuth *providers.YouTubeOAuth,
	syncService *services.SyncService,
) *Server {
	return &Server{
		cfg:          cfg,
		store:        store,
		spotifyOAuth: spotifyOAuth,
		youtubeOAuth: youtubeOAuth,
		syncService:  syncService,
		states:       make(map[string]time.Time),
	}
}

func (s *Server) newOAuthState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	state := hex.EncodeToString(b)
	s.stateMu.Lock()
	s.states[state] = time.Now().Add(10 * time.Minute)
	s.stateMu.Unlock()
	return state, nil
}

func (s *Server) consumeOAuthState(state string) bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	exp, ok := s.states[state]
	if !ok {
		return false
	}
	delete(s.states, state)
	return time.Now().Before(exp)
}

func (s *Server) currentUserID() string {
	return models.DefaultUserID
}

// @title                        Playlist Sync API
// @version                      1.0
// @description                  REST API for synchronizing playlists between Spotify and YouTube Music (Google OAuth2 + YouTube Data API v3 + unauthenticated ytmusicapi song search).
// @BasePath                     /
// @securityDefinitions.apikey   ApiKeyAuth
// @in                           header
// @name                         X-API-Key
// @description                  Optional owner API key required on /api/* endpoints (except OAuth callbacks) when APP_API_KEY is configured.
func (s *Server) SetupRouter() *gin.Engine {
	r := gin.Default()
	r.Use(s.corsMiddleware())

	r.GET("/health", s.Health)

	api := r.Group("/api")
	api.Use(s.ownerAuthMiddleware())
	{
		auth := api.Group("/auth")
		{
			auth.GET("/status", s.GetAuthStatus)
			auth.GET("/spotify/login", s.SpotifyLogin)
			auth.GET("/spotify/callback", s.SpotifyCallback)
			auth.DELETE("/spotify", s.DisconnectSpotify)
			auth.GET("/youtube/login", s.YouTubeLogin)
			auth.GET("/youtube/callback", s.YouTubeCallback)
			auth.DELETE("/ytmusic", s.DisconnectYTMusic)
		}

		api.GET("/playlists/:platform", s.ListPlaylists)
		api.GET("/playlists/:platform/:playlistId", s.GetPlaylist)

		links := api.Group("/links")
		{
			links.GET("", s.ListLinks)
			links.POST("", s.CreateLink)
			links.POST("/mirror", s.MirrorPublicPlaylist)
			links.GET("/:id", s.GetLink)
			links.PATCH("/:id", s.UpdateLink)
			links.DELETE("/:id", s.DeleteLink)
			links.POST("/:id/sync/preview", s.PreviewSync)
			links.POST("/:id/repair", s.StartRepair)
			links.GET("/:id/repair", s.GetRepair)
		}

		api.GET("/sync-runs", s.ListSyncRuns)
		api.GET("/sync-runs/:runId", s.GetSyncRun)
		api.POST("/sync-runs/:runId/apply", s.ApplySync)
		api.GET("/quota/youtube", s.GetYouTubeQuota)
	}

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	return r
}

func (s *Server) ownerAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s.cfg.AppAPIKey == "" {
			c.Next()
			return
		}
		switch c.FullPath() {
		case "/api/auth/spotify/callback", "/api/auth/youtube/callback":
			c.Next()
			return
		}
		provided := c.GetHeader("X-API-Key")
		if len(provided) != len(s.cfg.AppAPIKey) ||
			subtle.ConstantTimeCompare([]byte(provided), []byte(s.cfg.AppAPIKey)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.ErrorResponse{Error: "unauthorized"})
			return
		}
		c.Next()
	}
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := s.cfg.CORSOrigin
		if origin == "" {
			origin = "*"
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-API-Key")
		c.Header("Access-Control-Allow-Credentials", "true")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
