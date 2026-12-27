import { useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import type { Platform, PlaylistLink, RepairStatus } from '../api/types';

const POLL_MS = 1500;

function summarize(st: RepairStatus): string {
  if (st.status === 'running') {
    return st.progress_total > 0
      ? `${st.message} (${st.progress_current}/${st.progress_total})`
      : st.message ?? 'Working...';
  }
  if (st.status === 'failed') {
    return `Repair failed: ${st.error}`;
  }
  const parts: string[] = [];
  if (st.tracks_moved > 0) {
    parts.push(`Moved ${st.tracks_moved} track(s)`);
  } else {
    parts.push('Order ok');
  }
  if (st.cover_updated) {
    parts.push('cover updated');
  } else if (st.cover_skipped) {
    parts.push('cover unchanged (skipped)');
  } else if (st.cover_error) {
    parts.push(`cover not updated (${st.cover_error})`);
  }
  return `${parts.join('; ')}.`;
}

export default function RepairControl({ link }: { link: PlaylistLink }) {
  const [status, setStatus] = useState<RepairStatus | null>(null);
  const [error, setError] = useState('');
  const [source, setSource] = useState<Platform>('spotify');
  const timer = useRef<number | undefined>(undefined);

  const isTwoWay = !link.is_public_mirror && link.direction === 'two_way';
  const ready = Boolean(link.spotify_playlist_id && link.ytmusic_playlist_id);

  const poll = () => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(async () => {
      try {
        const st = await api.getRepair(link.id);
        setStatus(st);
        if (st.status === 'running') poll();
      } catch (e) {
        setError(e instanceof Error ? e.message : 'Failed to load repair status');
      }
    }, POLL_MS);
  };

  useEffect(() => {
    // Resume showing a repair that is still running after navigating away and back.
    api
      .getRepair(link.id)
      .then((st) => {
        if (st.status === 'running') {
          setStatus(st);
          poll();
        }
      })
      .catch(() => {});
    return () => window.clearTimeout(timer.current);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [link.id]);

  const start = async (order: boolean, cover: boolean, force = false) => {
    setError('');
    try {
      setStatus(
        await api.startRepair(link.id, {
          source: isTwoWay ? source : undefined,
          order,
          cover,
          force,
        })
      );
      poll();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to start repair');
    }
  };

  if (!ready) return null;
  const running = status?.status === 'running';

  return (
    <div className="w-full flex flex-wrap items-center gap-2 text-xs">
      {isTwoWay && (
        <select
          value={source}
          onChange={(e) => setSource(e.target.value as Platform)}
          disabled={running}
          className="rounded border border-slate-700 bg-slate-800 px-2 py-1.5 text-slate-200"
          title="Which playlist's order and cover should be copied"
        >
          <option value="spotify">Copy from Spotify</option>
          <option value="ytmusic">Copy from YT Music</option>
        </select>
      )}
      <button
        onClick={() => void start(true, false)}
        disabled={running}
        className="px-3 py-1.5 rounded font-medium border border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700 disabled:opacity-50"
        title="Reorder target tracks to match the source playlist (50 YT quota units per moved track)"
      >
        {running ? 'Fixing...' : 'Fix order'}
      </button>
      <button
        onClick={() => void start(false, true, true)}
        disabled={running}
        className="px-3 py-1.5 rounded font-medium border border-slate-700 bg-slate-800 text-slate-200 hover:bg-slate-700 disabled:opacity-50"
        title="Re-copy the playlist cover from the source playlist (50 YT quota units)"
      >
        {running ? 'Fixing...' : 'Fix cover'}
      </button>
      {status && (
        <span className={status.status === 'failed' ? 'text-red-300' : 'text-slate-400'}>{summarize(status)}</span>
      )}
      {error && <span className="text-red-300">{error}</span>}
    </div>
  );
}
