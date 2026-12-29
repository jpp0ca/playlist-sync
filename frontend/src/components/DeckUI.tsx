import { useEffect, useState } from 'react';
import type { PlaylistLink, SyncRun, YouTubeQuotaStatus } from '../api/types';

export const ACTIVE_SYNC_STATUSES = new Set([
  'preview_queued',
  'preview_running',
  'apply_queued',
  'applying',
]);

export function hasPendingOps(run: SyncRun): boolean {
  const s = run.summary;
  const total =
    s.added_to_spotify +
    s.removed_from_spotify +
    s.added_to_ytmusic +
    s.removed_from_ytmusic +
    s.conflicts +
    s.unmatched;
  return total > 0 || (run.items?.length ?? 0) > 0;
}

export function latestRunByLink(runs: SyncRun[]): Map<string, SyncRun> {
  const map = new Map<string, SyncRun>();
  for (const run of runs) {
    const existing = map.get(run.link_id);
    if (!existing || new Date(run.created_at).getTime() > new Date(existing.created_at).getTime()) {
      map.set(run.link_id, run);
    }
  }
  return map;
}

export function CassetteSkeleton() {
  return (
    <div className="deck-card rounded-2xl p-3.5 sm:p-4 flex flex-col gap-3" aria-hidden="true">
      <div className="skeleton h-[76px] w-full rounded-lg" />
      <div className="space-y-2">
        <div className="skeleton h-5 w-2/3 rounded-md" />
        <div className="skeleton h-3 w-1/2 rounded-md" />
      </div>
      <div className="flex items-center justify-between gap-3 pt-1">
        <div className="skeleton h-6 w-28 rounded-full" />
        <div className="skeleton h-8 w-24 rounded-xl" />
      </div>
      <div className="pt-2.5 border-t border-[var(--line-subtle)]">
        <div className="skeleton h-3.5 w-16 rounded-md" />
      </div>
    </div>
  );
}

export type ThemePref = 'light' | 'system' | 'dark';

const THEME_KEY = 'playlist_sync_theme';

export function useTheme(): [ThemePref, (pref: ThemePref) => void] {
  const [pref, setPref] = useState<ThemePref>(() => {
    try {
      const saved = window.localStorage.getItem(THEME_KEY);
      if (saved === 'light' || saved === 'dark' || saved === 'system') return saved;
    } catch {
      // ignore storage errors
    }
    return 'system';
  });

  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const apply = () => {
      const dark = pref === 'dark' || (pref === 'system' && mq.matches);
      document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light');
      const meta = document.querySelector('meta[name="theme-color"]');
      if (meta) meta.setAttribute('content', dark ? '#1D1C19' : '#E8E4DC');
    };
    apply();
    try {
      window.localStorage.setItem(THEME_KEY, pref);
    } catch {
      // ignore storage errors
    }
    if (pref === 'system') {
      mq.addEventListener('change', apply);
      return () => mq.removeEventListener('change', apply);
    }
    return undefined;
  }, [pref]);

  return [pref, setPref];
}

export function ThemeToggle({
  pref,
  onChange,
  compact = false,
}: {
  pref: ThemePref;
  onChange: (next: ThemePref) => void;
  compact?: boolean;
}) {
  const items: { id: ThemePref; label: string }[] = [
    { id: 'light', label: 'Light' },
    { id: 'system', label: 'Auto' },
    { id: 'dark', label: 'Dark' },
  ];

  return (
    <div className="deck-tray inline-flex items-center gap-0.5 rounded-[10px] p-[3px]" role="group" aria-label="Theme">
      {items.map((item) => {
        const active = pref === item.id;
        return (
          <button
            key={item.id}
            type="button"
            onClick={() => onChange(item.id)}
            title={item.label}
            aria-label={item.label}
            aria-pressed={active}
            className={`inline-flex items-center gap-1 rounded-[7px] px-2 py-1.5 text-[10px] tabular-mono uppercase font-semibold transition ${
              active ? 'bg-[var(--active-bg)] text-[var(--active-ink)]' : 'text-ink-soft hover:text-ink'
            }`}
          >
            {item.id === 'light' && (
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <circle cx="12" cy="12" r="4" />
                <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
              </svg>
            )}
            {item.id === 'system' && (
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <rect x="3" y="4" width="18" height="12" rx="2" />
                <path d="M8 20h8M12 16v4" />
              </svg>
            )}
            {item.id === 'dark' && (
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
                <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
              </svg>
            )}
            {!compact && <span className="hidden sm:inline">{item.label}</span>}
          </button>
        );
      })}
    </div>
  );
}

