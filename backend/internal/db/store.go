package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"playlist-sync/internal/crypto"
	"playlist-sync/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	pool   *pgxpool.Pool
	cipher *crypto.Cipher
}

func NewStore(pool *pgxpool.Pool, cipher *crypto.Cipher) *Store {
	return &Store{pool: pool, cipher: cipher}
}

func (s *Store) UpsertCredential(ctx context.Context, userID, platform string, payload any, accountID, displayName string, expiresAt *time.Time) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal credential payload: %w", err)
	}
	encrypted, err := s.cipher.Encrypt(raw)
	if err != nil {
		return fmt.Errorf("encrypt credential payload: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO platform_credentials (user_id, platform, encrypted_payload, account_id, display_name, expires_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (user_id, platform) DO UPDATE SET
			encrypted_payload = EXCLUDED.encrypted_payload,
			account_id = EXCLUDED.account_id,
			display_name = EXCLUDED.display_name,
			expires_at = EXCLUDED.expires_at,
			updated_at = NOW()
	`, userID, platform, encrypted, accountID, displayName, expiresAt)
	return err
}

func (s *Store) GetCredential(ctx context.Context, userID, platform string, out any) (models.StoredCredential, error) {
	var cred models.StoredCredential
	err := s.pool.QueryRow(ctx, `
		SELECT user_id, platform, encrypted_payload, account_id, display_name, expires_at, updated_at
		FROM platform_credentials
		WHERE user_id = $1 AND platform = $2
	`, userID, platform).Scan(
		&cred.UserID,
		&cred.Platform,
		&cred.EncryptedPayload,
		&cred.AccountID,
		&cred.DisplayName,
		&cred.ExpiresAt,
		&cred.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return cred, ErrNotFound
	}
	if err != nil {
		return cred, err
	}
	decrypted, err := s.cipher.Decrypt(cred.EncryptedPayload)
	if err != nil {
		return cred, fmt.Errorf("decrypt credential payload: %w", err)
	}
	if out != nil {
		if err := json.Unmarshal(decrypted, out); err != nil {
			return cred, fmt.Errorf("unmarshal credential payload: %w", err)
		}
	}
	return cred, nil
}

func (s *Store) DeleteCredential(ctx context.Context, userID, platform string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM platform_credentials WHERE user_id = $1 AND platform = $2`, userID, platform)
	return err
}

