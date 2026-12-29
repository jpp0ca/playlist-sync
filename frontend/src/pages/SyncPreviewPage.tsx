import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { api } from '../api/client';
import { DeckIcon, hasPendingOps, LedProgressBar, StatusLamp } from '../components/DeckUI';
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
  const sawActiveScanRef = useRef(false);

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
          if (isPreviewActive(existing.status)) sawActiveScanRef.current = true;
          setRun(existing);
          const l = await api.getLink(existing.link_id);
          setLink(l);
        } else if (linkId) {
          sawActiveScanRef.current = true;
          const l = await api.getLink(linkId);
          setLink(l);
          const queued = await api.previewSync(linkId);
          // Mark the new run key before navigate() so the URL replace does not re-trigger loading.
          startedKeyRef.current = `run:${queued.id}`;
          setRun(queued);
          navigate(`/sync-runs/${queued.id}`, { replace: true });
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to start sync');
      } finally {
        setLoading(false);
      }
    };
    void load();
  }, [linkId, runId, navigate]);

  useEffect(() => {
    if (!run || (!isPreviewActive(run.status) && !isApplyActive(run.status))) {
      return;
    }
    if (isPreviewActive(run.status)) sawActiveScanRef.current = true;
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

  useEffect(() => {
    if (
      loading ||
      !sawActiveScanRef.current ||
      !run ||
      !link ||
      run.status !== 'preview' ||
      !Array.isArray(run.items) ||
      hasPendingOps(run)
    ) {
      return;
    }
    sawActiveScanRef.current = false;
    navigate('/', {
      replace: true,
      state: { syncedLinkName: link.name },
    });
  }, [loading, run, link, navigate]);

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
      setError(err instanceof Error ? err.message : 'Apply failed');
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
      setError(err instanceof Error ? err.message : 'Update failed');
    }
  };

  const previewing = loading || isPreviewActive(run?.status);
  const applying = isApplyActive(run?.status);
  const applied = run?.status === 'applied';
  const failed = run?.status === 'failed';
  const pct =
    run && run.progress_total > 0
      ? Math.min(100, Math.round((run.progress_current / run.progress_total) * 100))
      : previewing || applying
        ? 12
        : applied
          ? 100
          : 0;

  const items = run?.items ?? [];
  const conflicts = items.filter((i) => i.action === 'conflict');
  const unmatched = items.filter((i) => i.action === 'unmatched');
  const autoOps = items.filter(
    (i) =>
      i.action === 'add_to_spotify' ||
      i.action === 'add_to_ytmusic' ||
      i.action === 'remove_from_spotify' ||
      i.action === 'remove_from_ytmusic'
  );

  const spDelta = (run?.summary.added_to_spotify ?? 0) + (run?.summary.removed_from_spotify ?? 0);
  const ytDelta = (run?.summary.added_to_ytmusic ?? 0) + (run?.summary.removed_from_ytmusic ?? 0);
  const confCount = run?.summary.conflicts ?? 0;

  const estimatedYTCost =
    run && run.status === 'preview'
      ? (run.summary.added_to_ytmusic + run.summary.removed_from_ytmusic) * 50 +
        (link && !link.ytmusic_playlist_id && run.summary.added_to_ytmusic > 0 ? 100 : 0)
      : 0;

  const bayStateClass = applying ? 'is-applying' : applied ? 'is-complete' : '';
  const showLed = previewing || applying || applied;
  const ledColor = previewing ? 'amber' : 'green';
  const ledLabel = previewing
    ? run?.progress_message || 'Scanning...'
    : applying
      ? run?.progress_message || 'Applying...'
      : 'Synced';

  const doneCount = applied
    ? autoOps.length
    : applying
      ? Math.floor((pct / 100) * autoOps.length)
      : 0;

  const isCleanEmpty =
    !previewing &&
    !applying &&
    !applied &&
    !failed &&
    !error &&
    Boolean(run) &&
    !hasPendingOps(run!);

  if (isCleanEmpty) {
    return (
      <div className="min-h-[380px] flex items-center justify-center deck-enter">
        <section className="deck-card rounded-2xl p-6 w-full max-w-sm space-y-5">
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2.5 min-w-0">
              <Link to="/" className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink shrink-0" aria-label="Back">
                <DeckIcon name="back" className="h-4 w-4" />
              </Link>
              <h1 className="font-display text-xl font-bold text-ink truncate">
                {link ? link.name : 'Sync'}
              </h1>
            </div>
            <span className="inline-flex items-center gap-1.5 rounded-xl px-2.5 py-1 bg-[var(--spotify-soft)] border border-spotify/40 text-spotify-ink tabular-mono text-xs font-semibold shrink-0">
              <DeckIcon name="check" className="h-3.5 w-3.5" />
              <span>In sync</span>
            </span>
          </div>

          <div className="deck-lcd rounded-xl px-4 py-3.5 flex items-center gap-3">
            <span className="h-8 w-8 rounded-full border-2 border-lcd-green text-lcd-green bg-[rgba(108,224,141,0.14)] flex items-center justify-center tabular-mono text-[10px] font-bold shrink-0">SP</span>
            <span className="flex-1 h-0.5 bg-lcd-green shadow-[0_0_8px_var(--lcd-green)]" />
            <span className="h-7 w-7 rounded-full bg-lcd-green text-[#0D160F] flex items-center justify-center shrink-0">
              <DeckIcon name="check" className="h-4 w-4" />
            </span>
            <span className="flex-1 h-0.5 bg-lcd-green shadow-[0_0_8px_var(--lcd-green)]" />
            <span className="h-8 w-8 rounded-full border-2 border-lcd-green text-lcd-green bg-[rgba(108,224,141,0.14)] flex items-center justify-center tabular-mono text-[10px] font-bold shrink-0">YT</span>
          </div>

          {link && (
            <div className="flex items-center justify-end">
              <button
                type="button"
                onClick={() => {
                  startedKeyRef.current = '';
                  sawActiveScanRef.current = true;
                  navigate(`/links/${link.id}/sync`, { replace: true });
                }}
                aria-label="Re-scan"
                title="Re-scan"
                className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink"
              >
                <DeckIcon name="refresh" className="h-4 w-4" />
              </button>
            </div>
          )}
        </section>
      </div>
    );
  }

  return (
    <div className="space-y-6 deck-enter">
      {/* Compact Header — Back arrow icon only, no prose */}
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-3 min-w-0">
          <Link
            to="/"
            className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink shrink-0"
            aria-label="Back"
          >
            <DeckIcon name="back" className="h-4 w-4" />
          </Link>
          <h1 className="font-display text-xl sm:text-2xl font-bold tracking-tight text-ink truncate">
            {link ? link.name : 'Sync'}
          </h1>
        </div>

        {run && run.status === 'preview' && items.length > 0 && (
          <button
            type="button"
            onClick={() => void apply()}
            disabled={submitting}
            className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-4 py-2 font-display text-xs sm:text-sm font-semibold shrink-0"
          >
            <DeckIcon name="check" className="h-4 w-4" />
            <span>{submitting ? '...' : 'Apply Sync'}</span>
          </button>
        )}

        {applied && (
          <span className="inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 bg-[var(--spotify-soft)] border border-spotify/35 text-spotify-ink tabular-mono text-xs font-semibold shrink-0">
            <StatusLamp tone="green" />
            <span>Synced</span>
          </span>
        )}
      </div>

      {error && (
        <div className="rounded-xl border border-yt/40 bg-[var(--yt-soft)] px-4 py-3 text-sm font-medium text-yt-ink">
          {error}
        </div>
      )}

      {failed && run?.error_message && (
        <div className="rounded-xl border border-yt/40 bg-[var(--yt-soft)] px-4 py-3 text-sm font-medium text-yt-ink">
          {run.error_message}
        </div>
      )}

      {quota && estimatedYTCost > quota.remaining && (
        <div
          className="rounded-xl border border-orange/45 px-4 py-3 text-xs sm:text-sm text-ink flex items-center gap-2.5 tabular-mono"
          style={{ background: 'var(--warn-bg)' }}
        >
          <DeckIcon name="alert" className="h-4 w-4 text-orange-ink shrink-0" />
          <span>
            YT quota: ~{estimatedYTCost.toLocaleString()} needed / {quota.remaining.toLocaleString()} left
          </span>
        </div>
      )}

      {/* Live Patch Bay Bridge — Single persistent node, zero flicker */}
      <section className={`deck-lcd rounded-2xl p-4 sm:p-5 space-y-3.5 ${bayStateClass}`}>
        <div className="grid grid-cols-[auto_1fr_auto] items-center gap-3">
          <div className="flex flex-col items-center gap-1 min-w-[58px]">
            <span className="jack-ring jack-sp tabular-mono">
              {previewing ? '..' : `+${run?.summary.added_to_spotify ?? 0}`}
            </span>
            <span className="tabular-mono text-[9.5px] tracking-wider text-lcd-dim">SP</span>
          </div>

          <div className="grid gap-2 min-w-0">
            <svg viewBox="0 0 180 26" className="w-full h-6" aria-hidden="true">
              <path className="cable-path" d="M4,13 C56,2 124,24 176,13" />
            </svg>
            {(spDelta > 0 || ytDelta > 0 || confCount > 0) && (
              <div className="h-1.5 rounded-full bg-[var(--lcd-line)] flex overflow-hidden" aria-hidden="true">
                {spDelta > 0 && <span style={{ flex: spDelta, background: 'var(--spotify)' }} />}
                {confCount > 0 && <span style={{ flex: confCount, background: 'var(--orange)' }} />}
                {ytDelta > 0 && <span style={{ flex: ytDelta, background: 'var(--yt)' }} />}
              </div>
            )}
          </div>

          <div className="flex flex-col items-center gap-1 min-w-[58px]">
            <span className="jack-ring jack-yt tabular-mono">
              {previewing ? '..' : `+${run?.summary.added_to_ytmusic ?? 0}`}
            </span>
            <span className="tabular-mono text-[9.5px] tracking-wider text-lcd-dim">YT</span>
          </div>
        </div>

        {showLed && (
          <div className="pt-3 border-t border-[var(--lcd-line)] space-y-2">
            <div className="flex items-center justify-between gap-2 tabular-mono text-[11px]">
              <span className={`inline-flex items-center gap-2 font-semibold truncate ${ledColor === 'green' ? 'text-lcd-green' : 'text-lcd-amber'}`}>
                <StatusLamp tone={ledColor} pulse={!applied} />
                <span className="truncate">{ledLabel}</span>
              </span>
              <span className="text-lcd-text font-semibold shrink-0">{pct}%</span>
            </div>
            <LedProgressBar pct={pct} tone={ledColor} />
          </div>
        )}
      </section>

      {applied && link?.is_public_mirror && (
        <div className="deck-card rounded-xl px-4 py-3 flex items-center justify-between gap-3">
          <span className="text-sm font-semibold text-ink">Keep updating?</span>
          <button
            type="button"
            onClick={() => void toggleKeepUpdating()}
            className={`rounded-lg px-3.5 py-1.5 text-xs tabular-mono font-semibold uppercase border transition ${
              link.keep_updating ? 'deck-btn-spotify' : 'deck-btn'
            }`}
          >
            {link.keep_updating ? 'ON' : 'OFF'}
          </button>
        </div>
      )}

      {/* Conflicts — Duel rows, zero heavy boxes */}
      {conflicts.length > 0 && (
        <section>
          <h2 className="tabular-mono text-[10px] uppercase tracking-[0.14em] text-orange-ink font-bold mb-1">
            Conflicts
          </h2>
          <div className="divide-y divide-[var(--line)]">
            {conflicts.map((item) => {
              const current = resolutions[item.id]?.resolution ?? item.resolution;
              const disabled = run?.status !== 'preview';
              return (
                <div key={item.id} className="py-4 space-y-2.5">
                  <div className="text-center text-sm">
                    <span className="font-semibold text-ink">{item.source_track.title}</span>{' '}
                    <span className="text-ink-soft">{item.source_track.artists.join(', ')}</span>
                  </div>
                  <div className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
                    <button
                      type="button"
                      disabled={disabled}
                      onClick={() => setChoice(item, 'keep_spotify')}
                      className={`duel-side ${current === 'keep_spotify' ? 'on-sp' : ''}`}
                    >
                      Spotify
                    </button>
                    <div className="flex gap-1 tabular-mono">
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => setChoice(item, 'delete_both')}
                        className={`duel-tiny ${current === 'delete_both' ? 'on-del' : ''}`}
                      >
                        Del
                      </button>
                      <button
                        type="button"
                        disabled={disabled}
                        onClick={() => setChoice(item, 'skipped')}
                        className={`duel-tiny ${current === 'skipped' ? 'on-skip' : ''}`}
                      >
                        Skip
                      </button>
                    </div>
                    <button
                      type="button"
                      disabled={disabled}
                      onClick={() => setChoice(item, 'keep_ytmusic')}
                      className={`duel-side ${current === 'keep_ytmusic' ? 'on-yt' : ''}`}
                    >
                      YT Music
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* Manual Match */}
      {unmatched.length > 0 && (
        <section>
          <h2 className="tabular-mono text-[10px] uppercase tracking-[0.14em] text-mirror-ink font-bold mb-1">
            Match
          </h2>
          <div className="divide-y divide-[var(--line)]">
            {unmatched.map((item) => {
              const selected = resolutions[item.id]?.selected_target_id ?? item.selected_target_id ?? '';
              const isSkipped = (resolutions[item.id]?.resolution ?? item.resolution) === 'skipped';
              return (
                <div key={item.id} className="py-3.5 space-y-2">
                  <div className="flex items-baseline justify-between gap-2 text-sm">
                    <div className="min-w-0 truncate">
                      <span className="font-semibold text-ink">{item.source_track.title}</span>{' '}
                      <span className="text-ink-soft">
                        {item.source_track.artists.join(', ')}{' '}
                        <span className="tabular-mono text-xs text-ink-muted">
                          {formatDuration(item.source_track.duration_ms)}
                        </span>
                      </span>
                    </div>
                    <span className="tabular-mono text-[10px] uppercase text-ink-muted shrink-0">
                      {item.source_platform === 'spotify' ? 'SP' : 'YT'} -&gt;{' '}
                      {item.target_platform === 'spotify' ? 'SP' : 'YT'}
                    </span>
                  </div>
                  <select
                    disabled={run?.status !== 'preview'}
                    value={isSkipped ? '__skip__' : selected}
                    onChange={(e) => {
                      if (e.target.value === '__skip__') setChoice(item, 'skipped', '');
                      else setChoice(item, 'selected', e.target.value);
                    }}
                    className="deck-input w-full rounded-lg px-3 py-2 text-xs font-medium"
                  >
                    <option value="__skip__">Skip</option>
                    {item.candidates.map((cand) => (
                      <option key={cand.id} value={cand.id}>
                        {cand.title} - {cand.artists.join(', ')} ({formatDuration(cand.duration_ms)})
                      </option>
                    ))}
                  </select>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* Automatic Changes */}
      {autoOps.length > 0 && (
        <section>
          <h2 className="tabular-mono text-[10px] uppercase tracking-[0.14em] text-ink-muted font-bold mb-1">
            Changes
          </h2>
          <div className="divide-y divide-[var(--line-subtle)]">
            {autoOps.map((item, idx) => {
              const isRemove = item.action.startsWith('remove_');
              const toSpotify = item.action.endsWith('spotify');
              const isDone = idx < doneCount;
              const dotColor = isDone
                ? 'var(--lcd-green)'
                : isRemove
                  ? 'var(--yt)'
                  : toSpotify
                    ? 'var(--spotify)'
                    : 'var(--orange)';
              return (
                <div key={item.id} className="py-2.5 flex items-center justify-between gap-3 text-sm">
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className="h-2 w-2 rounded-full shrink-0 transition-colors duration-200"
                      style={{
                        backgroundColor: dotColor,
                        boxShadow: isDone ? '0 0 6px var(--lcd-green)' : undefined,
                      }}
                      aria-hidden="true"
                    />
                    <span className="truncate">
                      <span className="font-semibold text-ink">{item.source_track.title}</span>{' '}
                      <span className="text-ink-soft">{item.source_track.artists.join(', ')}</span>
                    </span>
                  </div>
                  <div className="tabular-mono text-[10.5px] text-ink-muted shrink-0 flex items-center gap-2">
                    {isDone ? (
                      <span className="text-spotify-ink">
                        <DeckIcon name="check" className="h-4 w-4" draw />
                      </span>
                    ) : (
                      <span>
                        {isRemove ? '-' : '+'} {toSpotify ? 'SP' : 'YT'}
                        {item.confidence > 0 ? ` · ${Math.round(item.confidence * 100)}%` : ''}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}
