package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"playlist-sync/internal/db"
	"playlist-sync/internal/models"
	"playlist-sync/internal/providers"

	"golang.org/x/oauth2"
)

var (
	ErrPlatformNotConnected = errors.New("platform account is not connected")
	ErrAlreadyApplied       = errors.New("sync run has already been applied")
	ErrRunInProgress        = errors.New("sync run is already running")
)

type SyncService struct {
	store              *db.Store
	spotifyOAuth       *providers.SpotifyOAuth
	youtubeOAuth       *providers.YouTubeOAuth
	ytmusicServiceURL  string
	ytmusicInternalKey string
	jobs               *JobQueue
	repairs            *repairTracker
}

func NewSyncService(store *db.Store, spotifyOAuth *providers.SpotifyOAuth, youtubeOAuth *providers.YouTubeOAuth, ytmusicServiceURL string) *SyncService {
	return &SyncService{
		store:             store,
		spotifyOAuth:      spotifyOAuth,
		youtubeOAuth:      youtubeOAuth,
		ytmusicServiceURL: ytmusicServiceURL,
		jobs:              NewJobQueue(2, 64),
		repairs:           &repairTracker{byLinkID: make(map[string]models.RepairStatus)},
	}
}

func (s *SyncService) SetYTMusicInternalKey(key string) {
	s.ytmusicInternalKey = key
}

func (s *SyncService) GetSpotifyProvider(ctx context.Context, userID string) (*providers.SpotifyProvider, error) {
	var token oauth2.Token
	cred, err := s.store.GetCredential(ctx, userID, models.PlatformSpotify, &token)
	if errors.Is(err, db.ErrNotFound) {
		return nil, ErrPlatformNotConnected
	}
	if err != nil {
		return nil, err
	}
	client, httpClient, err := s.spotifyOAuth.Client(ctx, &token, func(refreshed *oauth2.Token) {
		var exp *time.Time
		if !refreshed.Expiry.IsZero() {
			t := refreshed.Expiry
			exp = &t
		}
		_ = s.store.UpsertCredential(ctx, userID, models.PlatformSpotify, refreshed, cred.AccountID, cred.DisplayName, exp)
	})
	if err != nil {
		return nil, err
	}
	return providers.NewSpotifyProvider(client, httpClient, cred.AccountID), nil
}

func (s *SyncService) GetYTMusicProvider(ctx context.Context, userID string, required bool) (*providers.HybridYTMusicProvider, error) {
	var token oauth2.Token
	cred, err := s.store.GetCredential(ctx, userID, models.PlatformYTMusic, &token)
	if errors.Is(err, db.ErrNotFound) {
		if required {
			return nil, ErrPlatformNotConnected
		}
		return providers.NewHybridYTMusicProvider(nil, s.ytmusicServiceURL, "").WithSidecarKey(s.ytmusicInternalKey), nil
	}
	if err != nil {
		return nil, err
	}
	httpClient, err := s.youtubeOAuth.Client(ctx, &token, func(refreshed *oauth2.Token) {
		var exp *time.Time
		if !refreshed.Expiry.IsZero() {
			t := refreshed.Expiry
			exp = &t
		}
		_ = s.store.UpsertCredential(ctx, userID, models.PlatformYTMusic, refreshed, cred.AccountID, cred.DisplayName, exp)
	})
	if err != nil {
		return nil, err
	}
	return providers.NewHybridYTMusicProvider(httpClient, s.ytmusicServiceURL, cred.AccountID).
		WithSidecarKey(s.ytmusicInternalKey).
		WithQuotaTracker(func(units int) { s.recordYouTubeQuota(userID, units) }), nil
}

// StartPreviewJob validates prerequisites, persists a queued sync run, and computes the diff/matches asynchronously.
func (s *SyncService) StartPreviewJob(ctx context.Context, userID, linkID string) (models.SyncRun, error) {
	if _, err := s.store.GetLink(ctx, userID, linkID); err != nil {
		return models.SyncRun{}, err
	}
	if _, err := s.GetSpotifyProvider(ctx, userID); err != nil {
		return models.SyncRun{}, fmt.Errorf("spotify: %w", err)
	}
	if _, err := s.GetYTMusicProvider(ctx, userID, true); err != nil {
		return models.SyncRun{}, fmt.Errorf("ytmusic: %w", err)
	}

	run, err := s.store.CreateSyncRun(ctx, userID, linkID, models.RunStatusPreviewQueued, models.SyncRunSummary{}, nil)
	if err != nil {
		return models.SyncRun{}, err
	}
	_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusPreviewQueued, 0, 0, "Queued preview job")
	run.ProgressMessage = "Queued preview job"

	s.jobs.Enqueue(func() {
		s.executePreview(context.Background(), userID, linkID, run.ID)
	})
	return run, nil
}

