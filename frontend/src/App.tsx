import { useEffect, useState } from 'react';
import { Link, NavLink, Route, Routes } from 'react-router-dom';
import { api } from './api/client';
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

  useEffect(() => {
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
  }, []);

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
