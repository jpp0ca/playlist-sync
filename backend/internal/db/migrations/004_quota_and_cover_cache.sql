ALTER TABLE playlist_links
    ADD COLUMN IF NOT EXISTS synced_cover_url TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS youtube_quota_usage (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day DATE NOT NULL,
    units_used INT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, day)
);
