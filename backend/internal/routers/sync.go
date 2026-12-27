package routers

import (
	"errors"
	"net/http"

	"playlist-sync/internal/db"
	"playlist-sync/internal/models"
	"playlist-sync/internal/services"

	"github.com/gin-gonic/gin"
)

// PreviewSync godoc
// @Summary      Generate a sync diff preview
// @Description  Computes snapshot diff, auto-matches high-confidence tracks, flags conflicts and unmatched tracks, and persists a preview run
// @Tags         sync
// @Produce      json
// @Param        id   path      string  true  "Link ID"
// @Success      200  {object}  models.SyncRun
// @Failure      401  {object}  models.ErrorResponse
// @Failure      404  {object}  models.ErrorResponse
// @Failure      502  {object}  models.ErrorResponse
// @Router       /api/links/{id}/sync/preview [post]
func (s *Server) PreviewSync(c *gin.Context) {
	run, err := s.syncService.PreviewSync(c.Request.Context(), s.currentUserID(), c.Param("id"))
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "link not found"})
		return
	}
	if errors.Is(err, services.ErrPlatformNotConnected) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{Error: err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, run)
}

// ApplySync godoc
// @Summary      Apply a previewed sync run
// @Description  Applies approved operations and user resolutions from a preview sync run and updates the link snapshot
// @Tags         sync
// @Accept       json
// @Produce      json
// @Param        runId  path      string                   true  "Sync Run ID"
// @Param        body   body      models.ApplySyncRequest  true  "Manual resolutions for conflicts and unmatched tracks"
// @Success      200    {object}  models.SyncRun
// @Failure      400    {object}  models.ErrorResponse
// @Failure      404    {object}  models.ErrorResponse
// @Failure      409    {object}  models.ErrorResponse
// @Failure      502    {object}  models.ErrorResponse
// @Router       /api/sync-runs/{runId}/apply [post]
func (s *Server) ApplySync(c *gin.Context) {
	var req models.ApplySyncRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{Error: err.Error()})
			return
		}
	}
	run, err := s.syncService.ApplySync(c.Request.Context(), s.currentUserID(), c.Param("runId"), req)
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "sync run not found"})
		return
	}
	if errors.Is(err, services.ErrAlreadyApplied) {
		c.JSON(http.StatusConflict, models.ErrorResponse{Error: err.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadGateway, models.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, run)
}

// ListSyncRuns godoc
// @Summary      List sync run history
// @Description  Lists recent sync runs, optionally filtered by link_id
// @Tags         sync
// @Produce      json
// @Param        link_id  query     string  false  "Filter by link ID"
// @Success      200      {array}   models.SyncRun
// @Failure      500      {object}  models.ErrorResponse
// @Router       /api/sync-runs [get]
func (s *Server) ListSyncRuns(c *gin.Context) {
	runs, err := s.store.ListSyncRuns(c.Request.Context(), s.currentUserID(), c.Query("link_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to list sync runs"})
		return
	}
	c.JSON(http.StatusOK, runs)
}

// GetSyncRun godoc
// @Summary      Get a sync run with items
// @Description  Returns a sync run and all planned or applied track items
// @Tags         sync
// @Produce      json
// @Param        runId  path      string  true  "Sync Run ID"
// @Success      200    {object}  models.SyncRun
// @Failure      404    {object}  models.ErrorResponse
// @Router       /api/sync-runs/{runId} [get]
func (s *Server) GetSyncRun(c *gin.Context) {
	run, err := s.store.GetSyncRun(c.Request.Context(), s.currentUserID(), c.Param("runId"))
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{Error: "sync run not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{Error: "failed to load sync run"})
		return
	}
	c.JSON(http.StatusOK, run)
}
