import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import RepairControl from '../components/RepairControl';
import type {
  CredentialStatus,
  DeletionMode,
  Platform,
  Playlist,
  PlaylistLink,
  SyncDirection,
  YouTubeQuotaStatus,
} from '../api/types';

export default function DashboardPage() {
  const navigate = useNavigate();
  const [statuses, setStatuses] = useState<CredentialStatus[]>([]);
  const [links, setLinks] = useState<PlaylistLink[]>([]);
  const [spPlaylists, setSpPlaylists] = useState<Playlist[]>([]);
  const [ytPlaylists, setYtPlaylists] = useState<Playlist[]>([]);
  const [quota, setQuota] = useState<YouTubeQuotaStatus | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const didInitialLoad = useRef(false);

  // Create link form
  const [linkName, setLinkName] = useState('');
  const [spID, setSpID] = useState('');
  const [ytID, setYtID] = useState('');
  const [createOn, setCreateOn] = useState<Platform | ''>('');
  const [direction, setDirection] = useState<SyncDirection>('two_way');
  const [deletionMode, setDeletionMode] = useState<DeletionMode>('additive_only');

  // Public mirror form
  const [mirrorPlatform, setMirrorPlatform] = useState<Platform>('spotify');
  const [mirrorSource, setMirrorSource] = useState('');
  const [mirrorName, setMirrorName] = useState('');

  const load = async () => {
    setError('');
    try {
      const [st, l, q] = await Promise.all([
        api.getAuthStatus(),
        api.listLinks(),
        api.getYouTubeQuota().catch(() => null),
      ]);
      setStatuses(st);
      setLinks(l);
      if (q) setQuota(q);
      const spConnected = st.find((x) => x.platform === 'spotify')?.connected;
      const ytConnected = st.find((x) => x.platform === 'ytmusic')?.connected;
      if (spConnected) {
        api.listPlaylists('spotify').then(setSpPlaylists).catch(() => {});
      }
      if (ytConnected) {
        api.listPlaylists('ytmusic').then(setYtPlaylists).catch(() => {});
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load dashboard');
    }
  };

  useEffect(() => {
    // Avoid double-fetching YouTube playlists in React StrictMode (saves API quota).
    if (didInitialLoad.current) return;
    didInitialLoad.current = true;
    void load();
  }, []);

  const spConnected = statuses.find((x) => x.platform === 'spotify')?.connected ?? false;
  const ytConnected = statuses.find((x) => x.platform === 'ytmusic')?.connected ?? false;

  const handleCreateLink = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api.createLink({
        name: linkName || undefined,
        spotify_playlist_id: spID || undefined,
        ytmusic_playlist_id: ytID || undefined,
        create_on_platform: createOn,
        direction,
        deletion_mode: deletionMode,
      });
      setLinkName('');
      setSpID('');
      setYtID('');
      setCreateOn('');
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create link');
    } finally {
      setBusy(false);
    }
  };

  const handleMirror = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const created = await api.mirrorPublicPlaylist({
        source_platform: mirrorPlatform,
        source_playlist: mirrorSource,
        target_name: mirrorName || undefined,
      });
      setMirrorSource('');
      setMirrorName('');
      navigate(`/links/${created.id}/sync`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to mirror public playlist');
    } finally {
      setBusy(false);
    }
  };

  const toggleKeepUpdating = async (link: PlaylistLink) => {
    setError('');
    try {
      const updated = await api.updateLink(link.id, { keep_updating: !link.keep_updating });
      setLinks((prev) => prev.map((l) => (l.id === updated.id ? updated : l)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update link');
    }
  };

  const toggleDeletionMode = async (link: PlaylistLink) => {
    setError('');
    const next: DeletionMode = link.deletion_mode === 'additive_only' ? 'mirror_deletions' : 'additive_only';
    try {
      const updated = await api.updateLink(link.id, { deletion_mode: next });
      setLinks((prev) => prev.map((l) => (l.id === updated.id ? updated : l)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update deletion mode');
    }
  };

  const removeLink = async (id: string) => {
    setError('');
    try {
      await api.deleteLink(id);
      setLinks((prev) => prev.filter((l) => l.id !== id));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete link');
    }
  };

  return (
    <div className="space-y-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-white">Playlist Dashboard</h1>
          <p className="text-sm text-slate-400 mt-1">
            Link owned playlists across Spotify and YouTube Music or mirror public playlists one-way.
          </p>
        </div>
        <div className="flex items-center gap-2 text-xs">
          <span
            className={`px-2.5 py-1 rounded-full border ${
              spConnected
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                : 'border-slate-700 bg-slate-900 text-slate-400'
            }`}
          >
            Spotify: {spConnected ? 'Connected' : 'Not connected'}
          </span>
          <span
            className={`px-2.5 py-1 rounded-full border ${
              ytConnected
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                : 'border-slate-700 bg-slate-900 text-slate-400'
            }`}
          >
            YT Music: {ytConnected ? 'Connected' : 'Not connected'}
          </span>
          {quota && (
            <span
              className={`px-2.5 py-1 rounded-full border font-mono ${
                quota.remaining < 1000
                  ? 'border-amber-500/40 bg-amber-500/10 text-amber-200'
                  : 'border-slate-700 bg-slate-900 text-slate-300'
              }`}
              title={`Estimated YouTube Data API v3 units used today (${quota.day} PT). Resets at ${new Date(quota.resets_at).toLocaleString()}.`}
            >
              YT Quota: {quota.units_used.toLocaleString()} / {quota.daily_limit.toLocaleString()}
            </span>
          )}
          {(!spConnected || !ytConnected) && (
            <Link to="/settings" className="text-emerald-400 hover:underline ml-1">
              Connect accounts
            </Link>
          )}
        </div>
      </div>

      {error && (
        <div className="rounded-md border border-red-500/40 bg-red-500/10 px-4 py-3 text-sm text-red-200">
          {error}
        </div>
      )}

      <section className="space-y-3">
        <h2 className="text-lg font-medium text-white">Linked Playlists</h2>
        {links.length === 0 ? (
          <div className="rounded-lg border border-slate-800 bg-slate-900/50 p-6 text-sm text-slate-400">
            No linked playlists yet. Create a link or mirror a public playlist below.
          </div>
        ) : (
          <div className="grid gap-3">
            {links.map((link) => (
              <div
                key={link.id}
                className="rounded-lg border border-slate-800 bg-slate-900/60 p-4 flex flex-wrap items-center justify-between gap-4"
              >
                <div className="space-y-1">
                  <div className="flex items-center gap-2">
                    <span className="font-medium text-white">{link.name}</span>
                    {link.is_public_mirror ? (
                      <span className="text-xs px-2 py-0.5 rounded bg-sky-500/15 text-sky-300 border border-sky-500/30">
                        Public Mirror ({link.source_platform})
                      </span>
                    ) : (
                      <span className="text-xs px-2 py-0.5 rounded bg-slate-800 text-slate-300">
                        {link.direction.replace(/_/g, ' ')}
                      </span>
                    )}
                  </div>
                  <div className="text-xs text-slate-400">
                    Spotify: {link.spotify_playlist_id || 'Pending (created on Apply Sync)'} | YT Music: {link.ytmusic_playlist_id || 'Pending (created on Apply Sync)'}
                  </div>
                  <div className="text-xs text-slate-500">
                    Last synced: {link.last_synced_at ? new Date(link.last_synced_at).toLocaleString() : 'Never'}
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  {link.is_public_mirror ? (
                    <button
                      onClick={() => void toggleKeepUpdating(link)}
                      className={`px-3 py-1.5 rounded text-xs font-medium border transition ${
                        link.keep_updating
                          ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300'
                          : 'border-slate-700 bg-slate-800 text-slate-300'
                      }`}
                    >
                      Keep updating: {link.keep_updating ? 'ON' : 'OFF'}
                    </button>
                  ) : (
                    <button
                      onClick={() => void toggleDeletionMode(link)}
                      className="px-3 py-1.5 rounded text-xs font-medium border border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700"
                    >
                      Mode: {link.deletion_mode === 'mirror_deletions' ? 'Mirror deletions' : 'Additive only'}
                    </button>
                  )}
                  <Link
                    to={`/links/${link.id}/sync`}
                    className="px-3 py-1.5 rounded text-xs font-medium bg-emerald-600 hover:bg-emerald-500 text-white"
                  >
                    Preview Sync
                  </Link>
                  <button
                    onClick={() => void removeLink(link.id)}
                    className="px-2.5 py-1.5 rounded text-xs text-slate-400 hover:text-red-300 hover:bg-red-500/10"
                  >
                    Unlink
                  </button>
                </div>
                <RepairControl link={link} />
              </div>
            ))}
          </div>
        )}
      </section>

      <div className="grid md:grid-cols-2 gap-6">
        <form onSubmit={handleCreateLink} className="rounded-lg border border-slate-800 bg-slate-900/50 p-5 space-y-4">
          <h2 className="text-lg font-medium text-white">Link Owned Playlists</h2>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Link Name (optional)</label>
            <input
              value={linkName}
              onChange={(e) => setLinkName(e.target.value)}
              placeholder="e.g. Workout Mix"
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            />
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Spotify Playlist</label>
            <select
              value={spID}
              onChange={(e) => setSpID(e.target.value)}
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            >
              <option value="">-- Select or create on Spotify --</option>
              {spPlaylists.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} ({p.track_count})
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">YouTube Music Playlist</label>
            <select
              value={ytID}
              onChange={(e) => setYtID(e.target.value)}
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            >
              <option value="">-- Select or create on YT Music --</option>
              {ytPlaylists.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} ({p.track_count})
                </option>
              ))}
            </select>
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs text-slate-400 mb-1">Auto-create Counterpart</label>
              <select
                value={createOn}
                onChange={(e) => setCreateOn(e.target.value as Platform | '')}
                className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
              >
                <option value="">None (both exist)</option>
                <option value="ytmusic">Create on YT Music</option>
                <option value="spotify">Create on Spotify</option>
              </select>
            </div>
            <div>
              <label className="block text-xs text-slate-400 mb-1">Direction</label>
              <select
                value={direction}
                onChange={(e) => setDirection(e.target.value as SyncDirection)}
                className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
              >
                <option value="two_way">Two-way</option>
                <option value="spotify_to_ytmusic">Spotify to YT Music</option>
                <option value="ytmusic_to_spotify">YT Music to Spotify</option>
              </select>
            </div>
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Deletion Mode</label>
            <select
              value={deletionMode}
              onChange={(e) => setDeletionMode(e.target.value as DeletionMode)}
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            >
              <option value="additive_only">Additive only (never auto-delete)</option>
              <option value="mirror_deletions">Mirror deletions</option>
            </select>
          </div>

          <button
            type="submit"
            disabled={busy}
            className="w-full rounded bg-emerald-600 hover:bg-emerald-500 disabled:opacity-50 py-2 text-sm font-medium text-white"
          >
            Create Link
          </button>
        </form>

        <form onSubmit={handleMirror} className="rounded-lg border border-slate-800 bg-slate-900/50 p-5 space-y-4">
          <h2 className="text-lg font-medium text-white">Mirror Public Playlist</h2>
          <p className="text-xs text-slate-400">
            Previews a one-way mirror first; the target playlist is created only when you confirm Apply Sync. After the first sync you can toggle Keep updating on or off.
          </p>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Source Platform</label>
            <select
              value={mirrorPlatform}
              onChange={(e) => setMirrorPlatform(e.target.value as Platform)}
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            >
              <option value="spotify">Spotify (mirror into YT Music)</option>
              <option value="ytmusic">YouTube Music (mirror into Spotify)</option>
            </select>
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Public Playlist URL or ID</label>
            <input
              required
              value={mirrorSource}
              onChange={(e) => setMirrorSource(e.target.value)}
              placeholder={
                mirrorPlatform === 'spotify'
                  ? 'https://open.spotify.com/playlist/...'
                  : 'https://music.youtube.com/playlist?list=...'
              }
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            />
          </div>

          <div>
            <label className="block text-xs text-slate-400 mb-1">Target Playlist Name (optional)</label>
            <input
              value={mirrorName}
              onChange={(e) => setMirrorName(e.target.value)}
              placeholder="Defaults to source playlist name"
              className="w-full rounded bg-slate-950 border border-slate-700 px-3 py-2 text-sm"
            />
          </div>

          <button
            type="submit"
            disabled={busy}
            className="w-full rounded bg-sky-600 hover:bg-sky-500 disabled:opacity-50 py-2 text-sm font-medium text-white"
          >
            Create Mirror & Preview First Sync
          </button>
        </form>
      </div>
    </div>
  );
}