func (s *Store) ListCredentialStatuses(ctx context.Context, userID string) ([]models.CredentialStatus, error) {
	statusByPlatform := map[string]models.CredentialStatus{
		models.PlatformSpotify: {Platform: models.PlatformSpotify, Connected: false},
		models.PlatformYTMusic: {Platform: models.PlatformYTMusic, Connected: false},
	}

	rows, err := s.pool.Query(ctx, `
		SELECT platform, account_id, display_name, expires_at, updated_at
		FROM platform_credentials
		WHERE user_id = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var st models.CredentialStatus
		var updatedAt time.Time
		if err := rows.Scan(&st.Platform, &st.AccountID, &st.DisplayName, &st.ExpiresAt, &updatedAt); err != nil {
			return nil, err
		}
		st.Connected = true
		st.UpdatedAt = &updatedAt
		statusByPlatform[st.Platform] = st
	}

	return []models.CredentialStatus{
		statusByPlatform[models.PlatformSpotify],
		statusByPlatform[models.PlatformYTMusic],
	}, rows.Err()
}

func (s *Store) CreateLink(ctx context.Context, link models.PlaylistLink) (models.PlaylistLink, error) {
	err := s.pool.QueryRow(ctx, `
		INSERT INTO playlist_links (
			user_id, name, spotify_playlist_id, ytmusic_playlist_id,
			direction, deletion_mode, is_public_mirror, source_platform, keep_updating
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, user_id, name, spotify_playlist_id, ytmusic_playlist_id,
			direction, deletion_mode, is_public_mirror, source_platform, keep_updating,
			synced_cover_url, last_synced_at, created_at, updated_at
	`,
		link.UserID, link.Name, link.SpotifyPlaylistID, link.YTMusicPlaylistID,
		link.Direction, link.DeletionMode, link.IsPublicMirror, link.SourcePlatform, link.KeepUpdating,
	).Scan(
		&link.ID, &link.UserID, &link.Name, &link.SpotifyPlaylistID, &link.YTMusicPlaylistID,
		&link.Direction, &link.DeletionMode, &link.IsPublicMirror, &link.SourcePlatform, &link.KeepUpdating,
		&link.SyncedCoverURL, &link.LastSyncedAt, &link.CreatedAt, &link.UpdatedAt,
	)
	return link, err
}

func (s *Store) ListLinks(ctx context.Context, userID string) ([]models.PlaylistLink, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, name, spotify_playlist_id, ytmusic_playlist_id,
			direction, deletion_mode, is_public_mirror, source_platform, keep_updating,
			synced_cover_url, last_synced_at, created_at, updated_at
		FROM playlist_links
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	links := make([]models.PlaylistLink, 0)
	for rows.Next() {
		var l models.PlaylistLink
		if err := rows.Scan(
			&l.ID, &l.UserID, &l.Name, &l.SpotifyPlaylistID, &l.YTMusicPlaylistID,
			&l.Direction, &l.DeletionMode, &l.IsPublicMirror, &l.SourcePlatform, &l.KeepUpdating,
			&l.SyncedCoverURL, &l.LastSyncedAt, &l.CreatedAt, &l.UpdatedAt,
		); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	return links, rows.Err()
}

func (s *Store) GetLink(ctx context.Context, userID, linkID string) (models.PlaylistLink, error) {
	var l models.PlaylistLink
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, name, spotify_playlist_id, ytmusic_playlist_id,
			direction, deletion_mode, is_public_mirror, source_platform, keep_updating,
			synced_cover_url, last_synced_at, created_at, updated_at
		FROM playlist_links
		WHERE user_id = $1 AND id = $2
	`, userID, linkID).Scan(
		&l.ID, &l.UserID, &l.Name, &l.SpotifyPlaylistID, &l.YTMusicPlaylistID,
		&l.Direction, &l.DeletionMode, &l.IsPublicMirror, &l.SourcePlatform, &l.KeepUpdating,
		&l.SyncedCoverURL, &l.LastSyncedAt, &l.CreatedAt, &l.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

func (s *Store) UpdateLink(ctx context.Context, link models.PlaylistLink) (models.PlaylistLink, error) {
	err := s.pool.QueryRow(ctx, `
		UPDATE playlist_links
		SET name = $3, spotify_playlist_id = $4, ytmusic_playlist_id = $5,
			direction = $6, deletion_mode = $7, keep_updating = $8, updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		RETURNING id, user_id, name, spotify_playlist_id, ytmusic_playlist_id,
			direction, deletion_mode, is_public_mirror, source_platform, keep_updating,
			synced_cover_url, last_synced_at, created_at, updated_at
	`, link.UserID, link.ID, link.Name, link.SpotifyPlaylistID, link.YTMusicPlaylistID, link.Direction, link.DeletionMode, link.KeepUpdating).Scan(
		&link.ID, &link.UserID, &link.Name, &link.SpotifyPlaylistID, &link.YTMusicPlaylistID,
		&link.Direction, &link.DeletionMode, &link.IsPublicMirror, &link.SourcePlatform, &link.KeepUpdating,
		&link.SyncedCoverURL, &link.LastSyncedAt, &link.CreatedAt, &link.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return link, ErrNotFound
	}
	return link, err
}

func (s *Store) DeleteLink(ctx context.Context, userID, linkID string) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM playlist_links WHERE user_id = $1 AND id = $2`, userID, linkID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarkLinkSynced(ctx context.Context, linkID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE playlist_links SET last_synced_at = NOW(), updated_at = NOW() WHERE id = $1`, linkID)
	return err
}

func (s *Store) UpdateLinkSyncedCover(ctx context.Context, linkID, coverURL string) error {
	_, err := s.pool.Exec(ctx, `UPDATE playlist_links SET synced_cover_url = $2, updated_at = NOW() WHERE id = $1`, linkID, coverURL)
	return err
}

func (s *Store) IncrementYouTubeQuota(ctx context.Context, userID, day string, units int) error {
	if units <= 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO youtube_quota_usage (user_id, day, units_used, updated_at)
		VALUES ($1, $2::date, $3, NOW())
		ON CONFLICT (user_id, day) DO UPDATE SET
			units_used = youtube_quota_usage.units_used + EXCLUDED.units_used,
			updated_at = NOW()
	`, userID, day, units)
	return err
}

func (s *Store) GetYouTubeQuota(ctx context.Context, userID, day string) (int, error) {
	var used int
	err := s.pool.QueryRow(ctx, `
		SELECT units_used FROM youtube_quota_usage WHERE user_id = $1 AND day = $2::date
	`, userID, day).Scan(&used)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return used, err
}

func (s *Store) GetSnapshot(ctx context.Context, linkID string) ([]models.SnapshotEntry, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT entries FROM sync_snapshots WHERE link_id = $1`, linkID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return []models.SnapshotEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []models.SnapshotEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *Store) SaveSnapshot(ctx context.Context, linkID string, entries []models.SnapshotEntry) error {
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO sync_snapshots (link_id, entries, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (link_id) DO UPDATE SET entries = EXCLUDED.entries, updated_at = NOW()
	`, linkID, raw)
	return err
}

func (s *Store) ListTrackMappings(ctx context.Context, userID string) ([]models.TrackMapping, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT spotify_track_id, ytmusic_video_id, title, artist, duration_ms, isrc, confidence, source
		FROM track_mappings
		WHERE user_id = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.TrackMapping, 0)
	for rows.Next() {
		var m models.TrackMapping
		if err := rows.Scan(&m.SpotifyTrackID, &m.YTMusicVideoID, &m.Title, &m.Artist, &m.DurationMS, &m.ISRC, &m.Confidence, &m.Source); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) UpsertTrackMapping(ctx context.Context, userID string, m models.TrackMapping) error {
	if m.SpotifyTrackID == "" || m.YTMusicVideoID == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO track_mappings (user_id, spotify_track_id, ytmusic_video_id, title, artist, duration_ms, isrc, confidence, source)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (user_id, spotify_track_id, ytmusic_video_id) DO UPDATE SET
			title = EXCLUDED.title,
			artist = EXCLUDED.artist,
			duration_ms = EXCLUDED.duration_ms,
			isrc = CASE WHEN EXCLUDED.isrc <> '' THEN EXCLUDED.isrc ELSE track_mappings.isrc END,
			confidence = EXCLUDED.confidence,
			source = EXCLUDED.source
	`, userID, m.SpotifyTrackID, m.YTMusicVideoID, m.Title, m.Artist, m.DurationMS, m.ISRC, m.Confidence, m.Source)
	return err
}

func (s *Store) CreateSyncRun(ctx context.Context, userID, linkID, status string, summary models.SyncRunSummary, items []models.SyncRunItem) (models.SyncRun, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return models.SyncRun{}, err
	}
	defer tx.Rollback(ctx)

	summaryBytes, err := json.Marshal(summary)
	if err != nil {
		return models.SyncRun{}, err
	}

	var run models.SyncRun
	err = tx.QueryRow(ctx, `
		INSERT INTO sync_runs (user_id, link_id, status, summary)
		VALUES ($1, $2, $3, $4)
		RETURNING id, user_id, link_id, status, progress_current, progress_total, progress_message, error_message, created_at, applied_at
	`, userID, linkID, status, summaryBytes).Scan(
		&run.ID, &run.UserID, &run.LinkID, &run.Status,
		&run.ProgressCurrent, &run.ProgressTotal, &run.ProgressMessage, &run.ErrorMessage,
		&run.CreatedAt, &run.AppliedAt,
	)
	if err != nil {
		return models.SyncRun{}, err
	}
	run.Summary = summary
	run.Items = make([]models.SyncRunItem, 0, len(items))

	for idx, item := range items {
		srcJSON, _ := json.Marshal(item.SourceTrack)
		var matchedJSON []byte
		if item.MatchedTrack != nil {
			matchedJSON, _ = json.Marshal(item.MatchedTrack)
		}
		if item.Candidates == nil {
			item.Candidates = []models.Track{}
		}
		candJSON, _ := json.Marshal(item.Candidates)

		err = tx.QueryRow(ctx, `
			INSERT INTO sync_run_items (
				run_id, action, source_platform, target_platform,
				source_track, matched_track, candidates, confidence,
				resolution, selected_target_id, error_message, position
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			RETURNING id
		`,
			run.ID, item.Action, item.SourcePlatform, item.TargetPlatform,
			srcJSON, matchedJSON, candJSON, item.Confidence,
			item.Resolution, item.SelectedTargetID, item.ErrorMessage, idx,
		).Scan(&item.ID)
		if err != nil {
			return models.SyncRun{}, err
		}
		item.RunID = run.ID
		run.Items = append(run.Items, item)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.SyncRun{}, err
	}
	return run, nil
}

