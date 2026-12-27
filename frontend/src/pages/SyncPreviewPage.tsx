import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import type {
  ItemResolutionInput,
  PlaylistLink,
  SyncRun,
  SyncRunItem,
  YouTubeQuotaStatus,
} from '../api/types';

function formatDuration(ms: number) {
  if (!ms || ms <= 0) return '--:--';
  const total = Math.floor(ms / 1000);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

function isPreviewActive(status?: string) {
  return status === 'preview_queued' || status === 'preview_running';
}

function isApplyActive(status?: string) {
  return status === 'apply_queued' || status === 'applying';
}

export default function SyncPreviewPage() {
  const { linkId, runId } = useParams();
  const navigate = useNavigate();
  const [link, setLink] = useState<PlaylistLink | null>(null);
  const [run, setRun] = useState<SyncRun | null>(null);
  const [quota, setQuota] = useState<YouTubeQuotaStatus | null>(null);
  const [resolutions, setResolutions] = useState<Record<string, ItemResolutionInput>>({});
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const startedKeyRef = useRef('');

  useEffect(() => {
    const key = runId ? `run:${runId}` : `link:${linkId ?? ''}`;
    if (startedKeyRef.current === key) return;
    startedKeyRef.current = key;

    const load = async () => {
      setLoading(true);
      setError('');
      try {
        api.getYouTubeQuota().then(setQuota).catch(() => {});
        if (runId) {
          const existing = await api.getSyncRun(runId);
          setRun(existing);
          const l = await api.getLink(existing.link_id);
          setLink(l);
        } else if (linkId) {
          const l = await api.getLink(linkId);
          setLink(l);
          const queued = await api.previewSync(linkId);
          setRun(queued);
          // Replace URL so refreshing or navigating back from History tracks the same live job.
          navigate(`/sync-runs/${queued.id}`, { replace: true });
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to start sync preview');
      } finally {
        setLoading(false);
      }
    };
    void load();
  }, [linkId, runId, navigate]);

  // Poll backend while a preview or apply background worker job is active.
  useEffect(() => {
    if (!run || (!isPreviewActive(run.status) && !isApplyActive(run.status))) {
      return;
    }
    const timer = window.setInterval(async () => {
      try {
        const refreshed = await api.getSyncRun(run.id);
        setRun(refreshed);
        if (refreshed.status === 'applied' && link) {
          setLink(await api.getLink(link.id));
        }
      } catch {
        // retry on next tick
      }
    }, 1500);
    return () => window.clearInterval(timer);
  }, [run, link]);

  const setChoice = (item: SyncRunItem, resolution: string, selectedTargetId?: string) => {
    setResolutions((prev) => ({
      ...prev,
      [item.id]: {
        item_id: item.id,
        resolution,
        selected_target_id: selectedTargetId ?? '',
      },
    }));
  };

  const apply = async () => {
    if (!run) return;
    setSubmitting(true);
    setError('');
    try {
      const queued = await api.applySync(run.id, Object.values(resolutions));
      setRun(queued);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to start apply sync');
    } finally {
      setSubmitting(false);
    }
  };

  const toggleKeepUpdating = async () => {
    if (!link) return;
    try {
      const updated = await api.updateLink(link.id, { keep_updating: !link.keep_updating });
      setLink(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update toggle');
    }
  };

  const previewing = isPreviewActive(run?.status);
  const applying = isApplyActive(run?.status);
  const pct =
    run && run.progress_total > 0
      ? Math.min(100, Math.round((run.progress_current / run.progress_total) * 100))
      : 10;

  if (loading || previewing) {
    return (
      <div className="max-w-xl mx-auto mt-10 rounded-xl border border-slate-800 bg-slate-900/70 p-6 space-y-5">
        <div className="flex items-start gap-4">
          <div className="h-9 w-9 shrink-0 rounded-full border-2 border-slate-700 border-t-sky-400 animate-spin" />
          <div className="space-y-1">
            <h1 className="text-lg font-semibold text-white">
              {link ? `Preparing preview: ${link.name}` : 'Preparing sync preview'}
            </h1>
            <p className="text-xs text-slate-300">
              {run?.progress_message || 'Starting background worker...'}
            </p>
          </div>
        </div>

        <div className="space-y-1.5">
          <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
            <div
              className="h-full rounded-full bg-sky-500 transition-all duration-500"
              style={{ width: `${pct}%` }}
            />
          </div>
          {run && run.progress_total > 0 && (
            <div className="flex justify-between text-xs text-slate-400 font-mono">
              <span>
                {run.progress_current} / {run.progress_total}
              </span>
              <span>{pct}%</span>
            </div>
          )}
        </div>

        <p className="text-xs text-slate-400 border-t border-slate-800 pt-4">
          This runs in the background. You can navigate to Dashboard or History, or close this tab and come back anytime.
        </p>
      </div>
    );
  }

  const items = run?.items ?? [];
  const estimatedYTCost =
    run && run.status === 'preview'
      ? (run.summary.added_to_ytmusic + run.summary.removed_from_ytmusic) * 50 +
        (link && !link.ytmusic_playlist_id && run.summary.added_to_ytmusic > 0 ? 100 : 0)
      : 0;
  const conflicts = items.filter((i) => i.action === 'conflict');
  const unmatched = items.filter((i) => i.action === 'unmatched');
  const autoOps = items.filter(
    (i) =>
      i.action === 'add_to_spotify' ||
      i.action === 'add_to_ytmusic' ||
      i.action === 'remove_from_spotify' ||
      i.action === 'remove_from_ytmusic'
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <Link to="/" className="text-xs text-slate-400 hover:text-white">
            Back to Dashboard
          </Link>
          <h1 className="text-2xl font-semibold text-white mt-1">
            {link ? `Sync: ${link.name}` : 'Sync Run'}
          </h1>
          {run && (
            <p className="text-sm text-slate-400 mt-1">
              Status: <span className="font-medium text-white uppercase">{run.status.replace(/_/g, ' ')}</span>
            </p>
          )}
        </div>

        {run && run.status === 'preview' && (
          <button
            onClick={() => void apply()}
            disabled={submitting}
            className="px-4 py-2 rounded bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 text-sm font-medium text-white"
          >
            {submitting ? 'Queuing...' : 'Apply Sync'}
          </button>
        )}
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {error}
        </div>
      )}

      {run?.status === 'failed' && run.error_message && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {run.error_message}
        </div>
      )}

      {quota && estimatedYTCost > quota.remaining && (
        <div className="rounded-md border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm text-amber-200">
          Estimated YouTube quota needed: ~{estimatedYTCost.toLocaleString()} units, remaining today:{' '}
          {quota.remaining.toLocaleString()} / {quota.daily_limit.toLocaleString()}. Resets at{' '}
          {new Date(quota.resets_at).toLocaleString()}.
        </div>
      )}

      {applying && run && (
        <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-4 space-y-3">
          <div className="flex items-center gap-3 text-sm text-emerald-100">
            <div className="h-4 w-4 shrink-0 rounded-full border-2 border-emerald-400/40 border-t-emerald-300 animate-spin" />
            <span>{run.progress_message || 'Applying sync changes in background...'}</span>
          </div>
          <div className="h-2 w-full overflow-hidden rounded-full bg-slate-900/70">
            <div
              className="h-full rounded-full bg-emerald-400 transition-all duration-500"
              style={{ width: `${pct}%` }}
            />
          </div>
          <p className="text-xs text-emerald-200/80">
            Running in the background — you can freely navigate away or close this tab and check progress in History.
          </p>
        </div>
      )}

      {run && run.status === 'applied' && link?.is_public_mirror && (
        <div className="rounded-lg border border-sky-500/40 bg-sky-500/10 p-4 flex flex-wrap items-center justify-between gap-4">
          <div className="text-sm text-sky-100">
            First sync complete. Keep updating this public mirror one-way on future syncs?
          </div>
          <button
            onClick={() => void toggleKeepUpdating()}
            className={`px-3 py-1.5 rounded text-xs font-medium border ${
              link.keep_updating
                ? 'bg-emerald-600 border-emerald-500 text-white'
                : 'bg-slate-800 border-slate-700 text-slate-200'
            }`}
          >
            Keep updating: {link.keep_updating ? 'YES (mirror one-way)' : 'NO (paused)'}
          </button>
        </div>
      )}

      {run && (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-sm">
          <div className="rounded border border-slate-800 bg-slate-900/60 p-3">
            <div className="text-xs text-slate-400">Add to Spotify</div>
            <div className="text-xl font-semibold text-white">{run.summary.added_to_spotify}</div>
          </div>
          <div className="rounded border border-slate-800 bg-slate-900/60 p-3">
            <div className="text-xs text-slate-400">Add to YT Music</div>
            <div className="text-xl font-semibold text-white">{run.summary.added_to_ytmusic}</div>
          </div>
          <div className="rounded border border-slate-800 bg-slate-900/60 p-3">
            <div className="text-xs text-slate-400">Conflicts</div>
            <div className="text-xl font-semibold text-amber-300">{run.summary.conflicts}</div>
          </div>
          <div className="rounded border border-slate-800 bg-slate-900/60 p-3">
            <div className="text-xs text-slate-400">Needs Review</div>
            <div className="text-xl font-semibold text-sky-300">{run.summary.unmatched}</div>
          </div>
        </div>
      )}

      {items.length === 0 && !error && run?.status !== 'failed' && (
        <div className="rounded-lg border border-slate-800 bg-slate-900/50 p-6 text-sm text-slate-400">
          Everything is already in sync (no changes needed).
        </div>
      )}

      {conflicts.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-medium text-amber-300">Conflicts (Decision Required)</h2>
          <div className="space-y-3">
            {conflicts.map((item) => {
              const current = resolutions[item.id]?.resolution ?? item.resolution;
              return (
                <div key={item.id} className="rounded-lg border border-amber-500/30 bg-slate-900/60 p-4 space-y-3">
                  <div className="text-sm">
                    <span className="font-medium text-white">{item.source_track.title}</span>{' '}
                    <span className="text-slate-400">by {item.source_track.artists.join(', ')}</span>
                  </div>
                  <div className="flex flex-wrap gap-2 text-xs">
                    {(['keep_spotify', 'keep_ytmusic', 'delete_both', 'skipped'] as const).map((choice) => (
                      <button
                        key={choice}
                        disabled={run?.status !== 'preview'}
                        onClick={() => setChoice(item, choice)}
                        className={`px-3 py-1.5 rounded border ${
                          current === choice
                            ? 'border-amber-400 bg-amber-500/20 text-amber-100'
                            : 'border-slate-700 bg-slate-800 text-slate-300'
                        }`}
                      >
                        {choice.replace(/_/g, ' ')}
                      </button>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {unmatched.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-medium text-sky-300">Needs Manual Match</h2>
          <div className="space-y-3">
            {unmatched.map((item) => {
              const selected = resolutions[item.id]?.selected_target_id ?? item.selected_target_id ?? '';
              const isSkipped = (resolutions[item.id]?.resolution ?? item.resolution) === 'skipped';
              return (
                <div key={item.id} className="rounded-lg border border-sky-500/30 bg-slate-900/60 p-4 space-y-3">
                  <div className="flex items-center justify-between gap-2 text-sm">
                    <div>
                      <span className="font-medium text-white">{item.source_track.title}</span>{' '}
                      <span className="text-slate-400">
                        by {item.source_track.artists.join(', ')} ({formatDuration(item.source_track.duration_ms)})
                      </span>
                    </div>
                    <span className="text-xs text-slate-400">
                      {item.source_platform} to {item.target_platform}
                    </span>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <select
                      disabled={run?.status !== 'preview'}
                      value={isSkipped ? '__skip__' : selected}
                      onChange={(e) => {
                        if (e.target.value === '__skip__') {
                          setChoice(item, 'skipped', '');
                        } else {
                          setChoice(item, 'selected', e.target.value);
                        }
                      }}
                      className="flex-1 min-w-[260px] rounded bg-slate-950 border border-slate-700 px-3 py-2 text-xs"
                    >
                      <option value="__skip__">Skip this track</option>
                      {item.candidates.map((cand) => (
                        <option key={cand.id} value={cand.id}>
                          {cand.title} - {cand.artists.join(', ')} ({formatDuration(cand.duration_ms)})
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {autoOps.length > 0 && (
        <section className="space-y-3">
          <h2 className="text-lg font-medium text-white">Planned Automatic Changes</h2>
          <div className="rounded-lg border border-slate-800 divide-y divide-slate-800 bg-slate-900/40">
            {autoOps.map((item) => (
              <div key={item.id} className="p-3 flex flex-wrap items-center justify-between gap-2 text-sm">
                <div>
                  <span className="font-medium text-white">{item.source_track.title}</span>{' '}
                  <span className="text-slate-400">by {item.source_track.artists.join(', ')}</span>
                </div>
                <div className="flex items-center gap-3 text-xs">
                  {item.confidence > 0 && (
                    <span className="text-slate-400">{Math.round(item.confidence * 100)}% match</span>
                  )}
                  <span
                    className={`px-2 py-0.5 rounded border ${
                      item.action.startsWith('add_')
                        ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                        : 'border-red-500/30 bg-red-500/10 text-red-300'
                    }`}
                  >
                    {item.action.replace(/_/g, ' ')}
                  </span>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
