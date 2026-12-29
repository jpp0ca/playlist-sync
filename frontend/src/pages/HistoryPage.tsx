import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import { StatusLamp } from '../components/DeckUI';
import type { SyncRun } from '../api/types';

const ACTIVE = new Set(['preview_queued', 'preview_running', 'apply_queued', 'applying']);

function statusTone(status: string): 'green' | 'amber' | 'red' | 'dim' {
  if (ACTIVE.has(status)) return 'amber';
  if (status === 'applied') return 'green';
  if (status === 'failed') return 'red';
  return 'dim';
}

function statusPillClass(status: string) {
  if (ACTIVE.has(status)) return 'border-orange/40 bg-[var(--orange-soft)] text-orange-ink';
  if (status === 'applied') return 'border-spotify/35 bg-[var(--spotify-soft)] text-spotify-ink';
  if (status === 'failed') return 'border-yt/35 bg-[var(--yt-soft)] text-yt-ink';
  return 'border-[var(--line)] bg-tray text-ink-soft';
}

let cachedRuns: SyncRun[] | null = null;

export default function HistoryPage() {
  const [runs, setRuns] = useState<SyncRun[]>(() => cachedRuns ?? []);
  const [loading, setLoading] = useState(() => cachedRuns === null);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const list = await api.listSyncRuns();
        cachedRuns = list;
        if (active) setRuns(list);
      } catch (err) {
        if (active) setError(err instanceof Error ? err.message : 'Failed to load history');
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    const id = window.setInterval(() => void load(), 3000);
    return () => {
      active = false;
      window.clearInterval(id);
    };
  }, []);

  return (
    <div className="space-y-5 deck-enter">
      <h1 className="font-display text-2xl font-bold tracking-tight text-ink">History</h1>

      {error && (
        <div className="rounded-xl border border-yt/40 bg-[var(--yt-soft)] px-4 py-3 text-sm font-medium text-yt-ink">
          {error}
        </div>
      )}

      {loading ? (
        <div className="space-y-3" aria-label="Loading history">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="skeleton h-14 w-full rounded-xl" />
          ))}
        </div>
      ) : runs.length === 0 ? (
        <div className="py-10 text-center text-sm text-ink-muted tabular-mono">No runs yet</div>
      ) : (
        <>
          <div className="hidden md:block deck-card rounded-2xl overflow-hidden">
            <table className="w-full text-left text-sm">
              <thead className="bg-tray border-b border-[var(--line)] tabular-mono text-[10px] text-ink-soft uppercase tracking-wider">
                <tr>
                  <th className="px-4 py-3">Date</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">SP</th>
                  <th className="px-4 py-3">YT</th>
                  <th className="px-4 py-3"></th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--line-subtle)]">
                {runs.map((run) => {
                  const isLive = ACTIVE.has(run.status);
                  return (
                    <tr key={run.id} className="hover:bg-[var(--keycap-hover)] transition-colors">
                      <td className="px-4 py-3 tabular-mono text-xs text-ink-soft whitespace-nowrap">
                        {new Date(run.created_at).toLocaleString()}
                      </td>
                      <td className="px-4 py-3">
                        <span
                          className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-md text-[10px] tabular-mono font-semibold uppercase border ${statusPillClass(run.status)}`}
                        >
                          <StatusLamp tone={statusTone(run.status)} pulse={isLive} />
                          <span>{run.status.replace(/_/g, ' ')}</span>
                        </span>
                      </td>
                      <td className="px-4 py-3 tabular-mono text-xs">
                        <span className="text-spotify-ink font-semibold">+{run.summary.added_to_spotify}</span>
                        {' / '}
                        <span className="text-yt-ink">-{run.summary.removed_from_spotify}</span>
                      </td>
                      <td className="px-4 py-3 tabular-mono text-xs">
                        <span className="text-spotify-ink font-semibold">+{run.summary.added_to_ytmusic}</span>
                        {' / '}
                        <span className="text-yt-ink">-{run.summary.removed_from_ytmusic}</span>
                      </td>
                      <td className="px-4 py-3 text-right">
                        <Link
                          to={`/sync-runs/${run.id}`}
                          className="deck-btn inline-block rounded-lg px-3 py-1 text-xs font-semibold"
                        >
                          {isLive ? 'Watch' : 'Open'}
                        </Link>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          <div className="md:hidden divide-y divide-[var(--line)]">
            {runs.map((run) => {
              const isLive = ACTIVE.has(run.status);
              return (
                <Link key={run.id} to={`/sync-runs/${run.id}`} className="block py-3.5 space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <span
                      className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md text-[10px] tabular-mono font-semibold uppercase border ${statusPillClass(run.status)}`}
                    >
                      <StatusLamp tone={statusTone(run.status)} pulse={isLive} />
                      <span>{run.status.replace(/_/g, ' ')}</span>
                    </span>
                    <span className="tabular-mono text-[10px] text-ink-muted">
                      {new Date(run.created_at).toLocaleString()}
                    </span>
                  </div>
                  <div className="flex items-center gap-4 tabular-mono text-xs">
                    <span>
                      SP <strong className="text-spotify-ink">+{run.summary.added_to_spotify}</strong>/
                      <span className="text-yt-ink">-{run.summary.removed_from_spotify}</span>
                    </span>
                    <span>
                      YT <strong className="text-spotify-ink">+{run.summary.added_to_ytmusic}</strong>/
                      <span className="text-yt-ink">-{run.summary.removed_from_ytmusic}</span>
                    </span>
                  </div>
                </Link>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}
