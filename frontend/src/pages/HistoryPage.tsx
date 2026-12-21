import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api/client';
import type { SyncRun } from '../api/types';

export default function HistoryPage() {
  const [runs, setRuns] = useState<SyncRun[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    api
      .listSyncRuns()
      .then(setRuns)
      .catch((err) => setError(err instanceof Error ? err.message : 'Failed to load history'));
  }, []);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-white">Sync History</h1>
        <p className="text-sm text-slate-400 mt-1">Recent preview, applied, and failed sync runs.</p>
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
                <th className="px-4 py-3">+Spotify / -Spotify</th>
                <th className="px-4 py-3">+YT / -YT</th>
                <th className="px-4 py-3">Conflicts / Skipped</th>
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
                    <span className="px-2 py-0.5 rounded text-xs uppercase bg-slate-800 text-slate-200">
                      {run.status}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-slate-300">
                    +{run.summary.added_to_spotify} / -{run.summary.removed_from_spotify}
                  </td>
                  <td className="px-4 py-3 text-slate-300">
                    +{run.summary.added_to_ytmusic} / -{run.summary.removed_from_ytmusic}
                  </td>
                  <td className="px-4 py-3 text-slate-300">
                    {run.summary.conflicts} / {run.summary.skipped}
                  </td>
                  <td className="px-4 py-3 text-right">
                    <Link to={`/sync-runs/${run.id}`} className="text-xs text-emerald-400 hover:underline">
                      View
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
