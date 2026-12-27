export type Platform = 'spotify' | 'ytmusic';
export type SyncDirection = 'spotify_to_ytmusic' | 'ytmusic_to_spotify' | 'two_way';
export type DeletionMode = 'additive_only' | 'mirror_deletions';

export interface CredentialStatus {
  platform: Platform;
  connected: boolean;
  account_id?: string;
  display_name?: string;
  expires_at?: string;
  updated_at?: string;
}

export interface Track {
  id: string;
  title: string;
  artists: string[];
  album?: string;
  duration_ms: number;
  isrc?: string;
  set_video_id?: string;
  url?: string;
}

export interface Playlist {
  id: string;
  platform: Platform;
  name: string;
  description?: string;
  track_count: number;
  is_public: boolean;
  is_owned: boolean;
  url?: string;
}

export interface PlaylistLink {
  id: string;
  user_id: string;
  name: string;
  spotify_playlist_id: string;
  ytmusic_playlist_id: string;
  direction: SyncDirection;
  deletion_mode: DeletionMode;
  is_public_mirror: boolean;
  source_platform?: Platform;
  keep_updating: boolean;
  synced_cover_url?: string;
  last_synced_at?: string;
  created_at: string;
  updated_at: string;
}

export interface SyncRunSummary {
  added_to_spotify: number;
  removed_from_spotify: number;
  added_to_ytmusic: number;
  removed_from_ytmusic: number;
  conflicts: number;
  unmatched: number;
  skipped: number;
  failed: number;
}

export interface SyncRunItem {
  id: string;
  run_id: string;
  action:
    | 'add_to_spotify'
    | 'remove_from_spotify'
    | 'add_to_ytmusic'
    | 'remove_from_ytmusic'
    | 'conflict'
    | 'unmatched'
    | 'skip';
  source_platform: Platform;
  target_platform: Platform;
  source_track: Track;
  matched_track?: Track;
  candidates: Track[];
  confidence: number;
  resolution:
    | 'auto'
    | 'pending'
    | 'selected'
    | 'skipped'
    | 'keep_spotify'
    | 'keep_ytmusic'
    | 'delete_both';
  selected_target_id?: string;
  error_message?: string;
}

export type SyncRunStatus =
  | 'preview_queued'
  | 'preview_running'
  | 'preview'
  | 'apply_queued'
  | 'applying'
  | 'applied'
  | 'failed';

export interface SyncRun {
  id: string;
  user_id: string;
  link_id: string;
  status: SyncRunStatus;
  progress_current: number;
  progress_total: number;
  progress_message?: string;
  error_message?: string;
  summary: SyncRunSummary;
  created_at: string;
  applied_at?: string;
  items?: SyncRunItem[];
}

export interface ItemResolutionInput {
  item_id: string;
  resolution: string;
  selected_target_id?: string;
}

export interface RepairStatus {
  link_id: string;
  source_platform: Platform;
  status: 'running' | 'done' | 'failed';
  progress_current: number;
  progress_total: number;
  message?: string;
  error?: string;
  cover_updated: boolean;
  cover_skipped?: boolean;
  cover_error?: string;
  tracks_moved: number;
  started_at: string;
  finished_at?: string;
}

export interface YouTubeQuotaStatus {
  day: string;
  units_used: number;
  daily_limit: number;
  remaining: number;
  resets_at: string;
}
