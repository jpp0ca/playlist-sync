ALTER TABLE sync_runs
    DROP CONSTRAINT IF EXISTS sync_runs_status_check;

ALTER TABLE sync_runs
    ADD CONSTRAINT sync_runs_status_check
    CHECK (status IN (
        'preview_queued',
        'preview_running',
        'preview',
        'apply_queued',
        'applying',
        'applied',
        'failed'
    ));

ALTER TABLE sync_runs
    ADD COLUMN IF NOT EXISTS progress_current INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS progress_total INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS progress_message TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS error_message TEXT NOT NULL DEFAULT '';