func (s *Store) GetSyncRun(ctx context.Context, userID, runID string) (models.SyncRun, error) {
	var run models.SyncRun
	var summaryBytes []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, link_id, status, progress_current, progress_total, progress_message, error_message, summary, created_at, applied_at
		FROM sync_runs
		WHERE user_id = $1 AND id = $2
	`, userID, runID).Scan(
		&run.ID, &run.UserID, &run.LinkID, &run.Status,
		&run.ProgressCurrent, &run.ProgressTotal, &run.ProgressMessage, &run.ErrorMessage,
		&summaryBytes, &run.CreatedAt, &run.AppliedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return run, ErrNotFound
	}
	if err != nil {
		return run, err
	}
	_ = json.Unmarshal(summaryBytes, &run.Summary)

	rows, err := s.pool.Query(ctx, `
		SELECT id, run_id, action, source_platform, target_platform,
			source_track, matched_track, candidates, confidence,
			resolution, selected_target_id, error_message
		FROM sync_run_items
		WHERE run_id = $1
		ORDER BY position ASC, id ASC
	`, run.ID)
	if err != nil {
		return run, err
	}
	defer rows.Close()

	run.Items = make([]models.SyncRunItem, 0)
	for rows.Next() {
		var item models.SyncRunItem
		var srcJSON, matchedJSON, candJSON []byte
		if err := rows.Scan(
			&item.ID, &item.RunID, &item.Action, &item.SourcePlatform, &item.TargetPlatform,
			&srcJSON, &matchedJSON, &candJSON, &item.Confidence,
			&item.Resolution, &item.SelectedTargetID, &item.ErrorMessage,
		); err != nil {
			return run, err
		}
		_ = json.Unmarshal(srcJSON, &item.SourceTrack)
		if len(matchedJSON) > 0 {
			var matched models.Track
			if err := json.Unmarshal(matchedJSON, &matched); err == nil {
				item.MatchedTrack = &matched
			}
		}
		_ = json.Unmarshal(candJSON, &item.Candidates)
		if item.Candidates == nil {
			item.Candidates = []models.Track{}
		}
		run.Items = append(run.Items, item)
	}
	return run, rows.Err()
}

func (s *Store) ListSyncRuns(ctx context.Context, userID, linkID string) ([]models.SyncRun, error) {
	var rows pgx.Rows
	var err error
	if linkID != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, user_id, link_id, status, progress_current, progress_total, progress_message, error_message, summary, created_at, applied_at
			FROM sync_runs
			WHERE user_id = $1 AND link_id = $2
			ORDER BY created_at DESC
			LIMIT 50
		`, userID, linkID)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, user_id, link_id, status, progress_current, progress_total, progress_message, error_message, summary, created_at, applied_at
			FROM sync_runs
			WHERE user_id = $1
			ORDER BY created_at DESC
			LIMIT 50
		`, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runs := make([]models.SyncRun, 0)
	for rows.Next() {
		var r models.SyncRun
		var summaryBytes []byte
		if err := rows.Scan(
			&r.ID, &r.UserID, &r.LinkID, &r.Status,
			&r.ProgressCurrent, &r.ProgressTotal, &r.ProgressMessage, &r.ErrorMessage,
			&summaryBytes, &r.CreatedAt, &r.AppliedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(summaryBytes, &r.Summary)
		runs = append(runs, r)
	}
	return runs, rows.Err()
}

func (s *Store) UpdateSyncRunResult(ctx context.Context, runID, status string, summary models.SyncRunSummary, items []models.SyncRunItem) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	summaryBytes, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE sync_runs
		SET status = $2, summary = $3, applied_at = NOW()
		WHERE id = $1
	`, runID, status, summaryBytes)
	if err != nil {
		return err
	}

	for _, item := range items {
		_, err = tx.Exec(ctx, `
			UPDATE sync_run_items
			SET resolution = $2, selected_target_id = $3, error_message = $4
			WHERE id = $1
		`, item.ID, item.Resolution, item.SelectedTargetID, item.ErrorMessage)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (s *Store) UpdateSyncRunProgress(ctx context.Context, runID, status string, current, total int, message string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sync_runs
		SET status = $2, progress_current = $3, progress_total = $4, progress_message = $5
		WHERE id = $1
	`, runID, status, current, total, message)
	return err
}

func (s *Store) FailSyncRun(ctx context.Context, runID, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sync_runs
		SET status = $2, error_message = $3, progress_message = 'Failed'
		WHERE id = $1
	`, runID, models.RunStatusFailed, errMsg)
	return err
}

