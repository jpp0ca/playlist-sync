import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import type { SyncRun } from '../api/types';

const ACTIVE = new Set(['preview_queued', 'preview_running', 'apply_queued', 'applying']);

function statusBadge(status: string) {
  if (ACTIVE.has(status)) return 'bg-sky-500/15 text-sky-300 border border-sky-500/30';
  if (status === 'applied') return 'bg-emerald-500/15 text-emerald-300 border border-emerald-500/30';
  if (status === 'failed') return 'bg-red-500/15 text-red-300 border border-red-500/30';
  return 'bg-slate-800 text-slate-200 border border-slate-700';
}

export default function HistoryPage() {
  const [runs, setRuns] = useState<SyncRun[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const list = await api.listSyncRuns();
        if (active) setRuns(list);
      } catch (err) {
        if (active) setError(err instanceof Error ? err.message : 'Failed to load history');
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
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-white">Sync History</h1>
        <p className="text-sm text-slate-400 mt-1">
          Live background jobs and recent preview, applied, and failed sync runs.
        </p>
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {error}
        </div>
      )}

      {runs.length === 0 ? (
        <div className="rounded-lg border border-slate-800 bg-slate-900/50 p-6 text-sm text-slate-400">
          No sync runs recorded yet.
        </div>
      ) : (
        <div className="rounded-lg border border-slate-800 overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="bg-slate-900 text-xs text-slate-400 uppercase">
              <tr>
                <th className="px-4 py-3">Date</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3">Progress</th>
                <th className="px-4 py-3">+Spotify / -Spotify</th>
                <th className="px-4 py-3">+YT / -YT</th>
                <th className="px-4 py-3"></th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800 bg-slate-950">
              {runs.map((run) => (
                <tr key={run.id}>
                  <td className="px-4 py-3 text-slate-300">
                    {new Date(run.created_at).toLocaleString()}
                  </td>
                  <td className="px-4 py-3">
                    <span className={`px-2 py-0.5 rounded text-xs uppercase ${statusBadge(run.status)}`}>
                      {run.status.replace(/_/g, ' ')}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-400">
                    {ACTIVE.has(run.status) && run.progress_total > 0
                      ? `${run.progress_current}/${run.progress_total}`
                      : run.progress_message || '-'}
                  </td>
                  <td className="px-4 py-3 text-slate-300">
                    +{run.summary.added_to_spotify} / -{run.summary.removed_from_spotify}
                  </td>
                  <td className="px-4 py-3 text-slate-300">
                    +{run.summary.added_to_ytmusic} / -{run.summary.removed_from_ytmusic}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <Link to={`/sync-runs/${run.id}`} className="text-xs text-emerald-400 hover:underline">
                      {ACTIVE.has(run.status) ? 'Watch' : 'View'}
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