export function CassetteMark({ className = 'h-7 w-10', spinning = false }: { className?: string; spinning?: boolean }) {
  return (
    <svg viewBox="0 0 64 42" fill="none" className={className} aria-hidden="true">
      <rect x="2" y="2" width="60" height="38" rx="6" style={{ fill: 'var(--keycap)', stroke: 'var(--ink)' }} strokeWidth="3.2" />
      <rect x="7" y="7" width="50" height="9" rx="2" style={{ fill: 'var(--orange)' }} />
      <rect x="7" y="16" width="50" height="14" rx="2.5" style={{ fill: 'var(--lcd-bg-bot)' }} />
      <g className={spinning ? 'reel-spin' : ''}>
        <circle cx="21" cy="23" r="4.6" fill="#E8E4DC" />
        <circle cx="21" cy="23" r="1.8" style={{ fill: 'var(--spotify)' }} />
        <line x1="21" y1="18.6" x2="21" y2="20.6" stroke="#1E221E" strokeWidth="1.2" />
        <line x1="21" y1="25.4" x2="21" y2="27.4" stroke="#1E221E" strokeWidth="1.2" />
      </g>
      <g className={spinning ? 'reel-spin' : ''}>
        <circle cx="43" cy="23" r="4.6" fill="#E8E4DC" />
        <circle cx="43" cy="23" r="1.8" style={{ fill: 'var(--yt)' }} />
        <line x1="43" y1="18.6" x2="43" y2="20.6" stroke="#1E221E" strokeWidth="1.2" />
        <line x1="43" y1="25.4" x2="43" y2="27.4" stroke="#1E221E" strokeWidth="1.2" />
      </g>
      <rect x="28" y="21" width="8" height="4" rx="1" style={{ fill: 'var(--lcd-amber)' }} opacity="0.9" />
      <path d="M16 40L19 34.5H45L48 40H16Z" style={{ fill: 'var(--tray)', stroke: 'var(--ink)' }} strokeWidth="2.4" strokeLinejoin="round" />
    </svg>
  );
}

export function StatusLamp({
  tone,
  pulse = false,
}: {
  tone: 'green' | 'amber' | 'red' | 'dim';
  pulse?: boolean;
}) {
  const colorClass =
    tone === 'green'
      ? 'bg-lcd-green shadow-[0_0_6px_var(--lcd-green)]'
      : tone === 'amber'
        ? 'bg-lcd-amber shadow-[0_0_6px_var(--lcd-amber)]'
        : tone === 'red'
          ? 'bg-lcd-red shadow-[0_0_6px_var(--lcd-red)]'
          : 'bg-[#464E45]';
  return <span className={`inline-block h-2 w-2 shrink-0 rounded-full ${colorClass} ${pulse ? 'lamp-pulse' : ''}`} aria-hidden="true" />;
}

export function tapePalette(link: PlaylistLink): { stripeA: string; stripeB: string; tag: string; code: string } {
  if (link.is_public_mirror) {
    return {
      stripeA: 'var(--mirror)',
      stripeB: '#6BAAD9',
      tag: link.source_platform === 'ytmusic' ? 'MIRROR · YT' : 'MIRROR · SP',
      code: 'M-90',
    };
  }
  if (link.direction === 'spotify_to_ytmusic') {
    return { stripeA: 'var(--spotify)', stripeB: 'var(--orange)', tag: 'SP -> YT', code: 'S-60' };
  }
  if (link.direction === 'ytmusic_to_spotify') {
    return { stripeA: 'var(--yt)', stripeB: 'var(--lcd-amber)', tag: 'YT -> SP', code: 'Y-60' };
  }
  return { stripeA: 'var(--orange)', stripeB: 'var(--spotify)', tag: 'TWO-WAY', code: 'D-90' };
}

