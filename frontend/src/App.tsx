import { type FormEvent, useEffect, useState } from 'react';
import { Link, NavLink, Route, Routes, useLocation } from 'react-router-dom';
import { api, API_BASE_URL, getStoredApiKey, onUnauthorized, setStoredApiKey } from './api/client';
import type { SyncRun } from './api/types';
import { CassetteMark, DeckIcon, StatusLamp, ThemeToggle, useTheme } from './components/DeckUI';
import DashboardPage from './pages/DashboardPage';
import HistoryPage from './pages/HistoryPage';
import SettingsPage from './pages/SettingsPage';
import SyncPreviewPage from './pages/SyncPreviewPage';

const ACTIVE_STATUSES = new Set(['preview_queued', 'preview_running', 'apply_queued', 'applying']);

const topNavClass = ({ isActive }: { isActive: boolean }) =>
  `inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-display font-semibold tracking-wide transition ${
    isActive ? 'deck-btn-dark' : 'text-ink-soft hover:text-ink hover:bg-[var(--line-subtle)]'
  }`;

const mobileNavClass = ({ isActive }: { isActive: boolean }) =>
  `flex-1 flex flex-col items-center justify-center gap-1 py-2 px-1 rounded-xl text-[10px] tabular-mono uppercase tracking-wider font-semibold transition ${
    isActive ? 'deck-btn-dark' : 'text-ink-soft'
  }`;

