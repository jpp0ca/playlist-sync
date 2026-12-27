package routers

import (
	"net/http"
	"net/url"
	"time"

	"playlist-sync/internal/models"
	"playlist-sync/internal/providers"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

// GetAuthStatus godoc
// @Summary      Get platform connection statuses
// @Description  Returns connection metadata for Spotify and YouTube Music without exposing credentials
// @Tags         auth
// @Security     ApiKeyAuth
// @Produce      json
// @Success      200  {array}   models.CredentialStatus
// @Failure      401  {object}  models.ErrorResponse
// @Failure      500  {object}  models.ErrorResponse
// @Router       /api/auth/status [get]
func (s *Server) GetAuthStatus(c *gin.Context) {
	statuses, err := s.store.ListCredentialStatuses(c.Request.Context(), s.currentUserID())
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load auth status"})
		return
	}
	c.JSON(http.StatusOK, statuses)
}

// SpotifyLogin godoc
// @Summary      Start Spotify OAuth2 Authorization Code login
// @Description  Redirects the browser to Spotify authorization screen or returns auth_url when format=json
// @Tags         auth
// @Security     ApiKeyAuth
// @Produce      json
// @Param        format  query     string  false  "Set to json to return the auth URL instead of redirecting"
// @Success      200     {object}  map[string]string
// @Failure      400     {object}  models.ErrorResponse
// @Failure      401     {object}  models.ErrorResponse
// @Failure      500     {object}  models.ErrorResponse
// @Router       /api/auth/spotify/login [get]
func (s *Server) SpotifyLogin(c *gin.Context) {
	if s.cfg.SpotifyID == "" || s.cfg.SpotifySecret == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "SPOTIFY_ID and SPOTIFY_SECRET must be configured"})
		return
	}
	state, err := s.newOAuthState()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to generate oauth state"})
		return
	}
	authURL := s.spotifyOAuth.AuthURL(state)
	if c.Query("format") == "json" {
		c.JSON(http.StatusOK, gin.H{"auth_url": authURL})
		return
	}
	c.Redirect(http.StatusFound, authURL)
}

// SpotifyCallback godoc
// @Summary      Spotify OAuth2 callback
// @Description  Exchanges the authorization code for tokens, encrypts them in PostgreSQL, and redirects back to the frontend
// @Tags         auth
// @Param        code   query  string  true  "Authorization code from Spotify"
// @Param        state  query  string  true  "CSRF state token"
// @Success      302    "Redirects to frontend settings page"
// @Failure      400    {object}  models.ErrorResponse
// @Failure      502    {object}  models.ErrorResponse
// @Router       /api/auth/spotify/callback [get]
func (s *Server) SpotifyCallback(c *gin.Context) {
	state := c.Query("state")
	if !s.consumeOAuthState(state) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid or expired oauth state"})
		return
	}
	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "missing authorization code"})
		return
	}

	token, err := s.spotifyOAuth.Exchange(c.Request.Context(), code)
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: "failed to exchange spotify token"})
		return
	}

	client, httpClient, err := s.spotifyOAuth.Client(c.Request.Context(), token, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to build spotify client"})
		return
	}
	sp := providers.NewSpotifyProvider(client, httpClient, "")
	me, err := sp.CurrentUser(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: "failed to read spotify profile"})
		return
	}

	var expiresAt *time.Time
	if !token.Expiry.IsZero() {
		t := token.Expiry
		expiresAt = &t
	}
	if err := s.store.UpsertCredential(c.Request.Context(), s.currentUserID(), models.PlatformSpotify, (*oauth2.Token)(token), me.ID, me.DisplayName, expiresAt); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to save spotify credentials"})
		return
	}

	redirect := s.cfg.FrontendURL + "/settings?spotify=" + url.QueryEscape("connected")
	c.Redirect(http.StatusFound, redirect)
}

