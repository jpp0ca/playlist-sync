import { useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import type { Platform, PlaylistLink, RepairStatus } from '../api/types';
import { DeckIcon, StatusLamp } from './DeckUI';

const POLL_MS = 1500;

function summarize(st: RepairStatus): string {
  if (st.status === 'running') {
    return st.progress_total > 0
      ? `${st.message} (${st.progress_current}/${st.progress_total})`
      : st.message ?? 'Working...';
  }
  if (st.status === 'failed') {
    return st.error || 'Failed';
  }
  const parts: string[] = [];
  parts.push(st.tracks_moved > 0 ? `${st.tracks_moved} moved` : 'Order ok');
  if (st.cover_updated) parts.push('cover updated');
  else if (st.cover_skipped) parts.push('cover unchanged');
  else if (st.cover_error) parts.push(`cover: ${st.cover_error}`);
  return parts.join(' · ');
}

export default function RepairControl({ link }: { link: PlaylistLink }) {
  const [status, setStatus] = useState<RepairStatus | null>(null);
  const [error, setError] = useState('');
  const [source, setSource] = useState<Platform>('spotify');
  const [open, setOpen] = useState(false);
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
        setError(e instanceof Error ? e.message : 'Repair error');
      }
    }, POLL_MS);
  };

  useEffect(() => {
    api
      .getRepair(link.id)
      .then((st) => {
        if (st.status === 'running') {
          setStatus(st);
          setOpen(true);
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
      setError(e instanceof Error ? e.message : 'Failed');
    }
  };

  if (!ready) return null;
  const running = status?.status === 'running';

  return (
    <div className="pt-2.5 border-t border-[var(--line-subtle)]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setOpen((prev) => !prev)}
          className="inline-flex items-center gap-1.5 text-[11px] tabular-mono uppercase tracking-wider font-semibold text-ink-soft hover:text-ink transition"
          aria-expanded={open}
        >
          <DeckIcon name="wrench" className="h-3.5 w-3.5" />
          <span>Repair</span>
        </button>

        {status && (
          <span
            className={`inline-flex items-center gap-1.5 text-[11px] tabular-mono ${
              status.status === 'failed' ? 'text-yt-ink' : 'text-ink-soft'
            }`}
          >
            <StatusLamp
              tone={status.status === 'running' ? 'amber' : status.status === 'failed' ? 'red' : 'green'}
              pulse={running}
            />
            <span className="truncate max-w-[200px] sm:max-w-[300px]">{summarize(status)}</span>
          </span>
        )}
      </div>

      {open && (
        <div className="deck-tray rounded-lg p-2.5 mt-2 flex flex-wrap items-center gap-2">
          {isTwoWay && (
            <select
              value={source}
              onChange={(e) => setSource(e.target.value as Platform)}
              disabled={running}
              className="deck-input rounded-md px-2.5 py-1.5 text-xs font-medium"
            >
              <option value="spotify">Spotify</option>
              <option value="ytmusic">YT Music</option>
            </select>
          )}
          <button
            type="button"
            onClick={() => void start(true, false)}
            disabled={running}
            className="deck-btn rounded-md px-3 py-1.5 text-xs font-semibold"
          >
            {running ? '...' : 'Order'}
          </button>
          <button
            type="button"
            onClick={() => void start(false, true, true)}
            disabled={running}
            className="deck-btn rounded-md px-3 py-1.5 text-xs font-semibold"
          >
            {running ? '...' : 'Cover'}
          </button>
          {error && <span className="text-xs font-medium text-yt-ink">{error}</span>}
        </div>
      )}
    </div>
  );
}