export default function App() {
  const { pathname } = useLocation();
  const [themePref, setThemePref] = useTheme();
  const [activeRuns, setActiveRuns] = useState<SyncRun[]>([]);
  const [locked, setLocked] = useState(false);
  const [keyInput, setKeyInput] = useState(() => getStoredApiKey());
  const [keyError, setKeyError] = useState('');
  const [unlocking, setUnlocking] = useState(false);

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [pathname]);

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
      setKeyError('Invalid API key');
      setLocked(true);
    } finally {
      setUnlocking(false);
    }
  };

  if (locked) {
    return (
      <div className="min-h-screen flex items-center justify-center px-4 py-8">
        <form
          onSubmit={(e) => void handleUnlock(e)}
          className="deck-shell w-full max-w-sm rounded-2xl p-6 space-y-5 deck-enter relative"
        >
          <span className="deck-screw absolute top-3 left-3" aria-hidden="true" />
          <span className="deck-screw absolute top-3 right-3" aria-hidden="true" />

          <div className="flex items-center justify-between gap-3 pt-1">
            <div className="flex items-center gap-3">
              <CassetteMark className="h-9 w-12 shrink-0" />
              <h1 className="font-display text-xl font-bold tracking-tight text-ink">
                Playlist Sync
              </h1>
            </div>
            <ThemeToggle pref={themePref} onChange={setThemePref} compact />
          </div>

          {keyError && (
            <div className="rounded-lg border border-yt/40 bg-[var(--yt-soft)] px-3 py-2 text-xs font-medium text-yt-ink">
              {keyError}
            </div>
          )}

          <input
            type="password"
            value={keyInput}
            onChange={(e) => setKeyInput(e.target.value)}
            placeholder="APP_API_KEY"
            autoFocus
            className="deck-input w-full rounded-lg px-3 py-2.5 text-sm tabular-mono"
          />

          <button
            type="submit"
            disabled={unlocking || !keyInput.trim()}
            className="deck-btn-orange w-full rounded-xl px-4 py-2.5 font-display text-sm font-semibold tracking-wide"
          >
            {unlocking ? 'Checking...' : 'Unlock'}
          </button>
        </form>
      </div>
    );
  }

  return (
    <div className="min-h-screen px-0 sm:px-4 md:px-6 sm:py-5 pb-24 md:pb-10">
      <div className="max-w-5xl mx-auto sm:rounded-2xl deck-shell overflow-x-clip min-h-screen sm:min-h-[calc(100vh-2.5rem)] flex flex-col">
        <header
          className="sticky top-0 z-20 backdrop-blur-sm border-b border-[var(--line)] px-4 sm:px-6 h-16 flex items-center justify-between gap-2"
          style={{ background: 'var(--casing-glass)' }}
        >
          <div className="flex items-center gap-5 min-w-0">
            <Link to="/" className="flex items-center gap-2.5 shrink-0">
              <CassetteMark className="h-7 w-10" spinning={activeRuns.length > 0} />
              <span className="font-display text-base font-bold tracking-tight text-ink">
                Playlist Sync
              </span>
            </Link>

            <nav className="hidden md:flex items-center gap-1.5" aria-label="Primary">
              <NavLink to="/" end className={topNavClass}>
                <DeckIcon name="deck" className="h-3.5 w-3.5" />
                <span>Deck</span>
              </NavLink>
              <NavLink to="/history" className={topNavClass}>
                <DeckIcon name="history" className="h-3.5 w-3.5" />
                <span>History</span>
              </NavLink>
              <NavLink to="/settings" className={topNavClass}>
                <DeckIcon name="settings" className="h-3.5 w-3.5" />
                <span>Settings</span>
              </NavLink>
            </nav>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {activeRuns.length > 0 && (
              <Link
                to={`/sync-runs/${activeRuns[0].id}`}
                className="deck-lcd rounded-full px-2.5 py-1.5 flex items-center gap-1.5 text-[11px] tabular-mono text-lcd-amber hover:brightness-110 transition"
              >
                <StatusLamp tone="amber" pulse />
                <span>
                  {activeRuns.length === 1
                    ? activeRuns[0].progress_total > 0
                      ? `${activeRuns[0].progress_current}/${activeRuns[0].progress_total}`
                      : 'Live'
                    : `${activeRuns.length}`}
                </span>
              </Link>
            )}

            <ThemeToggle pref={themePref} onChange={setThemePref} compact />

            <a
              href={`${API_BASE_URL}/swagger/index.html`}
              target="_blank"
              rel="noreferrer"
              className="hidden sm:inline-flex items-center gap-1 deck-btn rounded-lg px-2.5 py-1.5 tabular-mono text-[10px] font-semibold uppercase tracking-wider text-ink-soft hover:text-ink"
              title="Swagger API docs"
            >
              <span>API</span>
              <DeckIcon name="external" className="h-3 w-3" />
            </a>
          </div>
        </header>

        <main className="flex-1 px-4 sm:px-6 py-5 sm:py-7">
          <Routes>
            <Route path="/" element={<DashboardPage />} />
            <Route path="/links/:linkId/sync" element={<SyncPreviewPage />} />
            <Route path="/sync-runs/:runId" element={<SyncPreviewPage />} />
            <Route path="/history" element={<HistoryPage />} />
            <Route path="/settings" element={<SettingsPage themePref={themePref} onThemeChange={setThemePref} />} />
          </Routes>
        </main>
      </div>

      {/* Mobile Bottom Hardware Dock */}
      <nav
        aria-label="Mobile navigation"
        className="md:hidden fixed bottom-0 inset-x-0 z-30 backdrop-blur-sm border-t border-[var(--casing-border)] px-3 pt-2 pb-[calc(0.5rem+env(safe-area-inset-bottom))]"
        style={{ background: 'var(--casing-glass)', boxShadow: 'var(--shadow-dock)' }}
      >
        <div className="flex items-center gap-2 max-w-md mx-auto">
          <NavLink to="/" end className={mobileNavClass}>
            <DeckIcon name="deck" className="h-4 w-4" />
            <span>Deck</span>
          </NavLink>
          <NavLink to="/history" className={mobileNavClass}>
            <DeckIcon name="history" className="h-4 w-4" />
            <span>History</span>
          </NavLink>
          <NavLink to="/settings" className={mobileNavClass}>
            <DeckIcon name="settings" className="h-4 w-4" />
            <span>Settings</span>
          </NavLink>
        </div>
      </nav>
    </div>
  );
}