func (s *SyncService) executePreview(ctx context.Context, userID, linkID, runID string) {
	_ = s.store.UpdateSyncRunProgress(ctx, runID, models.RunStatusPreviewRunning, 0, 0, "Fetching playlists from Spotify and YouTube Music")

	link, err := s.store.GetLink(ctx, userID, linkID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}
	sp, err := s.GetSpotifyProvider(ctx, userID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, "spotify: "+err.Error())
		return
	}
	yt, err := s.GetYTMusicProvider(ctx, userID, true)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, "ytmusic: "+err.Error())
		return
	}

	var spTracks, ytTracks []models.Track
	if link.SpotifyPlaylistID != "" {
		spDetail, err := sp.GetPlaylist(ctx, link.SpotifyPlaylistID)
		if err != nil {
			_ = s.store.FailSyncRun(ctx, runID, err.Error())
			return
		}
		spTracks = spDetail.Tracks
	}
	if link.YTMusicPlaylistID != "" {
		var ytDetail models.PlaylistDetail
		var err error
		if isPublicYTMusicMirrorSource(link) {
			ytDetail, err = yt.GetPublicPlaylist(ctx, link.YTMusicPlaylistID)
		} else {
			ytDetail, err = yt.GetPlaylist(ctx, link.YTMusicPlaylistID)
		}
		if err != nil {
			_ = s.store.FailSyncRun(ctx, runID, err.Error())
			return
		}
		ytTracks = ytDetail.Tracks
	}

	snapshot, err := s.store.GetSnapshot(ctx, link.ID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}
	mappings, err := s.store.ListTrackMappings(ctx, userID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}

	spToYT := make(map[string]string, len(mappings))
	ytToSP := make(map[string]string, len(mappings))
	for _, m := range mappings {
		spToYT[m.SpotifyTrackID] = m.YTMusicVideoID
		ytToSP[m.YTMusicVideoID] = m.SpotifyTrackID
	}
	spExistingIDs := make(map[string]bool, len(spTracks))
	for _, t := range spTracks {
		spExistingIDs[t.ID] = true
	}
	ytExistingIDs := make(map[string]bool, len(ytTracks))
	for _, t := range ytTracks {
		ytExistingIDs[t.ID] = true
	}

	diff := ComputeDiff(link, spTracks, ytTracks, snapshot, mappings)
	totalOps := len(diff.Ops)
	_ = s.store.UpdateSyncRunProgress(ctx, runID, models.RunStatusPreviewRunning, 0, totalOps, fmt.Sprintf("Matching %d track changes", totalOps))

	items := make([]models.SyncRunItem, 0, totalOps)
	var summary models.SyncRunSummary

	for idx, op := range diff.Ops {
		_ = s.store.UpdateSyncRunProgress(ctx, runID, models.RunStatusPreviewRunning, idx+1, totalOps, fmt.Sprintf("Matching %d/%d: %s", idx+1, totalOps, op.SourceTrack.Title))

		item := models.SyncRunItem{
			Action:         op.Action,
			SourcePlatform: op.SourcePlatform,
			TargetPlatform: op.TargetPlatform,
			SourceTrack:    op.SourceTrack,
			MatchedTrack:   op.MatchedTrack,
			Candidates:     []models.Track{},
		}

		switch op.Action {
		case models.ActionConflict:
			item.Resolution = models.ResolutionPending
			summary.Conflicts++
		case models.ActionRemoveFromSpotify:
			item.Resolution = models.ResolutionAuto
			summary.RemovedFromSpotify++
		case models.ActionRemoveFromYTMusic:
			item.Resolution = models.ResolutionAuto
			summary.RemovedFromYTMusic++
		case models.ActionAddToYTMusic:
			if s.resolveAddMatch(ctx, yt, op.SourceTrack, spToYT[op.SourceTrack.ID], ytExistingIDs, &item) {
				continue
			}
			if item.Resolution == models.ResolutionAuto {
				summary.AddedToYTMusic++
			} else {
				summary.Unmatched++
			}
		case models.ActionAddToSpotify:
			if s.resolveAddMatch(ctx, sp, op.SourceTrack, ytToSP[op.SourceTrack.ID], spExistingIDs, &item) {
				continue
			}
			if item.Resolution == models.ResolutionAuto {
				summary.AddedToSpotify++
			} else {
				summary.Unmatched++
			}
		}
		items = append(items, item)
	}

	if err := s.store.CompletePreviewRun(ctx, runID, summary, items); err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
	}
}