// DisconnectSpotify godoc
// @Summary      Disconnect Spotify account
// @Description  Removes stored Spotify credentials for the current user
// @Tags         auth
// @Security     ApiKeyAuth
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      401  {object}  models.ErrorResponse
// @Failure      500  {object}  models.ErrorResponse
// @Router       /api/auth/spotify [delete]
func (s *Server) DisconnectSpotify(c *gin.Context) {
	if err := s.store.DeleteCredential(c.Request.Context(), s.currentUserID(), models.PlatformSpotify); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to disconnect spotify"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "disconnected"})
}

// YouTubeLogin godoc
// @Summary      Start Google / YouTube Music OAuth2 login
// @Description  Redirects the browser to Google consent screen or returns auth_url when format=json
// @Tags         auth
// @Security     ApiKeyAuth
// @Produce      json
// @Param        format  query     string  false  "Set to json to return the auth URL instead of redirecting"
// @Success      200     {object}  map[string]string
// @Failure      400     {object}  models.ErrorResponse
// @Failure      401     {object}  models.ErrorResponse
// @Failure      500     {object}  models.ErrorResponse
// @Router       /api/auth/youtube/login [get]
func (s *Server) YouTubeLogin(c *gin.Context) {
	if s.cfg.GoogleClientID == "" || s.cfg.GoogleClientSecret == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET must be configured"})
		return
	}
	state, err := s.newOAuthState()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to generate oauth state"})
		return
	}
	authURL := s.youtubeOAuth.AuthURL(state)
	if c.Query("format") == "json" {
		c.JSON(http.StatusOK, gin.H{"auth_url": authURL})
		return
	}
	c.Redirect(http.StatusFound, authURL)
}

// YouTubeCallback godoc
// @Summary      Google / YouTube Music OAuth2 callback
// @Description  Exchanges the authorization code for Google tokens, encrypts them in PostgreSQL, and redirects back to the frontend
// @Tags         auth
// @Param        code   query  string  true  "Authorization code from Google"
// @Param        state  query  string  true  "CSRF state token"
// @Success      302    "Redirects to frontend settings page"
// @Failure      400    {object}  models.ErrorResponse
// @Failure      502    {object}  models.ErrorResponse
// @Router       /api/auth/youtube/callback [get]
func (s *Server) YouTubeCallback(c *gin.Context) {
	state := c.Query("state")
	if !s.consumeOAuthState(state) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid or expired oauth state"})
		return
	}
	code := c.Query("code")
	if code == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "missing authorization code"})
		return
	}

	token, err := s.youtubeOAuth.Exchange(c.Request.Context(), code)
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: "failed to exchange google token"})
		return
	}

	httpClient, err := s.youtubeOAuth.Client(c.Request.Context(), token, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to build youtube client"})
		return
	}
	yt := providers.NewHybridYTMusicProvider(httpClient, s.cfg.YTMusicServiceURL, "")
	channel, err := yt.CurrentChannel(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: "failed to read youtube channel profile"})
		return
	}

	var expiresAt *time.Time
	if !token.Expiry.IsZero() {
		t := token.Expiry
		expiresAt = &t
	}
	if err := s.store.UpsertCredential(c.Request.Context(), s.currentUserID(), models.PlatformYTMusic, token, channel.ID, channel.Title, expiresAt); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to save youtube credentials"})
		return
	}

	redirect := s.cfg.FrontendURL + "/settings?youtube=" + url.QueryEscape("connected")
	c.Redirect(http.StatusFound, redirect)
}

// DisconnectYTMusic godoc
// @Summary      Disconnect YouTube Music account
// @Description  Removes stored Google / YouTube Music credentials for the current user
// @Tags         auth
// @Security     ApiKeyAuth
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      401  {object}  models.ErrorResponse
// @Failure      500  {object}  models.ErrorResponse
// @Router       /api/auth/ytmusic [delete]
func (s *Server) DisconnectYTMusic(c *gin.Context) {
	if err := s.store.DeleteCredential(c.Request.Context(), s.currentUserID(), models.PlatformYTMusic); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to disconnect YT Music"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "disconnected"})
}
