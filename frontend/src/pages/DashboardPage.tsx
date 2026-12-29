import { useEffect, useRef, useState } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import { CassetteLabel, DeckIcon, QuotaVuMeter, StatusLamp } from '../components/DeckUI';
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

type FilterKind = 'all' | 'two_way' | 'one_way' | 'mirror';
type DrawerTab = 'owned' | 'mirror';

const SYNCED_CACHE_KEY = 'playlist_sync_clean_ids';

function readSyncedIds(): Set<string> {
  try {
    const raw = window.sessionStorage.getItem(SYNCED_CACHE_KEY);
    if (!raw) return new Set();
    return new Set(JSON.parse(raw) as string[]);
  } catch {
    return new Set();
  }
}

function writeSyncedIds(ids: Set<string>): void {
  try {
    window.sessionStorage.setItem(SYNCED_CACHE_KEY, JSON.stringify([...ids]));
  } catch {
    // ignore storage errors
  }
}

export default function DashboardPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const [statuses, setStatuses] = useState<CredentialStatus[]>([]);
  const [links, setLinks] = useState<PlaylistLink[]>([]);
  const [spPlaylists, setSpPlaylists] = useState<Playlist[]>([]);
  const [ytPlaylists, setYtPlaylists] = useState<Playlist[]>([]);
  const [quota, setQuota] = useState<YouTubeQuotaStatus | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [filter, setFilter] = useState<FilterKind>('all');
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>('owned');
  const [confirmUnlinkId, setConfirmUnlinkId] = useState<string | null>(null);
  const [syncedIds, setSyncedIds] = useState<Set<string>>(() => readSyncedIds());
  const [justSyncedName, setJustSyncedName] = useState('');
  const didInitialLoad = useRef(false);

  const [linkName, setLinkName] = useState('');
  const [spID, setSpID] = useState('');
  const [ytID, setYtID] = useState('');
  const [createOn, setCreateOn] = useState<Platform | ''>('');
  const [direction, setDirection] = useState<SyncDirection>('two_way');
  const [deletionMode, setDeletionMode] = useState<DeletionMode>('additive_only');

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
      if (spConnected) api.listPlaylists('spotify').then(setSpPlaylists).catch(() => {});
      if (ytConnected) api.listPlaylists('ytmusic').then(setYtPlaylists).catch(() => {});
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load');
    }
  };

  useEffect(() => {
    if (didInitialLoad.current) return;
    didInitialLoad.current = true;
    void load();
  }, []);

  useEffect(() => {
    const state = location.state as { syncedLinkId?: string; syncedLinkName?: string } | null;
    if (!state?.syncedLinkId) return;
    setSyncedIds((prev) => {
      const next = new Set(prev);
      next.add(state.syncedLinkId!);
      writeSyncedIds(next);
      return next;
    });
    if (state.syncedLinkName) setJustSyncedName(state.syncedLinkName);
    navigate(location.pathname, { replace: true, state: null });
  }, [location.state, location.pathname, navigate]);

  const rescanLink = (id: string) => {
    setSyncedIds((prev) => {
      const next = new Set(prev);
      next.delete(id);
      writeSyncedIds(next);
      return next;
    });
    navigate(`/links/${id}/sync`);
  };

  const spConnected = statuses.find((x) => x.platform === 'spotify')?.connected ?? false;
  const ytConnected = statuses.find((x) => x.platform === 'ytmusic')?.connected ?? false;

  const filteredLinks = links.filter((link) => {
    if (filter === 'all') return true;
    if (filter === 'mirror') return link.is_public_mirror;
    if (filter === 'two_way') return !link.is_public_mirror && link.direction === 'two_way';
    return !link.is_public_mirror && link.direction !== 'two_way';
  });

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
      setDrawerOpen(false);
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
      setDrawerOpen(false);
      navigate(`/links/${created.id}/sync`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to mirror');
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
      setError(err instanceof Error ? err.message : 'Update failed');
    }
  };

  const toggleDeletionMode = async (link: PlaylistLink) => {
    setError('');
    const next: DeletionMode = link.deletion_mode === 'additive_only' ? 'mirror_deletions' : 'additive_only';
    try {
      const updated = await api.updateLink(link.id, { deletion_mode: next });
      setLinks((prev) => prev.map((l) => (l.id === updated.id ? updated : l)));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Update failed');
    }
  };

  const removeLink = async (id: string) => {
    setError('');
    try {
      await api.deleteLink(id);
      setLinks((prev) => prev.filter((l) => l.id !== id));
      setConfirmUnlinkId(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Delete failed');
    }
  };

  return (
    <div className="space-y-5 deck-enter">
      {/* Compact LCD Console */}
      <section className="deck-lcd rounded-2xl p-4 sm:p-5 grid gap-4 md:grid-cols-[1.2fr_1fr] md:items-center">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3 text-[11px] tabular-mono">
            <span className="inline-flex items-center gap-1.5 text-lcd-text">
              <StatusLamp tone={spConnected ? 'green' : 'dim'} />
              <span>SP</span>
            </span>
            <span className="inline-flex items-center gap-1.5 text-lcd-text">
              <StatusLamp tone={ytConnected ? 'green' : 'dim'} />
              <span>YT</span>
            </span>
            {justSyncedName && (
              <span className="inline-flex items-center gap-1.5 text-lcd-green truncate max-w-[180px]">
                <StatusLamp tone="green" />
                <span className="truncate">{justSyncedName}</span>
              </span>
            )}
            {(!spConnected || !ytConnected) && (
              <Link to="/settings" className="text-lcd-amber hover:underline">
                Connect
              </Link>
            )}
          </div>

          <button
            type="button"
            onClick={() => {
              setDrawerTab('owned');
              setDrawerOpen(true);
            }}
            className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 font-display text-xs font-semibold"
          >
            <DeckIcon name="plus" className="h-3.5 w-3.5" />
            <span>Load Tape</span>
          </button>
        </div>

        <div className="md:border-l md:border-[var(--lcd-line)] md:pl-5">
          {quota ? <QuotaVuMeter quota={quota} /> : <div className="tabular-mono text-[11px] text-lcd-dim">YT Quota --</div>}
        </div>
      </section>

      {error && (
        <div className="rounded-xl border border-yt/40 bg-[var(--yt-soft)] px-4 py-3 text-sm font-medium text-yt-ink flex items-start gap-2">
          <DeckIcon name="alert" className="h-4 w-4 shrink-0 mt-0.5" />
          <span>{error}</span>
        </div>
      )}

      {/* Filter Bank */}
      <div className="deck-tray rounded-xl p-1 inline-flex flex-wrap gap-1" role="tablist" aria-label="Filter playlists">
        {(
          [
            ['all', 'All'],
            ['two_way', 'Two-way'],
            ['one_way', 'One-way'],
            ['mirror', 'Mirrors'],
          ] as [FilterKind, string][]
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={filter === id}
            onClick={() => setFilter(id)}
            className={`px-3 py-1.5 rounded-lg text-xs font-display font-semibold transition ${
              filter === id ? 'deck-btn-dark' : 'text-ink-soft hover:text-ink'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* Cassette Grid */}
      {filteredLinks.length === 0 ? (
        <div className="deck-card rounded-2xl p-8 text-center space-y-3">
          <p className="font-display text-base font-semibold text-ink">No tapes</p>
          {links.length === 0 && (
            <button
              type="button"
              onClick={() => setDrawerOpen(true)}
              className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-4 py-2 font-display text-xs font-semibold"
            >
              <DeckIcon name="plus" className="h-3.5 w-3.5" />
              <span>Load Tape</span>
            </button>
          )}
        </div>
      ) : (
        <div className="grid gap-4 md:grid-cols-2">
          {filteredLinks.map((link, idx) => {
            const confirming = confirmUnlinkId === link.id;
            const pendingTarget = !link.spotify_playlist_id || !link.ytmusic_playlist_id;
            const isSynced = syncedIds.has(link.id);
            return (
              <article
                key={link.id}
                className={`group deck-card rounded-2xl p-3.5 sm:p-4 flex flex-col gap-3 ${
                  isSynced ? 'border-spotify shadow-[0_0_0_1px_var(--spotify),0_0_20px_rgba(52,161,101,0.16)]' : ''
                }`}
              >
                <CassetteLabel link={link} phase={idx} />

                <div className="space-y-1">
                  <div className="flex items-start justify-between gap-2">
                    <h2 className="font-display text-lg font-bold tracking-tight text-ink leading-snug break-words">
                      {link.name}
                    </h2>
                    {pendingTarget && (
                      <span className="tabular-mono shrink-0 text-[10px] font-semibold uppercase px-2 py-0.5 rounded-md bg-[var(--orange-soft)] text-orange-ink border border-orange/30">
                        Pending
                      </span>
                    )}
                  </div>
                  <div className="tabular-mono text-[10.5px] text-ink-muted">
                    Last sync: {link.last_synced_at ? new Date(link.last_synced_at).toLocaleString() : 'Never'}
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
                  {link.is_public_mirror ? (
                    <button
                      type="button"
                      onClick={() => void toggleKeepUpdating(link)}
                      className="inline-flex items-center gap-2 text-left"
                      role="switch"
                      aria-checked={link.keep_updating}
                    >
                      <span className={`rocker-track ${link.keep_updating ? 'is-on' : ''}`}>
                        <span className="rocker-thumb" />
                      </span>
                      <span className="tabular-mono text-[11px] font-semibold text-ink">
                        Auto-update
                      </span>
                    </button>
                  ) : (
                    <button
                      type="button"
                      onClick={() => void toggleDeletionMode(link)}
                      className="inline-flex items-center gap-2 text-left"
                      role="switch"
                      aria-checked={link.deletion_mode === 'mirror_deletions'}
                    >
                      <span className={`rocker-track ${link.deletion_mode === 'mirror_deletions' ? 'is-warn' : ''}`}>
                        <span className="rocker-thumb" />
                      </span>
                      <span className="tabular-mono text-[11px] font-semibold text-ink">
                        {link.deletion_mode === 'mirror_deletions' ? 'Mirror deletions' : 'Additive'}
                      </span>
                    </button>
                  )}

                  <div className="flex items-center gap-2">
                    {confirming ? (
                      <>
                        <button
                          type="button"
                          onClick={() => void removeLink(link.id)}
                          className="deck-btn-yt px-2.5 py-1.5 rounded-lg text-xs font-semibold"
                        >
                          Confirm
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmUnlinkId(null)}
                          className="deck-btn px-2.5 py-1.5 rounded-lg text-xs font-semibold"
                        >
                          Cancel
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmUnlinkId(link.id)}
                        className="px-2.5 py-1.5 rounded-lg text-xs font-medium text-ink-muted hover:text-yt-ink hover:bg-[var(--yt-soft)] transition"
                      >
                        Eject
                      </button>
                    )}

                    {isSynced ? (
                      <div className="inline-flex items-center gap-1.5">
                        <span className="inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 bg-[var(--spotify-soft)] border border-spotify/40 text-spotify-ink tabular-mono text-xs font-semibold">
                          <DeckIcon name="check" className="h-3.5 w-3.5" />
                          <span>In sync</span>
                        </span>
                        <button
                          type="button"
                          onClick={() => rescanLink(link.id)}
                          aria-label={`Re-scan ${link.name}`}
                          title="Re-scan"
                          className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink group/refresh"
                        >
                          <DeckIcon name="refresh" className="h-3.5 w-3.5 transition-transform duration-300 group-hover/refresh:rotate-180" />
                        </button>
                      </div>
                    ) : (
                      <button
                        type="button"
                        onClick={() => rescanLink(link.id)}
                        className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 font-display text-xs font-semibold"
                      >
                        <span>Preview</span>
                        <DeckIcon name="arrow" className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </div>

                <RepairControl link={link} />
              </article>
            );
          })}
        </div>
      )}

      {/* Load Tape Drawer / Mobile Sheet */}
      {drawerOpen && (
        <div
          className="fixed inset-0 z-40 flex items-end md:items-start md:pt-20 justify-center p-0 md:p-4 backdrop-blur-[2px]"
          style={{ background: 'var(--backdrop)' }}
          role="dialog"
          aria-modal="true"
          aria-label="Load tape"
          onClick={(e) => {
            if (e.target === e.currentTarget) setDrawerOpen(false);
          }}
        >
          <div className="drawer-in deck-shell w-full md:max-w-lg rounded-t-2xl md:rounded-2xl p-5 sm:p-6 space-y-5 max-h-[90vh] overflow-y-auto">
            <div className="flex items-center justify-between gap-4">
              <h2 className="font-display text-xl font-bold text-ink">
                {drawerTab === 'owned' ? 'Link Playlists' : 'Mirror Public'}
              </h2>
              <button
                type="button"
                onClick={() => setDrawerOpen(false)}
                className="deck-btn rounded-lg p-1.5 text-ink-soft hover:text-ink"
                aria-label="Close"
              >
                <DeckIcon name="close" className="h-4 w-4" />
              </button>
            </div>

            <div className="deck-tray rounded-xl p-1 grid grid-cols-2 gap-1">
              <button
                type="button"
                onClick={() => setDrawerTab('owned')}
                className={`py-2 rounded-lg font-display text-xs font-semibold transition ${
                  drawerTab === 'owned' ? 'deck-btn-dark' : 'text-ink-soft'
                }`}
              >
                Owned
              </button>
              <button
                type="button"
                onClick={() => setDrawerTab('mirror')}
                className={`py-2 rounded-lg font-display text-xs font-semibold transition ${
                  drawerTab === 'mirror' ? 'deck-btn-dark' : 'text-ink-soft'
                }`}
              >
                Public Mirror
              </button>
            </div>

            {drawerTab === 'owned' ? (
              <form onSubmit={(e) => void handleCreateLink(e)} className="space-y-4">
                <input
                  value={linkName}
                  onChange={(e) => setLinkName(e.target.value)}
                  placeholder="Name (optional)"
                  className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                />

                <div>
                  <label className="block tabular-mono text-[10px] uppercase tracking-wider text-ink-soft mb-1">
                    Spotify
                  </label>
                  <select
                    value={spID}
                    onChange={(e) => setSpID(e.target.value)}
                    className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                  >
                    <option value="">None / create</option>
                    {spPlaylists.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} ({p.track_count})
                      </option>
                    ))}
                  </select>
                </div>

                <div>
                  <label className="block tabular-mono text-[10px] uppercase tracking-wider text-ink-soft mb-1">
                    YouTube Music
                  </label>
                  <select
                    value={ytID}
                    onChange={(e) => setYtID(e.target.value)}
                    className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                  >
                    <option value="">None / create</option>
                    {ytPlaylists.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} ({p.track_count})
                      </option>
                    ))}
                  </select>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <select
                    value={createOn}
                    onChange={(e) => setCreateOn(e.target.value as Platform | '')}
                    className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                    aria-label="Auto-create counterpart"
                  >
                    <option value="">Auto-create: None</option>
                    <option value="ytmusic">Create on YT</option>
                    <option value="spotify">Create on Spotify</option>
                  </select>
                  <select
                    value={direction}
                    onChange={(e) => setDirection(e.target.value as SyncDirection)}
                    className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                    aria-label="Direction"
                  >
                    <option value="two_way">Two-way</option>
                    <option value="spotify_to_ytmusic">Spotify to YT</option>
                    <option value="ytmusic_to_spotify">YT to Spotify</option>
                  </select>
                </div>

                <select
                  value={deletionMode}
                  onChange={(e) => setDeletionMode(e.target.value as DeletionMode)}
                  className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                  aria-label="Deletion mode"
                >
                  <option value="additive_only">Additive only</option>
                  <option value="mirror_deletions">Mirror deletions</option>
                </select>

                <button
                  type="submit"
                  disabled={busy}
                  className="deck-btn-orange w-full rounded-xl py-2.5 font-display text-sm font-semibold"
                >
                  {busy ? 'Creating...' : 'Create Link'}
                </button>
              </form>
            ) : (
              <form onSubmit={(e) => void handleMirror(e)} className="space-y-4">
                <select
                  value={mirrorPlatform}
                  onChange={(e) => setMirrorPlatform(e.target.value as Platform)}
                  className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                  aria-label="Source platform"
                >
                  <option value="spotify">Spotify to YT Music</option>
                  <option value="ytmusic">YT Music to Spotify</option>
                </select>

                <input
                  required
                  value={mirrorSource}
                  onChange={(e) => setMirrorSource(e.target.value)}
                  placeholder={
                    mirrorPlatform === 'spotify'
                      ? 'https://open.spotify.com/playlist/...'
                      : 'https://music.youtube.com/playlist?list=...'
                  }
                  className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                />

                <input
                  value={mirrorName}
                  onChange={(e) => setMirrorName(e.target.value)}
                  placeholder="Target name (optional)"
                  className="deck-input w-full rounded-lg px-3 py-2 text-sm"
                />

                <button
                  type="submit"
                  disabled={busy}
                  className="deck-btn-orange w-full rounded-xl py-2.5 font-display text-sm font-semibold"
                >
                  {busy ? 'Creating...' : 'Mirror & Preview'}
                </button>
              </form>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