// resolveAddMatch returns true when the resolved target track already exists in targetExistingIDs (skip duplicate).
func (s *SyncService) resolveAddMatch(ctx context.Context, target providers.MusicProvider, src models.Track, cachedTargetID string, targetExistingIDs map[string]bool, item *models.SyncRunItem) bool {
	query := BuildSearchQuery(src)
	candidates, err := target.SearchTracks(ctx, query, 20)
	if err != nil {
		item.ErrorMessage = err.Error()
		item.Action = models.ActionUnmatched
		item.Resolution = models.ResolutionPending
		return false
	}

	if cachedTargetID != "" {
		if targetExistingIDs[cachedTargetID] {
			return true
		}
		for i := range candidates {
			if candidates[i].ID == cachedTargetID {
				match := candidates[i]
				item.MatchedTrack = &match
				item.SelectedTargetID = match.ID
				item.Confidence = 1.0
				item.Candidates = limitCandidates(candidates, 5)
				item.Resolution = models.ResolutionAuto
				return false
			}
		}
		match := models.Track{ID: cachedTargetID, Title: src.Title, Artists: src.Artists, DurationMS: src.DurationMS}
		item.MatchedTrack = &match
		item.SelectedTargetID = cachedTargetID
		item.Confidence = 1.0
		item.Candidates = limitCandidates(candidates, 5)
		item.Resolution = models.ResolutionAuto
		return false
	}

	best, confidence, ranked := RankCandidates(src, candidates)
	// YT Music songs search sometimes buries official releases; try alternate query and videos fallback.
	if yt, ok := target.(*providers.HybridYTMusicProvider); ok && confidence < 0.90 {
		if alt, err := yt.SearchTracksWithFilter(ctx, BuildFallbackSearchQuery(src), 20, "songs"); err == nil {
			candidates = append(candidates, alt...)
			best, confidence, ranked = RankCandidates(src, candidates)
		}
		if confidence < AutoMatchThreshold {
			if vids, err := yt.SearchTracksWithFilter(ctx, query, 20, "videos"); err == nil {
				candidates = append(candidates, vids...)
				best, confidence, ranked = RankCandidates(src, candidates)
			}
		}
	}

	item.Candidates = limitCandidates(ranked, 5)
	item.Confidence = confidence
	if best != nil && confidence >= AutoMatchThreshold {
		if targetExistingIDs[best.ID] {
			return true
		}
		item.MatchedTrack = best
		item.SelectedTargetID = best.ID
		item.Resolution = models.ResolutionAuto
		return false
	}
	item.MatchedTrack = best
	item.Action = models.ActionUnmatched
	item.Resolution = models.ResolutionPending
	return false
}

func limitCandidates(tracks []models.Track, n int) []models.Track {
	if len(tracks) <= n {
		return tracks
	}
	return tracks[:n]
}

