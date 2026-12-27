package services

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"playlist-sync/internal/models"
	"playlist-sync/internal/providers"
)

var (
	ErrLinkNotReady        = errors.New("link has no target playlist yet; apply a sync first")
	ErrInvalidRepairSource = errors.New("source must be spotify or ytmusic")
	ErrRepairNotFound      = errors.New("no repair has been run for this link")
)

// repairTracker keeps the latest repair status per link in memory (single-instance backend).
type repairTracker struct {
	mu       sync.Mutex
	byLinkID map[string]models.RepairStatus
}

func (t *repairTracker) get(linkID string) (models.RepairStatus, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st, ok := t.byLinkID[linkID]
	return st, ok
}

func (t *repairTracker) update(linkID string, fn func(*models.RepairStatus)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.byLinkID[linkID]
	fn(&st)
	t.byLinkID[linkID] = st
}

// tryStart registers a new running repair unless one is already running for the link.
func (t *repairTracker) tryStart(st models.RepairStatus) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if cur, ok := t.byLinkID[st.LinkID]; ok && cur.Status == models.RepairStatusRunning {
		return false
	}
	t.byLinkID[st.LinkID] = st
	return true
}

// resolveRepairSource picks which playlist is the source of truth for order and cover.
func resolveRepairSource(link models.PlaylistLink, requested string) (string, error) {
	switch {
	case link.IsPublicMirror && link.SourcePlatform != nil:
		return *link.SourcePlatform, nil
	case link.Direction == models.DirectionSpotifyToYTMusic:
		return models.PlatformSpotify, nil
	case link.Direction == models.DirectionYTMusicToSpotify:
		return models.PlatformYTMusic, nil
	}
	switch requested {
	case "", models.PlatformSpotify:
		return models.PlatformSpotify, nil
	case models.PlatformYTMusic:
		return models.PlatformYTMusic, nil
	}
	return "", ErrInvalidRepairSource
}

// GetRepairStatus returns the latest repair status for a link.
func (s *SyncService) GetRepairStatus(ctx context.Context, userID, linkID string) (models.RepairStatus, error) {
	if _, err := s.store.GetLink(ctx, userID, linkID); err != nil {
		return models.RepairStatus{}, err
	}
	st, ok := s.repairs.get(linkID)
	if !ok {
		return models.RepairStatus{}, ErrRepairNotFound
	}
	return st, nil
}

// RepairOptions controls which parts of the target playlist a repair job updates.
type RepairOptions struct {
	Source     string
	FixOrder   bool
	FixCover   bool
	ForceCover bool
}

// StartRepairJob queues a background job that copies the source cover to the target playlist
// and/or reorders the target tracks to match the source order.
func (s *SyncService) StartRepairJob(ctx context.Context, userID, linkID string, opts RepairOptions) (models.RepairStatus, error) {
	if !opts.FixOrder && !opts.FixCover {
		opts.FixOrder = true
		opts.FixCover = true
	}
	link, err := s.store.GetLink(ctx, userID, linkID)
	if err != nil {
		return models.RepairStatus{}, err
	}
	if link.SpotifyPlaylistID == "" || link.YTMusicPlaylistID == "" {
		return models.RepairStatus{}, ErrLinkNotReady
	}
	source, err := resolveRepairSource(link, opts.Source)
	if err != nil {
		return models.RepairStatus{}, err
	}
	if _, err := s.GetSpotifyProvider(ctx, userID); err != nil {
		return models.RepairStatus{}, fmt.Errorf("spotify: %w", err)
	}
	if _, err := s.GetYTMusicProvider(ctx, userID, true); err != nil {
		return models.RepairStatus{}, fmt.Errorf("ytmusic: %w", err)
	}

	st := models.RepairStatus{
		LinkID:         linkID,
		SourcePlatform: source,
		Status:         models.RepairStatusRunning,
		Message:        "Queued",
		StartedAt:      time.Now().UTC(),
	}
	if !s.repairs.tryStart(st) {
		return models.RepairStatus{}, ErrRunInProgress
	}
	s.jobs.Enqueue(func() {
		s.executeRepair(context.Background(), userID, link, source, opts)
	})
	return st, nil
}

