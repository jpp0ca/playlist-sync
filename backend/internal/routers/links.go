package routers

import (
	"errors"
	"net/http"

	"playlist-sync/internal/db"
	"playlist-sync/internal/models"
	"playlist-sync/internal/providers"
	"playlist-sync/internal/services"

	"github.com/gin-gonic/gin"
)

// ListLinks godoc
// @Summary      List playlist links
// @Description  Returns all linked playlist pairs and public mirrors
// @Tags         links
// @Security     ApiKeyAuth
// @Produce      json
// @Success      200  {array}   models.PlaylistLink
// @Failure      401  {object}  models.ErrorResponse
// @Failure      500  {object}  models.ErrorResponse
// @Router       /api/links [get]
func (s *Server) ListLinks(c *gin.Context) {
	links, err := s.store.ListLinks(c.Request.Context(), s.currentUserID())
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to list links"})
		return
	}
	c.JSON(http.StatusOK, links)
}

// GetLink godoc
// @Summary      Get a playlist link
// @Description  Returns a single playlist link by ID
// @Tags         links
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id   path      string  true  "Link ID"
// @Success      200  {object}  models.PlaylistLink
// @Failure      401  {object}  models.ErrorResponse
// @Failure      404  {object}  models.ErrorResponse
// @Router       /api/links/{id} [get]
func (s *Server) GetLink(c *gin.Context) {
	link, err := s.store.GetLink(c.Request.Context(), s.currentUserID(), c.Param("id"))
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load link"})
		return
	}
	c.JSON(http.StatusOK, link)
}

// CreateLink godoc
// @Summary      Link an owned playlist pair
// @Description  Links an existing Spotify and YouTube Music playlist, optionally creating the counterpart playlist
// @Tags         links
// @Accept       json
// @Produce      json
// @Param        body  body      models.CreateLinkRequest  true  "Playlist link configuration"
// @Security     ApiKeyAuth
// @Success      201   {object}  models.PlaylistLink
// @Failure      400   {object}  models.ErrorResponse
// @Failure      401   {object}  models.ErrorResponse
// @Failure      502   {object}  models.ErrorResponse
// @Router       /api/links [post]
func (s *Server) CreateLink(c *gin.Context) {
	var req models.CreateLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
		return
	}
	if !isValidDirection(req.Direction) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid direction"})
		return
	}
	deletionMode := req.DeletionMode
	if deletionMode == "" {
		deletionMode = models.DeletionModeAdditive
	}
	if !isValidDeletionMode(deletionMode) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid deletion_mode"})
		return
	}

	spID := providers.ExtractSpotifyPlaylistID(req.SpotifyPlaylistID)
	ytID := providers.ExtractYTMusicPlaylistID(req.YTMusicPlaylistID)
	name := req.Name

	if req.CreateOnPlatform == models.PlatformYTMusic {
		if spID == "" {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "spotify_playlist_id is required when creating on ytmusic"})
			return
		}
		sp, err := s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
			return
		}
		yt, err := s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), true)
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
			return
		}
		if name == "" {
			detail, err := sp.GetPlaylist(c.Request.Context(), spID)
			if err != nil {
				c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
				return
			}
			name = detail.Name
		}
		created, err := yt.CreatePlaylist(c.Request.Context(), name, "Synced from Spotify by playlist-sync", false)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		ytID = created.ID
	} else if req.CreateOnPlatform == models.PlatformSpotify {
		if ytID == "" {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "ytmusic_playlist_id is required when creating on spotify"})
			return
		}
		yt, err := s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), true)
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
			return
		}
		sp, err := s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if err != nil {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
			return
		}
		if name == "" {
			detail, err := yt.GetPlaylist(c.Request.Context(), ytID)
			if err != nil {
				c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
				return
			}
			name = detail.Name
		}
		created, err := sp.CreatePlaylist(c.Request.Context(), name, "Synced from YouTube Music by playlist-sync", false)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		spID = created.ID
	}

	if spID == "" || ytID == "" {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "both spotify_playlist_id and ytmusic_playlist_id are required"})
		return
	}
	if name == "" {
		name = "Linked Playlist"
	}

	link, err := s.store.CreateLink(c.Request.Context(), models.PlaylistLink{
		UserID:            s.currentUserID(),
		Name:              name,
		SpotifyPlaylistID: spID,
		YTMusicPlaylistID: ytID,
		Direction:         req.Direction,
		DeletionMode:      deletionMode,
		IsPublicMirror:    false,
		KeepUpdating:      true,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to create link"})
		return
	}
	c.JSON(http.StatusCreated, link)
}

