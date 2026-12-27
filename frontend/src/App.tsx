import { type FormEvent, useEffect, useState } from 'react';
import { Link, NavLink, Route, Routes } from 'react-router-dom';
import { api, getStoredApiKey, onUnauthorized, setStoredApiKey } from './api/client';
import type { SyncRun } from './api/types';
import DashboardPage from './pages/DashboardPage';
import HistoryPage from './pages/HistoryPage';
import SettingsPage from './pages/SettingsPage';
import SyncPreviewPage from './pages/SyncPreviewPage';

const ACTIVE_STATUSES = new Set(['preview_queued', 'preview_running', 'apply_queued', 'applying']);

const navClass = ({ isActive }: { isActive: boolean }) =>
  `px-3 py-1.5 rounded-md text-sm font-medium transition ${
    isActive ? 'bg-slate-800 text-white' : 'text-slate-400 hover:text-white hover:bg-slate-900'
  }`;

export default function App() {
  const [activeRuns, setActiveRuns] = useState<SyncRun[]>([]);
  const [locked, setLocked] = useState(false);
  const [keyInput, setKeyInput] = useState(() => getStoredApiKey());
  const [keyError, setKeyError] = useState('');
  const [unlocking, setUnlocking] = useState(false);

  useEffect(() => {
    onUnauthorized(() => setLocked(true));
    return () => onUnauthorized(null);
  }, []);

  useEffect(() => {
    if (locked) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const runs = await api.listSyncRuns();
        if (!cancelled) {
          setActiveRuns(runs.filter((r) => ACTIVE_STATUSES.has(r.status)));
        }
      } catch {
        // ignore transient poll errors in header indicator
      }
    };
    void poll();
    const id = window.setInterval(() => void poll(), 4000);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, [locked]);

  const handleUnlock = async (e: FormEvent) => {
    e.preventDefault();
    setKeyError('');
    setUnlocking(true);
    setStoredApiKey(keyInput);
    try {
      await api.getAuthStatus();
      setLocked(false);
    } catch {
      setKeyError('Invalid API key.');
      setLocked(true);
    } finally {
      setUnlocking(false);
    }
  };

  if (locked) {
    return (
      <div className="min-h-screen bg-slate-950 text-slate-100 flex items-center justify-center px-4">
        <form
          onSubmit={(e) => void handleUnlock(e)}
          className="w-full max-w-sm rounded-lg border border-slate-800 bg-slate-900/70 p-6 space-y-4"
        >
          <div>
            <h1 className="text-lg font-semibold text-white">Playlist Sync</h1>
            <p className="text-xs text-slate-400 mt-1">
              Enter the owner API key configured on the backend (APP_API_KEY).
            </p>
          </div>
          {keyError && (
            <div className="rounded border border-red-500/40 bg-red-500/10 px-3 py-2 text-xs text-red-200">
              {keyError}
            </div>
          )}
          <input
            type="password"
            value={keyInput}
            onChange={(e) => setKeyInput(e.target.value)}
            placeholder="Owner API key"
            autoFocus
            className="w-full rounded border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white focus:outline-none focus:border-emerald-500"
          />
          <button
            type="submit"
            disabled={unlocking || !keyInput.trim()}
            className="w-full rounded bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 px-4 py-2 text-sm font-medium text-white"
          >
            {unlocking ? 'Checking...' : 'Unlock'}
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-950/90 sticky top-0 z-10 backdrop-blur">
        <div className="max-w-6xl mx-auto px-4 h-14 flex items-center justify-between gap-4">
          <div className="flex items-center gap-6">
            <span className="font-semibold tracking-tight text-white">Playlist Sync</span>
            <nav className="flex items-center gap-1">
              <NavLink to="/" end className={navClass}>
                Dashboard
              </NavLink>
              <NavLink to="/history" className={navClass}>
                History
              </NavLink>
              <NavLink to="/settings" className={navClass}>
                Settings
              </NavLink>
            </nav>
          </div>

          <div className="flex items-center gap-4">
            {activeRuns.length > 0 && (
              <Link
                to={`/sync-runs/${activeRuns[0].id}`}
                className="flex items-center gap-2 px-3 py-1 rounded-full text-xs border border-sky-500/40 bg-sky-500/10 text-sky-200 hover:bg-sky-500/20 transition"
              >
                <span className="h-2 w-2 rounded-full bg-sky-400 animate-pulse" />
                <span>
                  {activeRuns.length === 1
                    ? activeRuns[0].progress_total > 0
                      ? `Sync running (${activeRuns[0].progress_current}/${activeRuns[0].progress_total})`
                      : 'Sync running...'
                    : `${activeRuns.length} sync jobs running`}
                </span>
              </Link>
            )}
            <a
              href={`${(import.meta.env.VITE_API_URL as string) || 'http://localhost:8080'}/swagger/index.html`}
              target="_blank"
              rel="noreferrer"
              className="text-xs text-slate-400 hover:text-emerald-400 transition"
            >
              API Docs (Swagger)
            </a>
          </div>
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-4 py-8">
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/links/:linkId/sync" element={<SyncPreviewPage />} />
          <Route path="/sync-runs/:runId" element={<SyncPreviewPage />} />
          <Route path="/history" element={<HistoryPage />} />
          <Route path="/settings" element={<SettingsPage />} />
        </Routes>
      </main>
    </div>
  );
}