// StartApplyJob saves user resolutions, marks the run queued, and executes playlist mutations asynchronously.
func (s *SyncService) StartApplyJob(ctx context.Context, userID, runID string, req models.ApplySyncRequest) (models.SyncRun, error) {
	run, err := s.store.GetSyncRun(ctx, userID, runID)
	if err != nil {
		return models.SyncRun{}, err
	}
	if run.Status == models.RunStatusApplied {
		return models.SyncRun{}, ErrAlreadyApplied
	}
	if run.Status == models.RunStatusApplyQueued || run.Status == models.RunStatusApplying ||
		run.Status == models.RunStatusPreviewQueued || run.Status == models.RunStatusPreviewRunning {
		return models.SyncRun{}, ErrRunInProgress
	}

	resByID := make(map[string]models.ItemResolutionInput, len(req.Resolutions))
	for _, r := range req.Resolutions {
		resByID[r.ItemID] = r
	}
	for i := range run.Items {
		if override, ok := resByID[run.Items[i].ID]; ok {
			run.Items[i].Resolution = override.Resolution
			if override.SelectedTargetID != "" {
				run.Items[i].SelectedTargetID = override.SelectedTargetID
			}
		}
	}
	if err := s.store.SaveRunResolutions(ctx, run.Items); err != nil {
		return models.SyncRun{}, err
	}
	if err := s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplyQueued, 0, len(run.Items), "Queued apply job"); err != nil {
		return models.SyncRun{}, err
	}
	run.Status = models.RunStatusApplyQueued
	run.ProgressMessage = "Queued apply job"

	s.jobs.Enqueue(func() {
		s.executeApply(context.Background(), userID, run.ID)
	})
	return run, nil
}

