CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT UNIQUE NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO users (id, email, display_name)
VALUES ('00000000-0000-0000-0000-000000000001', 'local@playlist-sync.local', 'Local User')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS platform_credentials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform TEXT NOT NULL CHECK (platform IN ('spotify', 'ytmusic')),
    encrypted_payload BYTEA NOT NULL,
    account_id TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, platform)
);

CREATE TABLE IF NOT EXISTS playlist_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    spotify_playlist_id TEXT NOT NULL,
    ytmusic_playlist_id TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('spotify_to_ytmusic', 'ytmusic_to_spotify', 'two_way')),
    deletion_mode TEXT NOT NULL DEFAULT 'additive_only' CHECK (deletion_mode IN ('additive_only', 'mirror_deletions')),
    is_public_mirror BOOLEAN NOT NULL DEFAULT FALSE,
    source_platform TEXT CHECK (source_platform IN ('spotify', 'ytmusic')),
    keep_updating BOOLEAN NOT NULL DEFAULT TRUE,
    last_synced_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS track_mappings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    spotify_track_id TEXT NOT NULL,
    ytmusic_video_id TEXT NOT NULL,
    title TEXT NOT NULL,
    artist TEXT NOT NULL,
    duration_ms INT NOT NULL DEFAULT 0,
    isrc TEXT NOT NULL DEFAULT '',
    confidence DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    source TEXT NOT NULL DEFAULT 'auto' CHECK (source IN ('auto', 'manual')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, spotify_track_id, ytmusic_video_id)
);

CREATE INDEX IF NOT EXISTS idx_track_mappings_sp ON track_mappings (user_id, spotify_track_id);
CREATE INDEX IF NOT EXISTS idx_track_mappings_yt ON track_mappings (user_id, ytmusic_video_id);

CREATE TABLE IF NOT EXISTS sync_snapshots (
    link_id UUID PRIMARY KEY REFERENCES playlist_links(id) ON DELETE CASCADE,
    entries JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sync_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    link_id UUID NOT NULL REFERENCES playlist_links(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('preview', 'applied', 'failed')),
    summary JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    applied_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_sync_runs_link ON sync_runs (link_id, created_at DESC);

CREATE TABLE IF NOT EXISTS sync_run_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id UUID NOT NULL REFERENCES sync_runs(id) ON DELETE CASCADE,
    action TEXT NOT NULL CHECK (action IN ('add_to_spotify', 'remove_from_spotify', 'add_to_ytmusic', 'remove_from_ytmusic', 'conflict', 'unmatched', 'skip')),
    source_platform TEXT NOT NULL CHECK (source_platform IN ('spotify', 'ytmusic')),
    target_platform TEXT NOT NULL CHECK (target_platform IN ('spotify', 'ytmusic')),
    source_track JSONB NOT NULL,
    matched_track JSONB,
    candidates JSONB NOT NULL DEFAULT '[]'::jsonb,
    confidence DOUBLE PRECISION NOT NULL DEFAULT 0,
    resolution TEXT NOT NULL DEFAULT 'pending' CHECK (resolution IN ('auto', 'pending', 'selected', 'skipped', 'keep_spotify', 'keep_ytmusic', 'delete_both')),
    selected_target_id TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_sync_run_items_run ON sync_run_items (run_id);
