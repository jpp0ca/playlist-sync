package routers

import (
	"errors"
	"net/http"

	"playlist-sync/internal/db"
	"playlist-sync/internal/models"
	"playlist-sync/internal/services"

	"github.com/gin-gonic/gin"
)

// StartRepair godoc
// @Summary      Queue a repair of playlist order and/or cover
// @Description  Enqueues a background job that copies the source playlist cover to the target and/or reorders target tracks to match the source order. Defaults to both order=true and cover=true. Unchanged covers are skipped unless force=true. The source is fixed for one-way links and public mirrors; for two-way links pass source (default spotify). Poll GET /api/links/{id}/repair for progress.
// @Tags         links
// @Security     ApiKeyAuth
// @Produce      json
// @Param        id      path      string  true   "Link ID"
// @Param        source  query     string  false  "Source of truth for two-way links"  Enums(spotify, ytmusic)
// @Param        order   query     bool    false  "Reorder target tracks to match source (default true)"
// @Param        cover   query     bool    false  "Re-copy source cover to target (default true)"
// @Param        force   query     bool    false  "Re-upload cover even if the source cover URL matches last synced cover"
// @Success      202     {object}  models.RepairStatus
// @Failure      400     {object}  models.ErrorResponse
// @Failure      401     {object}  models.ErrorResponse
// @Failure      404     {object}  models.ErrorResponse
// @Failure      409     {object}  models.ErrorResponse
// @Failure      502     {object}  models.ErrorResponse
// @Router       /api/links/{id}/repair [post]
func (s *Server) StartRepair(c *gin.Context) {
	opts := services.RepairOptions{
		Source:     c.Query("source"),
		FixOrder:   c.Query("order") != "false",
		FixCover:   c.Query("cover") != "false",
		ForceCover: c.Query("force") == "true",
	}
	if c.Query("order") == "" && c.Query("cover") == "" {
		opts.FixOrder = true
		opts.FixCover = true
	}
	st, err := s.syncService.StartRepairJob(c.Request.Context(), s.currentUserID(), c.Param("id"), opts)
	switch {
	case err == nil:
		c.JSON(http.StatusAccepted, st)
	case errors.Is(err, db.ErrNotFound):
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
	case errors.Is(err, services.ErrLinkNotReady), errors.Is(err, services.ErrInvalidRepairSource):
		c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
	case errors.Is(err, services.ErrPlatformNotConnected):
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
	case errors.Is(err, services.ErrRunInProgress):
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: "a repair is already running for this link"})
	default:
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
	}
}

// GetYouTubeQuota godoc
// @Summary      Get estimated daily YouTube Data API quota usage
// @Description  Returns estimated quota units consumed today (Pacific Time), daily limit, remaining units, and next reset time
// @Tags         quota
// @Security     ApiKeyAuth
// @Produce      json
// @Success      200  {object}  models.YouTubeQuotaStatus
// @Failure      401  {object}  models.ErrorResponse
// @Failure      500  {object}  models.ErrorResponse
// @Router       /api/quota/youtube [get]
func (s *Server) GetYouTubeQuota(c *gin.Context) {
	status, err := s.syncService.GetYouTubeQuotaStatus(c.Request.Context(), s.currentUserID())
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load youtube quota status"})
		return
	}
	c.JSON(http.StatusOK, status)
}

// GetRepair godoc
// @Summary      Get repair job status
// @Description  Returns progress and result of the latest order/cover repair for a link
// @Tags         links
// @Security     ApiKeyAuth
// @Produce      json
// @Param        id   path      string  true  "Link ID"
// @Success      200  {object}  models.RepairStatus
// @Failure      401  {object}  models.ErrorResponse
// @Failure      404  {object}  models.ErrorResponse
// @Router       /api/links/{id}/repair [get]
func (s *Server) GetRepair(c *gin.Context) {
	st, err := s.syncService.GetRepairStatus(c.Request.Context(), s.currentUserID(), c.Param("id"))
	switch {
	case err == nil:
		c.JSON(http.StatusOK, st)
	case errors.Is(err, db.ErrNotFound):
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
	case errors.Is(err, services.ErrRepairNotFound):
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load repair status"})
	}
}