func (s *SyncService) executeApply(ctx context.Context, userID, runID string) {
	run, err := s.store.GetSyncRun(ctx, userID, runID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}
	link, err := s.store.GetLink(ctx, userID, run.LinkID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}
	sp, err := s.GetSpotifyProvider(ctx, userID)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}
	yt, err := s.GetYTMusicProvider(ctx, userID, true)
	if err != nil {
		_ = s.store.FailSyncRun(ctx, runID, err.Error())
		return
	}

	var addToSP, rmFromSP, addToYT, rmFromYT []models.Track
	var newMappings []models.TrackMapping
	var summary models.SyncRunSummary

	for i := range run.Items {
		item := &run.Items[i]
		if item.Resolution == models.ResolutionSkipped {
			summary.Skipped++
			continue
		}

		switch item.Action {
		case models.ActionConflict:
			switch item.Resolution {
			case models.ResolutionKeepSpotify:
				if item.MatchedTrack != nil && item.MatchedTrack.ID != "" {
					rmFromYT = append(rmFromYT, *item.MatchedTrack)
					summary.RemovedFromYTMusic++
				}
			case models.ResolutionKeepYTMusic:
				if item.MatchedTrack != nil && item.MatchedTrack.ID != "" {
					rmFromSP = append(rmFromSP, *item.MatchedTrack)
					summary.RemovedFromSpotify++
				}
			case models.ResolutionDeleteBoth:
				rmFromSP = append(rmFromSP, item.SourceTrack)
				if item.MatchedTrack != nil {
					rmFromYT = append(rmFromYT, *item.MatchedTrack)
				}
				summary.RemovedFromSpotify++
				summary.RemovedFromYTMusic++
			default:
				summary.Skipped++
			}
		case models.ActionAddToYTMusic, models.ActionUnmatched:
			if item.TargetPlatform == models.PlatformYTMusic {
				targetID := pickTargetID(item)
				if targetID == "" {
					summary.Skipped++
					continue
				}
				addToYT = append(addToYT, models.Track{ID: targetID, Title: item.SourceTrack.Title})
				newMappings = append(newMappings, models.TrackMapping{
					SpotifyTrackID: item.SourceTrack.ID,
					YTMusicVideoID: targetID,
					Title:          item.SourceTrack.Title,
					Artist:         PrimaryArtist(item.SourceTrack),
					DurationMS:     item.SourceTrack.DurationMS,
					ISRC:           item.SourceTrack.ISRC,
					Confidence:     item.Confidence,
					Source:         mappingSource(item.Resolution),
				})
				summary.AddedToYTMusic++
			} else if item.TargetPlatform == models.PlatformSpotify {
				targetID := pickTargetID(item)
				if targetID == "" {
					summary.Skipped++
					continue
				}
				addToSP = append(addToSP, models.Track{ID: targetID, Title: item.SourceTrack.Title})
				newMappings = append(newMappings, models.TrackMapping{
					SpotifyTrackID: targetID,
					YTMusicVideoID: item.SourceTrack.ID,
					Title:          item.SourceTrack.Title,
					Artist:         PrimaryArtist(item.SourceTrack),
					DurationMS:     item.SourceTrack.DurationMS,
					ISRC:           item.SourceTrack.ISRC,
					Confidence:     item.Confidence,
					Source:         mappingSource(item.Resolution),
				})
				summary.AddedToSpotify++
			}
		case models.ActionAddToSpotify:
			targetID := pickTargetID(item)
			if targetID == "" {
				summary.Skipped++
				continue
			}
			addToSP = append(addToSP, models.Track{ID: targetID, Title: item.SourceTrack.Title})
			newMappings = append(newMappings, models.TrackMapping{
				SpotifyTrackID: targetID,
				YTMusicVideoID: item.SourceTrack.ID,
				Title:          item.SourceTrack.Title,
				Artist:         PrimaryArtist(item.SourceTrack),
				DurationMS:     item.SourceTrack.DurationMS,
				ISRC:           item.SourceTrack.ISRC,
				Confidence:     item.Confidence,
				Source:         mappingSource(item.Resolution),
			})
			summary.AddedToSpotify++
		case models.ActionRemoveFromSpotify:
			rmFromSP = append(rmFromSP, item.SourceTrack)
			summary.RemovedFromSpotify++
		case models.ActionRemoveFromYTMusic:
			rmFromYT = append(rmFromYT, item.SourceTrack)
			summary.RemovedFromYTMusic++
		}
	}

	totalSteps := len(addToSP) + len(rmFromSP) + len(addToYT) + len(rmFromYT)
	doneSteps := 0
	var applyErr error

	// Create deferred target playlist only once the user confirms Apply Sync.
	if (len(addToSP) > 0 || len(rmFromSP) > 0) && link.SpotifyPlaylistID == "" {
		_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, doneSteps, totalSteps, "Creating target Spotify playlist and copying cover")
		created, err := sp.CreatePlaylist(ctx, link.Name, "Public playlist mirror from YouTube Music", false)
		if err != nil {
			applyErr = err
			summary.Failed += len(addToSP)
		} else {
			link.SpotifyPlaylistID = created.ID
			_, _ = s.store.UpdateLink(ctx, link)
			if srcDetail, err := yt.GetPublicPlaylist(ctx, link.YTMusicPlaylistID); err == nil && srcDetail.CoverURL != "" {
				if img, ct, err := downloadCoverImage(ctx, srcDetail.CoverURL); err == nil {
					if err := sp.UploadCover(ctx, created.ID, img, ct); err != nil {
						log.Printf("cover transfer to spotify skipped: %v", err)
					} else {
						link.SyncedCoverURL = srcDetail.CoverURL
						_ = s.store.UpdateLinkSyncedCover(ctx, link.ID, srcDetail.CoverURL)
					}
				}
			}
		}
	}
	if (len(addToYT) > 0 || len(rmFromYT) > 0) && link.YTMusicPlaylistID == "" {
		_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, doneSteps, totalSteps, "Creating target YouTube Music playlist and copying cover")
		created, err := yt.CreatePlaylist(ctx, link.Name, "Public playlist mirror from Spotify", false)
		if err != nil {
			applyErr = err
			summary.Failed += len(addToYT)
		} else {
			link.YTMusicPlaylistID = created.ID
			_, _ = s.store.UpdateLink(ctx, link)
			if srcDetail, err := sp.GetPlaylist(ctx, link.SpotifyPlaylistID); err == nil && srcDetail.CoverURL != "" {
				if img, ct, err := downloadCoverImage(ctx, srcDetail.CoverURL); err == nil {
					if err := yt.UploadCover(ctx, created.ID, img, ct); err != nil {
						log.Printf("cover transfer to youtube skipped: %v", err)
					} else {
						link.SyncedCoverURL = srcDetail.CoverURL
						_ = s.store.UpdateLinkSyncedCover(ctx, link.ID, srcDetail.CoverURL)
					}
				}
			}
		}
	}

	if applyErr == nil && len(addToSP) > 0 {
		_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, doneSteps, totalSteps, fmt.Sprintf("Adding %d tracks to Spotify", len(addToSP)))
		if err := sp.AddTracks(ctx, link.SpotifyPlaylistID, addToSP); err != nil {
			applyErr = err
			summary.Failed += len(addToSP)
		} else {
			doneSteps += len(addToSP)
		}
	}
	if applyErr == nil && len(rmFromSP) > 0 {
		_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, doneSteps, totalSteps, fmt.Sprintf("Removing %d tracks from Spotify", len(rmFromSP)))
		if err := sp.RemoveTracks(ctx, link.SpotifyPlaylistID, rmFromSP); err != nil {
			applyErr = err
			summary.Failed += len(rmFromSP)
		} else {
			doneSteps += len(rmFromSP)
		}
	}
	if applyErr == nil && len(addToYT) > 0 {
		base := doneSteps
		err := yt.AddTracksWithProgress(ctx, link.YTMusicPlaylistID, addToYT, func(done, _ int, track models.Track) {
			_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, base+done, totalSteps, fmt.Sprintf("Adding to YT Music (%d/%d): %s", done, len(addToYT), track.Title))
		})
		if err != nil {
			applyErr = err
			summary.Failed += len(addToYT)
		} else {
			doneSteps += len(addToYT)
		}
	}
	if applyErr == nil && len(rmFromYT) > 0 {
		_ = s.store.UpdateSyncRunProgress(ctx, run.ID, models.RunStatusApplying, doneSteps, totalSteps, fmt.Sprintf("Removing %d tracks from YT Music", len(rmFromYT)))
		if err := yt.RemoveTracks(ctx, link.YTMusicPlaylistID, rmFromYT); err != nil {
			applyErr = err
			summary.Failed += len(rmFromYT)
		}
	}

	for _, m := range newMappings {
		_ = s.store.UpsertTrackMapping(ctx, userID, m)
	}

	status := models.RunStatusApplied
	errMsg := ""
	if applyErr != nil {
		status = models.RunStatusFailed
		errMsg = applyErr.Error()
	} else {
		if err := s.rebuildSnapshot(ctx, userID, link, sp, yt); err == nil {
			_ = s.store.MarkLinkSynced(ctx, link.ID)
		}
	}
	_ = s.store.UpdateSyncRunResultWithError(ctx, run.ID, status, summary, run.Items, errMsg)
}