export function CassetteLabel({
  link,
  spinning = false,
  phase = 0,
}: {
  link: PlaylistLink;
  spinning?: boolean;
  phase?: number;
}) {
  const pal = tapePalette(link);
  const reelClass = spinning ? 'reel-spin' : 'reel-idle';
  const delayStyle = spinning ? undefined : ({ '--reel-delay': `${-(phase * 2.7) % 9}s` } as React.CSSProperties);
  return (
    <div
      className="relative w-full h-[76px] rounded-lg overflow-hidden border border-[var(--casing-border)]"
      style={{ background: 'var(--label-base)' }}
    >
      <svg className="absolute inset-0 w-full h-full" viewBox="0 0 360 80" preserveAspectRatio="none" aria-hidden="true">
        <polygon points="0,0 135,0 105,80 0,80" style={{ fill: pal.stripeA }} />
        <polygon points="105,80 135,0 156,0 126,80" style={{ fill: pal.stripeB }} />
        <rect x="0" y="54" width="360" height="26" style={{ fill: 'var(--label-band)' }} />
      </svg>

      <span className="deck-screw absolute top-1.5 left-1.5" aria-hidden="true" />
      <span className="deck-screw absolute top-1.5 right-1.5" aria-hidden="true" />

      <div className="relative z-[1] h-full flex items-center justify-between px-4 gap-3">
        <div className="min-w-0">
          <span
            className="tabular-mono inline-block rounded px-1.5 py-0.5 text-[10px] font-semibold tracking-wider"
            style={{ background: 'var(--label-tag-bg)', color: 'var(--label-tag-ink)' }}
          >
            {pal.tag}
          </span>
          <div className="tabular-mono text-[10px] font-semibold text-[#FFFBF5] drop-shadow-[0_1px_1px_rgba(0,0,0,0.45)] mt-1">
            {pal.code}
          </div>
        </div>

        <div className="deck-lcd rounded-md px-3 py-1.5 flex items-center shrink-0">
          <svg viewBox="0 0 112 34" className="w-[92px] h-[26px]" aria-hidden="true">
            <rect x="34" y="10" width="44" height="14" rx="2" fill="#0B0D0B" />
            <rect x="38" y="13" width="36" height="8" rx="1" fill="#3B352D" />
            <g className={reelClass} style={delayStyle}>
              <circle cx="17" cy="17" r="13" fill="#252824" stroke="#DCE6CE" strokeWidth="1.5" />
              <circle cx="17" cy="17" r="5.5" fill="#111511" style={{ stroke: 'var(--lcd-green)' }} strokeWidth="1.5" />
              <line x1="17" y1="6.5" x2="17" y2="10.5" stroke="#DCE6CE" strokeWidth="1.8" strokeLinecap="round" />
              <line x1="17" y1="23.5" x2="17" y2="27.5" stroke="#DCE6CE" strokeWidth="1.8" strokeLinecap="round" />
            </g>
            <g className={reelClass} style={delayStyle}>
              <circle cx="95" cy="17" r="13" fill="#252824" stroke="#DCE6CE" strokeWidth="1.5" />
              <circle cx="95" cy="17" r="5.5" fill="#111511" style={{ stroke: 'var(--lcd-red)' }} strokeWidth="1.5" />
              <line x1="95" y1="6.5" x2="95" y2="10.5" stroke="#DCE6CE" strokeWidth="1.8" strokeLinecap="round" />
              <line x1="95" y1="23.5" x2="95" y2="27.5" stroke="#DCE6CE" strokeWidth="1.8" strokeLinecap="round" />
            </g>
          </svg>
        </div>
      </div>
    </div>
  );
}

export function QuotaVuMeter({ quota }: { quota: YouTubeQuotaStatus }) {
  const segments = 16;
  const ratio = quota.daily_limit > 0 ? Math.min(1, quota.units_used / quota.daily_limit) : 0;
  const lit = Math.round(ratio * segments);
  const low = quota.remaining < 1000;

  return (
    <div
      className="flex flex-col gap-1.5"
      title={`YouTube Data API v3 (${quota.day} PT). Resets ${new Date(quota.resets_at).toLocaleString()}.`}
    >
      <div className="flex items-center justify-between gap-3 text-[10px] tabular-mono uppercase tracking-wider">
        <span className="text-lcd-dim">YT Quota</span>
        <span className={low ? 'text-lcd-amber font-semibold' : 'text-lcd-text'}>
          {quota.units_used.toLocaleString()} / {quota.daily_limit.toLocaleString()}
        </span>
      </div>
      <div className="flex items-center gap-[3px]" role="meter" aria-valuenow={quota.units_used} aria-valuemin={0} aria-valuemax={quota.daily_limit} aria-label="YouTube API daily quota">
        {Array.from({ length: segments }).map((_, i) => {
          const active = i < lit;
          const bg =
            i >= 13
              ? active
                ? 'bg-lcd-red shadow-[0_0_5px_var(--lcd-red)]'
                : 'bg-[var(--led-off-r)]'
              : i >= 10
                ? active
                  ? 'bg-lcd-amber shadow-[0_0_5px_var(--lcd-amber)]'
                  : 'bg-[var(--led-off-a)]'
                : active
                  ? 'bg-lcd-green shadow-[0_0_5px_var(--lcd-green)]'
                  : 'bg-[var(--led-off-g)]';
          return <span key={i} className={`h-2.5 flex-1 rounded-[1.5px] transition-colors duration-200 ${bg}`} />;
        })}
      </div>
    </div>
  );
}