func (s *SyncService) executeRepair(ctx context.Context, userID string, link models.PlaylistLink, source string, opts RepairOptions) {
	setMsg := func(msg string) {
		s.repairs.update(link.ID, func(st *models.RepairStatus) { st.Message = msg })
	}
	fail := func(err error) {
		now := time.Now().UTC()
		s.repairs.update(link.ID, func(st *models.RepairStatus) {
			st.Status = models.RepairStatusFailed
			st.Error = err.Error()
			st.FinishedAt = &now
		})
	}

	sp, err := s.GetSpotifyProvider(ctx, userID)
	if err != nil {
		fail(fmt.Errorf("spotify: %w", err))
		return
	}
	yt, err := s.GetYTMusicProvider(ctx, userID, true)
	if err != nil {
		fail(fmt.Errorf("ytmusic: %w", err))
		return
	}

	setMsg("Fetching playlists")
	spDetail, err := sp.GetPlaylist(ctx, link.SpotifyPlaylistID)
	if err != nil {
		fail(err)
		return
	}
	var ytDetail models.PlaylistDetail
	if isPublicYTMusicMirrorSource(link) {
		ytDetail, err = yt.GetPublicPlaylist(ctx, link.YTMusicPlaylistID)
	} else {
		ytDetail, err = yt.GetPlaylist(ctx, link.YTMusicPlaylistID)
	}
	if err != nil {
		fail(err)
		return
	}

	srcDetail, dstDetail := spDetail, ytDetail
	if source == models.PlatformYTMusic {
		srcDetail, dstDetail = ytDetail, spDetail
	}

	if opts.FixCover {
		if srcDetail.CoverURL != "" && srcDetail.CoverURL == link.SyncedCoverURL && !opts.ForceCover {
			s.repairs.update(link.ID, func(st *models.RepairStatus) {
				st.CoverSkipped = true
				st.CoverUpdated = false
			})
		} else {
			setMsg("Copying playlist cover")
			coverErr := s.copyCover(ctx, srcDetail, dstDetail, sp, yt)
			if coverErr == nil && srcDetail.CoverURL != "" {
				_ = s.store.UpdateLinkSyncedCover(ctx, link.ID, srcDetail.CoverURL)
			}
			s.repairs.update(link.ID, func(st *models.RepairStatus) {
				st.CoverUpdated = coverErr == nil
				if coverErr != nil {
					st.CoverError = coverErr.Error()
				}
			})
		}
	}

	if opts.FixOrder {
		setMsg("Planning track order")
		mapping, err := s.sourceToTargetMapping(ctx, userID, source)
		if err != nil {
			fail(err)
			return
		}
		desired := PlanTargetOrder(srcDetail.Tracks, dstDetail.Tracks, mapping)
		moves := PlanReorderMoves(desired)
		s.repairs.update(link.ID, func(st *models.RepairStatus) { st.ProgressTotal = len(moves) })

		for i, m := range moves {
			track := dstDetail.Tracks[m.TargetIndex]
			setMsg(fmt.Sprintf("Moving %d/%d: %s", i+1, len(moves), track.Title))
			if source == models.PlatformSpotify {
				err = yt.MoveItem(ctx, dstDetail.ID, track, m.FinalPos)
				time.Sleep(150 * time.Millisecond) // avoid YouTube 409 playlist lock contention
			} else {
				err = sp.MoveItem(ctx, dstDetail.ID, m.From, m.InsertBefore)
			}
			if err != nil {
				fail(err)
				return
			}
			s.repairs.update(link.ID, func(st *models.RepairStatus) {
				st.ProgressCurrent = i + 1
				st.TracksMoved = i + 1
			})
		}
	}

	now := time.Now().UTC()
	s.repairs.update(link.ID, func(st *models.RepairStatus) {
		st.Status = models.RepairStatusDone
		st.Message = "Done"
		st.FinishedAt = &now
	})
}

func (s *SyncService) copyCover(ctx context.Context, src, dst models.PlaylistDetail, sp *providers.SpotifyProvider, yt *providers.HybridYTMusicProvider) error {
	if src.CoverURL == "" {
		return errors.New("source playlist has no cover image")
	}
	img, ct, err := downloadCoverImage(ctx, src.CoverURL)
	if err != nil {
		return err
	}
	if dst.Platform == models.PlatformSpotify {
		return sp.UploadCover(ctx, dst.ID, img, ct)
	}
	return yt.UploadCoverExisting(ctx, dst.ID, img, ct)
}

func (s *SyncService) sourceToTargetMapping(ctx context.Context, userID, source string) (map[string]string, error) {
	mappings, err := s.store.ListTrackMappings(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(mappings))
	for _, m := range mappings {
		if source == models.PlatformSpotify {
			out[m.SpotifyTrackID] = m.YTMusicVideoID
		} else {
			out[m.YTMusicVideoID] = m.SpotifyTrackID
		}
	}
	return out, nil
}