func (s *Store) FailStuckSyncRuns(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sync_runs
		SET status = $1, error_message = 'Interrupted by server restart', progress_message = 'Interrupted'
		WHERE status IN ($2, $3, $4, $5)
	`, models.RunStatusFailed, models.RunStatusPreviewQueued, models.RunStatusPreviewRunning, models.RunStatusApplyQueued, models.RunStatusApplying)
	return err
}

func (s *Store) CompletePreviewRun(ctx context.Context, runID string, summary models.SyncRunSummary, items []models.SyncRunItem) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	summaryBytes, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sync_run_items WHERE run_id = $1`, runID); err != nil {
		return err
	}
	for idx, item := range items {
		srcJSON, _ := json.Marshal(item.SourceTrack)
		var matchedJSON []byte
		if item.MatchedTrack != nil {
			matchedJSON, _ = json.Marshal(item.MatchedTrack)
		}
		if item.Candidates == nil {
			item.Candidates = []models.Track{}
		}
		candJSON, _ := json.Marshal(item.Candidates)

		if _, err := tx.Exec(ctx, `
			INSERT INTO sync_run_items (
				run_id, action, source_platform, target_platform,
				source_track, matched_track, candidates, confidence,
				resolution, selected_target_id, error_message, position
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		`,
			runID, item.Action, item.SourcePlatform, item.TargetPlatform,
			srcJSON, matchedJSON, candJSON, item.Confidence,
			item.Resolution, item.SelectedTargetID, item.ErrorMessage, idx,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sync_runs
		SET status = $2, summary = $3, progress_current = $4, progress_total = $4, progress_message = 'Preview ready', error_message = ''
		WHERE id = $1
	`, runID, models.RunStatusPreview, summaryBytes, len(items)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) SaveRunResolutions(ctx context.Context, items []models.SyncRunItem) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, item := range items {
		if _, err := tx.Exec(ctx, `
			UPDATE sync_run_items
			SET resolution = $2, selected_target_id = $3
			WHERE id = $1
		`, item.ID, item.Resolution, item.SelectedTargetID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateSyncRunResultWithError(ctx context.Context, runID, status string, summary models.SyncRunSummary, items []models.SyncRunItem, errMsg string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	summaryBytes, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	msg := "Sync complete"
	if status == models.RunStatusFailed {
		msg = "Failed"
	}
	if _, err := tx.Exec(ctx, `
		UPDATE sync_runs
		SET status = $2, summary = $3, error_message = $4, progress_message = $5, applied_at = NOW()
		WHERE id = $1
	`, runID, status, summaryBytes, errMsg, msg); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, `
			UPDATE sync_run_items
			SET resolution = $2, selected_target_id = $3, error_message = $4
			WHERE id = $1
		`, item.ID, item.Resolution, item.SelectedTargetID, item.ErrorMessage); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
