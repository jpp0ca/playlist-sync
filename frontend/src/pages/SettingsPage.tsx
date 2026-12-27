import { useEffect, useState } from 'react';
import { api, getStoredApiKey, setStoredApiKey } from '../api/client';
import type { CredentialStatus } from '../api/types';

export default function SettingsPage() {
  const [statuses, setStatuses] = useState<CredentialStatus[]>([]);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const load = async () => {
    try {
      setStatuses(await api.getAuthStatus());
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load connection status');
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
      if (platform === 'spotify') {
        await api.disconnectSpotify();
      } else {
        await api.disconnectYTMusic();
      }
      setMessage(`Disconnected ${platform === 'spotify' ? 'Spotify' : 'YouTube Music'}.`);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : `Failed to disconnect ${platform}`);
    }
  };

  const startOAuth = async (platform: 'spotify' | 'ytmusic') => {
    setError('');
    try {
      const res =
        platform === 'spotify' ? await api.getSpotifyLoginUrl() : await api.getYouTubeLoginUrl();
      window.location.assign(res.auth_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : `Failed to start ${platform} sign-in`);
    }
  };

  const clearApiKey = () => {
    setStoredApiKey('');
    window.location.reload();
  };

  const hasApiKey = Boolean(getStoredApiKey());

  return (
    <div className="space-y-6 max-w-3xl">
      <div>
        <h1 className="text-2xl font-semibold text-white">Platform Settings</h1>
        <p className="text-sm text-slate-400 mt-1">
          Sign in with OAuth2 on both platforms. Tokens are encrypted with AES-256-GCM before being stored in PostgreSQL.
        </p>
      </div>

      {message && (
        <div className="rounded-md border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200">
          {message}
        </div>
      )}
      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {error}
        </div>
      )}

      <section className="rounded-lg border border-slate-800 bg-slate-900/50 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-lg font-medium text-white">Spotify (OAuth2 Authorization Code)</h2>
            <p className="text-xs text-slate-400 mt-1">
              {spotify?.connected
                ? `Connected${spotify.display_name ? ` as ${spotify.display_name}` : ''}${spotify.account_id ? ` (${spotify.account_id})` : ''}`
                : 'Not connected yet.'}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => void startOAuth('spotify')}
              className="px-4 py-2 rounded bg-emerald-600 hover:bg-emerald-500 text-sm font-medium text-white"
            >
              {spotify?.connected ? 'Reconnect Spotify' : 'Connect Spotify'}
            </button>
            {spotify?.connected && (
              <button
                onClick={() => void disconnect('spotify')}
                className="px-3 py-2 rounded border border-slate-700 text-xs text-slate-300 hover:text-red-300"
              >
                Disconnect
              </button>
            )}
          </div>
        </div>
      </section>

      <section className="rounded-lg border border-slate-800 bg-slate-900/50 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h2 className="text-lg font-medium text-white">YouTube Music (Google OAuth2)</h2>
            <p className="text-xs text-slate-400 mt-1">
              {ytmusic?.connected
                ? `Connected${ytmusic.display_name ? ` as ${ytmusic.display_name}` : ''}${ytmusic.account_id ? ` (${ytmusic.account_id})` : ''}`
                : 'Not connected yet. Uses official Google sign-in for playlist access; song search runs unauthenticated.'}
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => void startOAuth('ytmusic')}
              className="px-4 py-2 rounded bg-sky-600 hover:bg-sky-500 text-sm font-medium text-white"
            >
              {ytmusic?.connected ? 'Reconnect Google' : 'Connect Google'}
            </button>
            {ytmusic?.connected && (
              <button
                onClick={() => void disconnect('ytmusic')}
                className="px-3 py-2 rounded border border-slate-700 text-xs text-slate-300 hover:text-red-300"
              >
                Disconnect
              </button>
            )}
          </div>
        </div>
      </section>

      {hasApiKey && (
        <section className="rounded-lg border border-slate-800 bg-slate-900/50 p-5 flex items-center justify-between gap-4">
          <div>
            <h2 className="text-sm font-medium text-white">Owner API Key</h2>
            <p className="text-xs text-slate-400 mt-1">
              Stored in this browser&apos;s local storage to unlock protected API requests.
            </p>
          </div>
          <button
            onClick={clearApiKey}
            className="px-3 py-2 rounded border border-slate-700 text-xs text-slate-300 hover:text-red-300"
          >
            Lock / Clear Key
          </button>
        </section>
      )}
    </div>
  );
}