func (s *SyncService) rebuildSnapshot(ctx context.Context, userID string, link models.PlaylistLink, sp *providers.SpotifyProvider, yt *providers.HybridYTMusicProvider) error {
	spDetail, err := sp.GetPlaylist(ctx, link.SpotifyPlaylistID)
	if err != nil {
		return err
	}
	var ytDetail models.PlaylistDetail
	if isPublicYTMusicMirrorSource(link) {
		ytDetail, err = yt.GetPublicPlaylist(ctx, link.YTMusicPlaylistID)
	} else {
		ytDetail, err = yt.GetPlaylist(ctx, link.YTMusicPlaylistID)
	}
	if err != nil {
		return err
	}
	mappings, err := s.store.ListTrackMappings(ctx, userID)
	if err != nil {
		return err
	}
	spToYT := make(map[string]string, len(mappings))
	for _, m := range mappings {
		spToYT[m.SpotifyTrackID] = m.YTMusicVideoID
	}
	// Pair one-to-one: each YT Music track backs at most one Spotify track, so duplicate
	// songs (same title on two albums) each get their own counterpart.
	pairs := PairTracks(spDetail.Tracks, ytDetail.Tracks, spToYT)
	entries := make([]models.SnapshotEntry, 0, len(spDetail.Tracks))
	for i, spT := range spDetail.Tracks {
		if pairs[i] < 0 {
			continue
		}
		ytT := ytDetail.Tracks[pairs[i]]
		entries = append(entries, models.SnapshotEntry{
			CanonicalKey:   CanonicalKey(spT),
			SpotifyTrackID: spT.ID,
			YTMusicVideoID: ytT.ID,
			Title:          spT.Title,
			Artist:         PrimaryArtist(spT),
			DurationMS:     spT.DurationMS,
		})
	}
	return s.store.SaveSnapshot(ctx, link.ID, entries)
}

func pickTargetID(item *models.SyncRunItem) string {
	if item.SelectedTargetID != "" {
		return item.SelectedTargetID
	}
	if item.Resolution == models.ResolutionAuto && item.MatchedTrack != nil {
		return item.MatchedTrack.ID
	}
	return ""
}

func mappingSource(resolution string) string {
	if resolution == models.ResolutionSelected {
		return "manual"
	}
	return "auto"
}

func downloadCoverImage(ctx context.Context, imageURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, "", err
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download cover returned %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil {
		return nil, "", err
	}
	jpg, err := toCoverJPEG(data)
	if err != nil {
		return nil, "", err
	}
	return jpg, "image/jpeg", nil
}
