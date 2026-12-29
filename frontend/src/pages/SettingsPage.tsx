import { useEffect, useState } from 'react';
import { api, API_BASE_URL, getStoredApiKey, setStoredApiKey } from '../api/client';
import { DeckIcon, StatusLamp, type ThemePref, ThemeToggle } from '../components/DeckUI';
import type { CredentialStatus } from '../api/types';

export default function SettingsPage({
  themePref,
  onThemeChange,
}: {
  themePref: ThemePref;
  onThemeChange: (next: ThemePref) => void;
}) {
  const [statuses, setStatuses] = useState<CredentialStatus[]>([]);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const load = async () => {
    try {
      setStatuses(await api.getAuthStatus());
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load status');
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const spotify = statuses.find((s) => s.platform === 'spotify');
  const ytmusic = statuses.find((s) => s.platform === 'ytmusic');

  const disconnect = async (platform: 'spotify' | 'ytmusic') => {
    setError('');
    setMessage('');
    try {
      if (platform === 'spotify') await api.disconnectSpotify();
      else await api.disconnectYTMusic();
      setMessage(`Disconnected ${platform === 'spotify' ? 'Spotify' : 'YouTube Music'}`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Disconnect failed');
    }
  };

  const startOAuth = async (platform: 'spotify' | 'ytmusic') => {
    setError('');
    try {
      const res =
        platform === 'spotify' ? await api.getSpotifyLoginUrl() : await api.getYouTubeLoginUrl();
      window.location.assign(res.auth_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Sign-in failed');
    }
  };

  const clearApiKey = () => {
    setStoredApiKey('');
    window.location.reload();
  };

  const hasApiKey = Boolean(getStoredApiKey());

  return (
    <div className="space-y-4 max-w-2xl deck-enter">
      <h1 className="font-display text-2xl font-bold tracking-tight text-ink mb-2">Settings</h1>

      {message && (
        <div className="rounded-xl border border-spotify/40 bg-[var(--spotify-soft)] px-4 py-3 text-sm font-medium text-spotify-ink">
          {message}
        </div>
      )}
      {error && (
        <div className="rounded-xl border border-yt/40 bg-[var(--yt-soft)] px-4 py-3 text-sm font-medium text-yt-ink">
          {error}
        </div>
      )}

      {/* Theme */}
      <section className="deck-card rounded-2xl p-4 sm:p-5 flex items-center justify-between gap-4">
        <span className="font-display text-base font-bold text-ink">Theme</span>
        <ThemeToggle pref={themePref} onChange={onThemeChange} />
      </section>

      {/* Spotify */}
      <section className="deck-card rounded-2xl p-4 sm:p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 rounded-full bg-spotify" aria-hidden="true" />
            <h2 className="font-display text-base font-bold text-ink">Spotify</h2>
          </div>
          <div className="inline-flex items-center gap-2 tabular-mono text-xs text-ink-soft">
            <StatusLamp tone={spotify?.connected ? 'green' : 'dim'} />
            <span>
              {spotify?.connected ? spotify.display_name || spotify.account_id || 'Connected' : 'Disconnected'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => void startOAuth('spotify')}
            className="deck-btn-spotify rounded-xl px-4 py-2 font-display text-xs font-semibold"
          >
            {spotify?.connected ? 'Reconnect Spotify' : 'Connect Spotify'}
          </button>
          {spotify?.connected && (
            <button
              type="button"
              onClick={() => void disconnect('spotify')}
              className="deck-btn rounded-xl px-3 py-2 text-xs font-semibold text-ink-soft hover:text-yt-ink"
            >
              Disconnect
            </button>
          )}
        </div>
      </section>

      {/* YouTube Music */}
      <section className="deck-card rounded-2xl p-4 sm:p-5 flex flex-wrap items-center justify-between gap-4">
        <div className="space-y-1">
          <div className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 rounded-full bg-yt" aria-hidden="true" />
            <h2 className="font-display text-base font-bold text-ink">YouTube Music</h2>
          </div>
          <div className="inline-flex items-center gap-2 tabular-mono text-xs text-ink-soft">
            <StatusLamp tone={ytmusic?.connected ? 'green' : 'dim'} />
            <span>
              {ytmusic?.connected ? ytmusic.display_name || ytmusic.account_id || 'Connected' : 'Disconnected'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => void startOAuth('ytmusic')}
            className="deck-btn-yt rounded-xl px-4 py-2 font-display text-xs font-semibold"
          >
            {ytmusic?.connected ? 'Reconnect Google' : 'Connect Google'}
          </button>
          {ytmusic?.connected && (
            <button
              type="button"
              onClick={() => void disconnect('ytmusic')}
              className="deck-btn rounded-xl px-3 py-2 text-xs font-semibold text-ink-soft hover:text-yt-ink"
            >
              Disconnect
            </button>
          )}
        </div>
      </section>

      {hasApiKey && (
        <section className="deck-card rounded-2xl p-4 sm:p-5 flex items-center justify-between gap-4">
          <div className="flex items-center gap-2">
            <DeckIcon name="lock" className="h-4 w-4 text-ink-soft" />
            <span className="font-display text-sm font-bold text-ink">Owner API Key</span>
          </div>
          <button
            type="button"
            onClick={clearApiKey}
            className="deck-btn rounded-xl px-3.5 py-2 text-xs font-semibold text-ink-soft hover:text-yt-ink"
          >
            Lock
          </button>
        </section>
      )}

      <div className="pt-2 flex items-center justify-between tabular-mono text-[11px] text-ink-muted">
        <span>AES-256-GCM</span>
        <a
          href={`${API_BASE_URL}/swagger/index.html`}
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 hover:text-ink transition"
        >
          <span>Swagger</span>
          <DeckIcon name="external" className="h-3 w-3" />
        </a>
      </div>
    </div>
  );
}