export function LedProgressBar({
  pct,
  segments = 20,
  tone = 'amber',
}: {
  pct: number;
  segments?: number;
  tone?: 'amber' | 'green';
}) {
  const clamped = Math.max(0, Math.min(100, pct));
  const lit = Math.round((clamped / 100) * segments);
  const onClass =
    tone === 'green'
      ? 'bg-lcd-green shadow-[0_0_6px_var(--lcd-green)]'
      : 'bg-lcd-amber shadow-[0_0_6px_var(--lcd-amber)]';
  return (
    <div className="flex items-center gap-1" role="progressbar" aria-valuenow={clamped} aria-valuemin={0} aria-valuemax={100}>
      {Array.from({ length: segments }).map((_, i) => (
        <span
          key={i}
          className={`h-2.5 flex-1 rounded-[2px] transition-colors duration-200 ${
            i < lit ? onClass : 'bg-[#232823]'
          }`}
        />
      ))}
    </div>
  );
}

export function DeckIcon({
  name,
  className = 'h-4 w-4',
  draw = false,
}: {
  name:
    | 'deck'
    | 'history'
    | 'settings'
    | 'plus'
    | 'arrow'
    | 'back'
    | 'lock'
    | 'check'
    | 'refresh'
    | 'wrench'
    | 'close'
    | 'external'
    | 'alert';
  className?: string;
  draw?: boolean;
}) {
  switch (name) {
    case 'deck':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <rect x="3" y="6" width="18" height="12" rx="2" />
          <circle cx="8.5" cy="12" r="2" />
          <circle cx="15.5" cy="12" r="2" />
          <line x1="10.5" y1="12" x2="13.5" y2="12" />
        </svg>
      );
    case 'history':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <circle cx="12" cy="12" r="9" />
          <path d="M12 7v5l3 2" />
        </svg>
      );
    case 'settings':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <line x1="4" y1="7" x2="20" y2="7" />
          <line x1="4" y1="12" x2="20" y2="12" />
          <line x1="4" y1="17" x2="20" y2="17" />
          <circle cx="9" cy="7" r="2" fill="currentColor" />
          <circle cx="15" cy="12" r="2" fill="currentColor" />
          <circle cx="10" cy="17" r="2" fill="currentColor" />
        </svg>
      );
    case 'plus':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" className={className} aria-hidden="true">
          <line x1="12" y1="5" x2="12" y2="19" />
          <line x1="5" y1="12" x2="19" y2="12" />
        </svg>
      );
    case 'arrow':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M5 12h14" />
          <path d="M13 6l6 6-6 6" />
        </svg>
      );
    case 'back':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M19 12H5" />
          <path d="M11 18l-6-6 6-6" />
        </svg>
      );
    case 'lock':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <rect x="5" y="11" width="14" height="9" rx="2" />
          <path d="M8 11V8a4 4 0 0 1 8 0v3" />
        </svg>
      );
    case 'check':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path className={draw ? 'check-draw' : undefined} d="M5 12.5l4.5 4.5L19 7.5" />
        </svg>
      );
    case 'refresh':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M21 12a9 9 0 1 1-2.64-6.36" />
          <path d="M21 3v6h-6" />
        </svg>
      );
    case 'wrench':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L4 17l3 3 5.3-5.3a4 4 0 0 0 5.4-5.4l-2.3 2.3-2-2 1.3-3.3z" />
        </svg>
      );
    case 'close':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" className={className} aria-hidden="true">
          <line x1="6" y1="6" x2="18" y2="18" />
          <line x1="18" y1="6" x2="6" y2="18" />
        </svg>
      );
    case 'external':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M15 3h6v6" />
          <path d="M10 14L21 3" />
          <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
        </svg>
      );
    case 'alert':
      return (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className={className} aria-hidden="true">
          <path d="M12 3L2 20h20L12 3z" />
          <line x1="12" y1="10" x2="12" y2="14" />
          <circle cx="12" cy="17.2" r="0.6" fill="currentColor" />
        </svg>
      );
  }
}
