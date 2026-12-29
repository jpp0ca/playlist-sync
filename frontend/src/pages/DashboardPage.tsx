import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import {
  ACTIVE_SYNC_STATUSES,
  CassetteLabel,
  CassetteSkeleton,
  DeckIcon,
  hasPendingOps,
  latestRunByLink,
  QuotaVuMeter,
  StatusLamp,
} from '../components/DeckUI';
import RepairControl from '../components/RepairControl';
import type {
  CredentialStatus,
  DeletionMode,
  Platform,
  Playlist,
  PlaylistLink,
  SyncDirection,
  SyncRun,
  YouTubeQuotaStatus,
} from '../api/types';

type FilterKind = 'all' | 'two_way' | 'one_way' | 'mirror';
type DrawerTab = 'owned' | 'mirror';

interface DeckCache {
  statuses: CredentialStatus[];
  links: PlaylistLink[];
  runs: SyncRun[];
  quota: YouTubeQuotaStatus | null;
  spPlaylists: Playlist[];
  ytPlaylists: Playlist[];
}

// In-memory cache so navigating back to Deck never flashes empty cards.
let deckCache: DeckCache | null = null;

export default function DashboardPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const [statuses, setStatuses] = useState<CredentialStatus[]>(() => deckCache?.statuses ?? []);
  const [links, setLinks] = useState<PlaylistLink[]>(() => deckCache?.links ?? []);
  const [runs, setRuns] = useState<SyncRun[]>(() => deckCache?.runs ?? []);
  const [spPlaylists, setSpPlaylists] = useState<Playlist[]>(() => deckCache?.spPlaylists ?? []);
  const [ytPlaylists, setYtPlaylists] = useState<Playlist[]>(() => deckCache?.ytPlaylists ?? []);
  const [quota, setQuota] = useState<YouTubeQuotaStatus | null>(() => deckCache?.quota ?? null);
  const [loading, setLoading] = useState(() => deckCache === null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [filter, setFilter] = useState<FilterKind>('all');
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>('owned');
  const [confirmUnlinkId, setConfirmUnlinkId] = useState<string | null>(null);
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

  const updateCache = (patch: Partial<DeckCache>) => {
    deckCache = {
      statuses: patch.statuses ?? deckCache?.statuses ?? statuses,
      links: patch.links ?? deckCache?.links ?? links,
      runs: patch.runs ?? deckCache?.runs ?? runs,
      quota: patch.quota !== undefined ? patch.quota : (deckCache?.quota ?? quota),
      spPlaylists: patch.spPlaylists ?? deckCache?.spPlaylists ?? spPlaylists,
      ytPlaylists: patch.ytPlaylists ?? deckCache?.ytPlaylists ?? ytPlaylists,
    };
  };

  const load = async (fetchPlaylists = true) => {
    setError('');
    try {
      const [st, l, r, q] = await Promise.all([
        api.getAuthStatus(),
        api.listLinks(),
        api.listSyncRuns().catch(() => [] as SyncRun[]),
        api.getYouTubeQuota().catch(() => null),
      ]);
      setStatuses(st);
      setLinks(l);
      setRuns(r);
      if (q) setQuota(q);
      updateCache({ statuses: st, links: l, runs: r, quota: q ?? quota });

      if (fetchPlaylists) {
        const spConnected = st.find((x) => x.platform === 'spotify')?.connected;
        const ytConnected = st.find((x) => x.platform === 'ytmusic')?.connected;
        if (spConnected && (deckCache?.spPlaylists.length ?? 0) === 0) {
          api.listPlaylists('spotify').then((list) => {
            setSpPlaylists(list);
            updateCache({ spPlaylists: list });
          }).catch(() => {});
        }
        if (ytConnected && (deckCache?.ytPlaylists.length ?? 0) === 0) {
          api.listPlaylists('ytmusic').then((list) => {
            setYtPlaylists(list);
            updateCache({ ytPlaylists: list });
          }).catch(() => {});
        }
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to load');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (didInitialLoad.current) return;
    didInitialLoad.current = true;
    void load(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const state = location.state as { syncedLinkName?: string } | null;
    if (!state?.syncedLinkName) return;
    setJustSyncedName(state.syncedLinkName);
    navigate(location.pathname, { replace: true, state: null });
  }, [location.state, location.pathname, navigate]);

  const hasActiveRun = runs.some((r) => ACTIVE_SYNC_STATUSES.has(r.status));

  // Refresh sync run statuses silently while any background job is running.
  useEffect(() => {
    if (!hasActiveRun) return;
    const id = window.setInterval(() => {
      api.listSyncRuns().then((next) => {
        setRuns(next);
        updateCache({ runs: next });
      }).catch(() => {});
    }, 2500);
    return () => window.clearInterval(id);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasActiveRun]);

  const spConnected = statuses.find((x) => x.platform === 'spotify')?.connected ?? false;
  const ytConnected = statuses.find((x) => x.platform === 'ytmusic')?.connected ?? false;
  const latestMap = latestRunByLink(runs);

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
      const created = await api.createLink({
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
      const nextLinks = [created, ...links];
      setLinks(nextLinks);
      updateCache({ links: nextLinks });
      navigate(`/links/${created.id}/sync`);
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
      const nextLinks = [created, ...links];
      setLinks(nextLinks);
      updateCache({ links: nextLinks });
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
      const nextLinks = links.map((l) => (l.id === updated.id ? updated : l));
      setLinks(nextLinks);
      updateCache({ links: nextLinks });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Update failed');
    }
  };

  const toggleDeletionMode = async (link: PlaylistLink) => {
    setError('');
    const next: DeletionMode = link.deletion_mode === 'additive_only' ? 'mirror_deletions' : 'additive_only';
    try {
      const updated = await api.updateLink(link.id, { deletion_mode: next });
      const nextLinks = links.map((l) => (l.id === updated.id ? updated : l));
      setLinks(nextLinks);
      updateCache({ links: nextLinks });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Update failed');
    }
  };

  const removeLink = async (id: string) => {
    setError('');
    try {
      await api.deleteLink(id);
      const nextLinks = links.filter((l) => l.id !== id);
      setLinks(nextLinks);
      updateCache({ links: nextLinks });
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
              <StatusLamp tone={loading ? 'dim' : spConnected ? 'green' : 'dim'} />
              <span>SP</span>
            </span>
            <span className="inline-flex items-center gap-1.5 text-lcd-text">
              <StatusLamp tone={loading ? 'dim' : ytConnected ? 'green' : 'dim'} />
              <span>YT</span>
            </span>
            {justSyncedName && (
              <span className="inline-flex items-center gap-1.5 text-lcd-green truncate max-w-[180px]">
                <StatusLamp tone="green" />
                <span className="truncate">{justSyncedName}</span>
              </span>
            )}
            {!loading && (!spConnected || !ytConnected) && (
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
          {loading ? (
            <div className="space-y-2" aria-hidden="true">
              <div className="h-3 w-28 rounded bg-[#232923]" />
              <div className="h-2.5 w-full rounded bg-[#232923]" />
            </div>
          ) : quota ? (
            <QuotaVuMeter quota={quota} />
          ) : (
            <div className="tabular-mono text-[11px] text-lcd-dim">YT Quota --</div>
          )}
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

      {/* Cassette Grid / Skeleton Loading */}
      {loading ? (
        <div className="grid gap-4 md:grid-cols-2" aria-label="Loading playlists">
          <CassetteSkeleton />
          <CassetteSkeleton />
          <CassetteSkeleton />
        </div>
      ) : filteredLinks.length === 0 ? (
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
            const latest = latestMap.get(link.id);
            const isActive = latest ? ACTIVE_SYNC_STATUSES.has(latest.status) : false;
            const hasPendingReview = latest && latest.status === 'preview' && hasPendingOps(latest);
            const isSynced =
              latest && (latest.status === 'applied' || (latest.status === 'preview' && !hasPendingOps(latest)));
            const isFailed = latest?.status === 'failed';

            return (
              <article
                key={link.id}
                className={`group deck-card rounded-2xl p-3.5 sm:p-4 flex flex-col gap-3 ${
                  isSynced ? 'border-spotify shadow-[0_0_0_1px_var(--spotify),0_0_20px_rgba(52,161,101,0.16)]' : ''
                }`}
              >
                <CassetteLabel link={link} spinning={isActive} phase={idx} />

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

                    {isActive && latest ? (
                      <Link
                        to={`/sync-runs/${latest.id}`}
                        className="deck-lcd inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 tabular-mono text-xs font-semibold text-lcd-amber"
                      >
                        <StatusLamp tone="amber" pulse />
                        <span>
                          {latest.progress_total > 0
                            ? `${latest.progress_current}/${latest.progress_total}`
                            : 'Syncing'}
                        </span>
                      </Link>
                    ) : hasPendingReview && latest ? (
                      <div className="inline-flex items-center gap-1.5">
                        <Link
                          to={`/sync-runs/${latest.id}`}
                          className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 font-display text-xs font-semibold"
                        >
                          <span>Review</span>
                          <DeckIcon name="arrow" className="h-3.5 w-3.5" />
                        </Link>
                        <Link
                          to={`/links/${link.id}/sync`}
                          aria-label={`Re-scan ${link.name}`}
                          title="Re-scan"
                          className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink group/refresh"
                        >
                          <DeckIcon name="refresh" className="h-3.5 w-3.5 transition-transform duration-300 group-hover/refresh:rotate-180" />
                        </Link>
                      </div>
                    ) : isSynced ? (
                      <div className="inline-flex items-center gap-1.5">
                        <span className="inline-flex items-center gap-1.5 rounded-xl px-3 py-1.5 bg-[var(--spotify-soft)] border border-spotify/40 text-spotify-ink tabular-mono text-xs font-semibold">
                          <DeckIcon name="check" className="h-3.5 w-3.5" />
                          <span>In sync</span>
                        </span>
                        <Link
                          to={`/links/${link.id}/sync`}
                          aria-label={`Re-scan ${link.name}`}
                          title="Re-scan"
                          className="deck-btn rounded-xl p-2 text-ink-soft hover:text-ink group/refresh"
                        >
                          <DeckIcon name="refresh" className="h-3.5 w-3.5 transition-transform duration-300 group-hover/refresh:rotate-180" />
                        </Link>
                      </div>
                    ) : isFailed ? (
                      <Link
                        to={`/links/${link.id}/sync`}
                        className="deck-btn-yt inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 font-display text-xs font-semibold"
                      >
                        <DeckIcon name="refresh" className="h-3.5 w-3.5" />
                        <span>Retry</span>
                      </Link>
                    ) : (
                      <Link
                        to={`/links/${link.id}/sync`}
                        className="deck-btn-orange inline-flex items-center gap-1.5 rounded-xl px-3.5 py-1.5 font-display text-xs font-semibold"
                      >
                        <span>Preview</span>
                        <DeckIcon name="arrow" className="h-3.5 w-3.5" />
                      </Link>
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
      {drawerOpen && createPortal(
        <div
          className="fixed inset-0 z-50 flex items-end md:items-start md:pt-20 justify-center p-0 md:p-4 backdrop-blur-[2px]"
          style={{ background: 'var(--backdrop)' }}
          role="dialog"
          aria-modal="true"
          aria-label="Load tape"
          onClick={(e) => {
            if (e.target === e.currentTarget) setDrawerOpen(false);
          }}
        >
          <div className="drawer-in deck-shell w-full md:max-w-lg rounded-t-2xl md:rounded-2xl p-5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] sm:p-6 space-y-5 max-h-[90dvh] overflow-y-auto">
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
                  {busy ? 'Creating...' : 'Create & Preview'}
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
        </div>,
        document.body
      )}
    </div>
  );
}
