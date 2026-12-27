package models

import "time"

const DefaultUserID = "00000000-0000-0000-0000-000000000001"

const (
	PlatformSpotify = "spotify"
	PlatformYTMusic = "ytmusic"
)

const (
	DirectionSpotifyToYTMusic = "spotify_to_ytmusic"
	DirectionYTMusicToSpotify = "ytmusic_to_spotify"
	DirectionTwoWay           = "two_way"
)

const (
	DeletionModeAdditive = "additive_only"
	DeletionModeMirror   = "mirror_deletions"
)

const (
	ActionAddToSpotify      = "add_to_spotify"
	ActionRemoveFromSpotify = "remove_from_spotify"
	ActionAddToYTMusic      = "add_to_ytmusic"
	ActionRemoveFromYTMusic = "remove_from_ytmusic"
	ActionConflict          = "conflict"
	ActionUnmatched         = "unmatched"
	ActionSkip              = "skip"
)

const (
	ResolutionAuto        = "auto"
	ResolutionPending     = "pending"
	ResolutionSelected    = "selected"
	ResolutionSkipped     = "skipped"
	ResolutionKeepSpotify = "keep_spotify"
	ResolutionKeepYTMusic = "keep_ytmusic"
	ResolutionDeleteBoth  = "delete_both"
)

type Track struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	Album      string   `json:"album,omitempty"`
	DurationMS int      `json:"duration_ms"`
	ISRC       string   `json:"isrc,omitempty"`
	SetVideoID string   `json:"set_video_id,omitempty"`
	URL        string   `json:"url,omitempty"`
}

type Playlist struct {
	ID          string `json:"id"`
	Platform    string `json:"platform"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	TrackCount  int    `json:"track_count"`
	IsPublic    bool   `json:"is_public"`
	IsOwned     bool   `json:"is_owned"`
	URL         string `json:"url,omitempty"`
}

type PlaylistDetail struct {
	ID          string  `json:"id"`
	Platform    string  `json:"platform"`
	Name        string  `json:"name"`
	Description string  `json:"description,omitempty"`
	IsPublic    bool    `json:"is_public"`
	IsOwned     bool    `json:"is_owned"`
	URL         string  `json:"url,omitempty"`
	CoverURL    string  `json:"cover_url,omitempty"`
	Tracks      []Track `json:"tracks"`
}

type CredentialStatus struct {
	Platform    string     `json:"platform"`
	Connected   bool       `json:"connected"`
	AccountID   string     `json:"account_id,omitempty"`
	DisplayName string     `json:"display_name,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
}

type StoredCredential struct {
	UserID           string
	Platform         string
	EncryptedPayload []byte
	AccountID        string
	DisplayName      string
	ExpiresAt        *time.Time
	UpdatedAt        time.Time
}

