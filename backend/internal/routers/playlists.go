package routers

import (
	"errors"
	"net/http"

	"playlist-sync/internal/models"
	"playlist-sync/internal/services"

	"github.com/gin-gonic/gin"
)

// ListPlaylists godoc
// @Summary      List playlists for a platform
// @Description  Lists playlists from the connected Spotify or YouTube Music account
// @Tags         playlists
// @Security     ApiKeyAuth
// @Produce      json
// @Param        platform  path      string  true  "Platform (spotify or ytmusic)"
// @Success      200       {array}   models.Playlist
// @Failure      400       {object}  models.ErrorResponse
// @Failure      401       {object}  models.ErrorResponse
// @Failure      502       {object}  models.ErrorResponse
// @Router       /api/playlists/{platform} [get]
func (s *Server) ListPlaylists(c *gin.Context) {
	platform := c.Param("platform")
	switch platform {
	case models.PlatformSpotify:
		sp, err := s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "spotify is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		playlists, err := sp.ListPlaylists(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, playlists)
	case models.PlatformYTMusic:
		yt, err := s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), true)
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "ytmusic is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		playlists, err := yt.ListPlaylists(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, playlists)
	default:
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "platform must be spotify or ytmusic"})
	}
}

// GetPlaylist godoc
// @Summary      Get playlist details and tracks
// @Description  Fetches metadata and track list for an owned or public playlist on Spotify or YouTube Music
// @Tags         playlists
// @Security     ApiKeyAuth
// @Produce      json
// @Param        platform    path      string  true  "Platform (spotify or ytmusic)"
// @Param        playlistId  path      string  true  "Playlist ID or URL"
// @Success      200         {object}  models.PlaylistDetail
// @Failure      400         {object}  models.ErrorResponse
// @Failure      401         {object}  models.ErrorResponse
// @Failure      502         {object}  models.ErrorResponse
// @Router       /api/playlists/{platform}/{playlistId} [get]
func (s *Server) GetPlaylist(c *gin.Context) {
	platform := c.Param("platform")
	playlistID := c.Param("playlistId")
	switch platform {
	case models.PlatformSpotify:
		sp, err := s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "spotify is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		detail, err := sp.GetPlaylist(c.Request.Context(), playlistID)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, detail)
	case models.PlatformYTMusic:
		yt, err := s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), false)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		detail, err := yt.GetPlaylist(c.Request.Context(), playlistID)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, detail)
	default:
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "platform must be spotify or ytmusic"})
	}
}
