import { useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api/client';
import type { ItemResolutionInput, PlaylistLink, SyncRun, SyncRunItem } from '../api/types';

function formatDuration(ms: number) {
  if (!ms || ms <= 0) return '--:--';
  const total = Math.floor(ms / 1000);
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${String(s).padStart(2, '0')}`;
}

export default function SyncPreviewPage() {
  const { linkId, runId } = useParams();
  const [link, setLink] = useState<PlaylistLink | null>(null);
  const [run, setRun] = useState<SyncRun | null>(null);
  const [resolutions, setResolutions] = useState<Record<string, ItemResolutionInput>>({});
  const [loading, setLoading] = useState(true);
  const [loadingStage, setLoadingStage] = useState<'fetch' | 'match'>('fetch');
  const [elapsedSec, setElapsedSec] = useState(0);
  const [applying, setApplying] = useState(false);
  const [error, setError] = useState('');
  const startedKeyRef = useRef('');

  useEffect(() => {
    if (!loading) return;
    setElapsedSec(0);
    const id = window.setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => window.clearInterval(id);
  }, [loading]);

  useEffect(() => {
    const key = runId ? `run:${runId}` : `link:${linkId ?? ''}`;
    if (startedKeyRef.current === key) return;
    startedKeyRef.current = key;

    const load = async () => {
      setLoading(true);
      setLoadingStage('fetch');
      setError('');
      try {
        if (runId) {
          const existing = await api.getSyncRun(runId);
          setRun(existing);
          const l = await api.getLink(existing.link_id);
          setLink(l);
        } else if (linkId) {
          const l = await api.getLink(linkId);
          setLink(l);
          setLoadingStage('match');
          const preview = await api.previewSync(linkId);
          setRun(preview);
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to build sync preview');
      } finally {
        setLoading(false);
      }
    };
    void load();
  }, [linkId, runId]);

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
    setApplying(true);
    setError('');
    try {
      const updated = await api.applySync(run.id, Object.values(resolutions));
      setRun(updated);
      if (link) {
        const refreshed = await api.getLink(link.id);
        setLink(refreshed);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to apply sync');
    } finally {
      setApplying(false);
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

  if (loading) {
    const mins = Math.floor(elapsedSec / 60);
    const secs = String(elapsedSec % 60).padStart(2, '0');
    const stageIndex = loadingStage === 'fetch' ? 0 : elapsedSec < 3 ? 1 : 2;
    const steps = [
      'Loading playlist details from Spotify and YouTube Music',
      'Comparing tracks against the last sync snapshot',
      'Searching and ranking matches for new songs (~1s per new track)',
    ];

    return (
      <div className="max-w-xl mx-auto mt-10 rounded-xl border border-slate-800 bg-slate-900/70 p-6 space-y-6">
        <div className="flex items-start gap-4">
          <div className="h-9 w-9 shrink-0 rounded-full border-2 border-slate-700 border-t-emerald-400 animate-spin" />
          <div className="space-y-1">
            <h1 className="text-lg font-semibold text-white">
              {link ? `Preparing preview: ${link.name}` : 'Preparing sync preview'}
            </h1>
            <p className="text-xs text-slate-400">
              Elapsed time: <span className="font-mono text-slate-200">{mins}:{secs}</span>
            </p>
          </div>
        </div>

        <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
          <div
            className="h-full rounded-full bg-emerald-500 transition-all duration-700"
            style={{ width: `${Math.min(92, 15 + stageIndex * 25 + elapsedSec * 1.1)}%` }}
          />
        </div>

        <ol className="space-y-2.5 text-sm">
          {steps.map((label, idx) => {
            const done = idx < stageIndex;
            const active = idx === stageIndex;
            return (
              <li key={label} className="flex items-center gap-3">
                <span
                  className={`h-2.5 w-2.5 shrink-0 rounded-full ${
                    done
                      ? 'bg-emerald-400'
                      : active
                      ? 'bg-sky-400 animate-pulse'
                      : 'bg-slate-700'
                  }`}
                />
                <span className={done ? 'text-slate-300' : active ? 'text-white font-medium' : 'text-slate-500'}>
                  {label}
                </span>
              </li>
            );
          })}
        </ol>

        <p className="text-xs text-slate-400 border-t border-slate-800 pt-4">
          No playlists will be created or modified until you review the results and click Apply Sync.
        </p>
      </div>
    );
  }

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
              Status: <span className="font-medium text-white uppercase">{run.status}</span>
            </p>
          )}
        </div>

        {run && run.status === 'preview' && (
          <button
            onClick={() => void apply()}
            disabled={applying}
            className="px-4 py-2 rounded bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 text-sm font-medium text-white"
          >
            {applying ? 'Applying...' : 'Apply Sync'}
          </button>
        )}
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {error}
        </div>
      )}

      {applying && (
        <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 flex items-center gap-3 text-sm text-emerald-100">
          <div className="h-4 w-4 shrink-0 rounded-full border-2 border-emerald-400/40 border-t-emerald-300 animate-spin" />
          <span>Creating target playlist (if needed) and applying approved track changes. Please keep this tab open.</span>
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

      {items.length === 0 && !error && (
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