type PlaylistLink struct {
	ID                string     `json:"id"`
	UserID            string     `json:"user_id"`
	Name              string     `json:"name"`
	SpotifyPlaylistID string     `json:"spotify_playlist_id"`
	YTMusicPlaylistID string     `json:"ytmusic_playlist_id"`
	Direction         string     `json:"direction"`
	DeletionMode      string     `json:"deletion_mode"`
	IsPublicMirror    bool       `json:"is_public_mirror"`
	SourcePlatform    *string    `json:"source_platform,omitempty"`
	KeepUpdating      bool       `json:"keep_updating"`
	SyncedCoverURL    string     `json:"synced_cover_url,omitempty"`
	LastSyncedAt      *time.Time `json:"last_synced_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type TrackMapping struct {
	SpotifyTrackID string  `json:"spotify_track_id"`
	YTMusicVideoID string  `json:"ytmusic_video_id"`
	Title          string  `json:"title"`
	Artist         string  `json:"artist"`
	DurationMS     int     `json:"duration_ms"`
	ISRC           string  `json:"isrc,omitempty"`
	Confidence     float64 `json:"confidence"`
	Source         string  `json:"source"`
}

type SnapshotEntry struct {
	CanonicalKey   string `json:"canonical_key"`
	SpotifyTrackID string `json:"spotify_track_id"`
	YTMusicVideoID string `json:"ytmusic_video_id"`
	Title          string `json:"title"`
	Artist         string `json:"artist"`
	DurationMS     int    `json:"duration_ms"`
}

type SyncRunSummary struct {
	AddedToSpotify     int `json:"added_to_spotify"`
	RemovedFromSpotify int `json:"removed_from_spotify"`
	AddedToYTMusic     int `json:"added_to_ytmusic"`
	RemovedFromYTMusic int `json:"removed_from_ytmusic"`
	Conflicts          int `json:"conflicts"`
	Unmatched          int `json:"unmatched"`
	Skipped            int `json:"skipped"`
	Failed             int `json:"failed"`
}

const (
	RunStatusPreviewQueued  = "preview_queued"
	RunStatusPreviewRunning = "preview_running"
	RunStatusPreview        = "preview"
	RunStatusApplyQueued    = "apply_queued"
	RunStatusApplying       = "applying"
	RunStatusApplied        = "applied"
	RunStatusFailed         = "failed"
)

type SyncRun struct {
	ID              string         `json:"id"`
	UserID          string         `json:"user_id"`
	LinkID          string         `json:"link_id"`
	Status          string         `json:"status"`
	ProgressCurrent int            `json:"progress_current"`
	ProgressTotal   int            `json:"progress_total"`
	ProgressMessage string         `json:"progress_message,omitempty"`
	ErrorMessage    string         `json:"error_message,omitempty"`
	Summary         SyncRunSummary `json:"summary"`
	CreatedAt       time.Time      `json:"created_at"`
	AppliedAt       *time.Time     `json:"applied_at,omitempty"`
	Items           []SyncRunItem  `json:"items,omitempty"`
}

type SyncRunItem struct {
	ID               string  `json:"id"`
	RunID            string  `json:"run_id"`
	Action           string  `json:"action"`
	SourcePlatform   string  `json:"source_platform"`
	TargetPlatform   string  `json:"target_platform"`
	SourceTrack      Track   `json:"source_track"`
	MatchedTrack     *Track  `json:"matched_track,omitempty"`
	Candidates       []Track `json:"candidates"`
	Confidence       float64 `json:"confidence"`
	Resolution       string  `json:"resolution"`
	SelectedTargetID string  `json:"selected_target_id,omitempty"`
	ErrorMessage     string  `json:"error_message,omitempty"`
}

// Request DTOs

const (
	RepairStatusRunning = "running"
	RepairStatusDone    = "done"
	RepairStatusFailed  = "failed"
)

// RepairStatus reports progress of a background job that re-copies the cover and
// reorders the target playlist to match the source playlist of a link.
type RepairStatus struct {
	LinkID          string     `json:"link_id"`
	SourcePlatform  string     `json:"source_platform"`
	Status          string     `json:"status" enums:"running,done,failed"`
	ProgressCurrent int        `json:"progress_current"`
	ProgressTotal   int        `json:"progress_total"`
	Message         string     `json:"message,omitempty"`
	Error           string     `json:"error,omitempty"`
	CoverUpdated    bool       `json:"cover_updated"`
	CoverError      string     `json:"cover_error,omitempty"`
	TracksMoved     int        `json:"tracks_moved"`
	CoverSkipped    bool       `json:"cover_skipped"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}

// YouTubeQuotaStatus reports estimated YouTube Data API v3 units consumed today (Pacific Time).
type YouTubeQuotaStatus struct {
	Day        string    `json:"day"`
	UnitsUsed  int       `json:"units_used"`
	DailyLimit int       `json:"daily_limit"`
	Remaining  int       `json:"remaining"`
	ResetsAt   time.Time `json:"resets_at"`
}

type CreateLinkRequest struct {
	Name              string `json:"name"`
	SpotifyPlaylistID string `json:"spotify_playlist_id"`
	YTMusicPlaylistID string `json:"ytmusic_playlist_id"`
	Direction         string `json:"direction" binding:"required"`
	DeletionMode      string `json:"deletion_mode"`
	CreateOnPlatform  string `json:"create_on_platform"`
}

type MirrorPublicPlaylistRequest struct {
	SourcePlatform string `json:"source_platform" binding:"required"`
	SourcePlaylist string `json:"source_playlist" binding:"required"`
	TargetName     string `json:"target_name"`
}

type UpdateLinkRequest struct {
	Name         *string `json:"name"`
	Direction    *string `json:"direction"`
	DeletionMode *string `json:"deletion_mode"`
	KeepUpdating *bool   `json:"keep_updating"`
}

type ItemResolutionInput struct {
	ItemID           string `json:"item_id" binding:"required"`
	Resolution       string `json:"resolution" binding:"required"`
	SelectedTargetID string `json:"selected_target_id"`
}

type ApplySyncRequest struct {
	Resolutions []ItemResolutionInput `json:"resolutions"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