// MirrorPublicPlaylist godoc
// @Summary      Mirror a public playlist to the other platform
// @Description  Creates a one-way public mirror link; the owned target playlist is created only when Apply Sync is confirmed
// @Tags         links
// @Accept       json
// @Produce      json
// @Param        body  body      models.MirrorPublicPlaylistRequest  true  "Public playlist source"
// @Success      201   {object}  models.PlaylistLink
// @Security     ApiKeyAuth
// @Failure      400   {object}  models.ErrorResponse
// @Failure      401   {object}  models.ErrorResponse
// @Failure      502   {object}  models.ErrorResponse
// @Router       /api/links/mirror [post]
func (s *Server) MirrorPublicPlaylist(c *gin.Context) {
	var req models.MirrorPublicPlaylistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
		return
	}

	var spID, ytID, direction, name string
	switch req.SourcePlatform {
	case models.PlatformSpotify:
		spID = providers.ExtractSpotifyPlaylistID(req.SourcePlaylist)
		sp, err := s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "spotify is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		_, err = s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), true)
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "ytmusic is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		srcDetail, err := sp.GetPlaylist(c.Request.Context(), spID)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		name = req.TargetName
		if name == "" {
			name = srcDetail.Name
		}
		// Defer creating the target YouTube Music playlist until the user confirms Apply Sync.
		ytID = ""
		direction = models.DirectionSpotifyToYTMusic
	case models.PlatformYTMusic:
		ytID = providers.ExtractYTMusicPlaylistID(req.SourcePlaylist)
		yt, err := s.syncService.GetYTMusicProvider(c.Request.Context(), s.currentUserID(), false)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		_, err = s.syncService.GetSpotifyProvider(c.Request.Context(), s.currentUserID())
		if errors.Is(err, services.ErrPlatformNotConnected) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: "spotify is not connected"})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		srcDetail, err := yt.GetPublicPlaylist(c.Request.Context(), ytID)
		if err != nil {
			c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
			return
		}
		name = req.TargetName
		if name == "" {
			name = srcDetail.Name
		}
		// Defer creating the target Spotify playlist until the user confirms Apply Sync.
		spID = ""
		direction = models.DirectionYTMusicToSpotify
	default:
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "source_platform must be spotify or ytmusic"})
		return
	}

	source := req.SourcePlatform
	link, err := s.store.CreateLink(c.Request.Context(), models.PlaylistLink{
		UserID:            s.currentUserID(),
		Name:              name,
		SpotifyPlaylistID: spID,
		YTMusicPlaylistID: ytID,
		Direction:         direction,
		DeletionMode:      models.DeletionModeMirror,
		IsPublicMirror:    true,
		SourcePlatform:    &source,
		KeepUpdating:      true,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to save public mirror link"})
		return
	}
	c.JSON(http.StatusCreated, link)
}

// UpdateLink godoc
// @Summary      Update playlist link settings
// @Description  Updates name, direction, deletion_mode, or keep_updating (for public mirrors)
// @Tags         links
// @Accept       json
// @Produce      json
// @Param        id    path      string                    true  "Link ID"
// @Param        body  body      models.UpdateLinkRequest  true  "Fields to update"
// @Security     ApiKeyAuth
// @Success      200   {object}  models.PlaylistLink
// @Failure      400   {object}  models.ErrorResponse
// @Failure      401   {object}  models.ErrorResponse
// @Failure      404   {object}  models.ErrorResponse
// @Router       /api/links/{id} [patch]
func (s *Server) UpdateLink(c *gin.Context) {
	link, err := s.store.GetLink(c.Request.Context(), s.currentUserID(), c.Param("id"))
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load link"})
		return
	}

	var req models.UpdateLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
		return
	}
	if req.Name != nil && *req.Name != "" {
		link.Name = *req.Name
	}
	if req.Direction != nil {
		if !isValidDirection(*req.Direction) {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid direction"})
			return
		}
		if link.IsPublicMirror {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "cannot change direction of a public mirror"})
			return
		}
		link.Direction = *req.Direction
	}
	if req.DeletionMode != nil {
		if !isValidDeletionMode(*req.DeletionMode) {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: "invalid deletion_mode"})
			return
		}
		link.DeletionMode = *req.DeletionMode
	}
	if req.KeepUpdating != nil {
		link.KeepUpdating = *req.KeepUpdating
	}

	updated, err := s.store.UpdateLink(c.Request.Context(), link)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to update link"})
		return
	}
	c.JSON(http.StatusOK, updated)
}

// DeleteLink godoc
// @Summary      Delete a playlist link
// @Description  Removes a playlist link and its sync history without deleting the underlying playlists
// @Tags         links
// @Produce      json
// @Security     ApiKeyAuth
// @Param        id   path      string  true  "Link ID"
// @Success      200  {object}  map[string]string
// @Failure      401  {object}  models.ErrorResponse
// @Failure      404  {object}  models.ErrorResponse
// @Router       /api/links/{id} [delete]
func (s *Server) DeleteLink(c *gin.Context) {
	err := s.store.DeleteLink(c.Request.Context(), s.currentUserID(), c.Param("id"))
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to delete link"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func isValidDirection(d string) bool {
	return d == models.DirectionSpotifyToYTMusic || d == models.DirectionYTMusicToSpotify || d == models.DirectionTwoWay
}

func isValidDeletionMode(m string) bool {
	return m == models.DeletionModeAdditive || m == models.DeletionModeMirror
}
