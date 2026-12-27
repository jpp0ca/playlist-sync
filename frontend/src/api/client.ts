import type {
  CredentialStatus,
  DeletionMode,
  ItemResolutionInput,
  Platform,
  Playlist,
  PlaylistLink,
  RepairStatus,
  SyncDirection,
  SyncRun,
  YouTubeQuotaStatus,
} from './types';

export const API_BASE_URL = (import.meta.env.VITE_API_URL as string) || 'http://localhost:8080';
const API_KEY_STORAGE = 'playlist_sync_api_key';

export function getStoredApiKey(): string {
  return window.localStorage.getItem(API_KEY_STORAGE) ?? '';
}

export function setStoredApiKey(key: string): void {
  const trimmed = key.trim();
  if (trimmed) {
    window.localStorage.setItem(API_KEY_STORAGE, trimmed);
  } else {
    window.localStorage.removeItem(API_KEY_STORAGE);
  }
}

let unauthorizedListener: (() => void) | null = null;
export function onUnauthorized(listener: (() => void) | null): void {
  unauthorizedListener = listener;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const apiKey = getStoredApiKey();
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(apiKey ? { 'X-API-Key': apiKey } : {}),
      ...(init?.headers ?? {}),
    },
  });
  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) message = data.error;
    } catch {
      // keep default message
    }
    if (res.status === 401 && message.toLowerCase() === 'unauthorized') {
      unauthorizedListener?.();
    }
    throw new ApiError(res.status, message);
  }
  return (await res.json()) as T;
}

export const api = {
  getAuthStatus: () => request<CredentialStatus[]>('/api/auth/status'),
  getSpotifyLoginUrl: () => request<{ auth_url: string }>('/api/auth/spotify/login?format=json'),
  getYouTubeLoginUrl: () => request<{ auth_url: string }>('/api/auth/youtube/login?format=json'),
  disconnectSpotify: () => request<{ status: string }>('/api/auth/spotify', { method: 'DELETE' }),
  disconnectYTMusic: () => request<{ status: string }>('/api/auth/ytmusic', { method: 'DELETE' }),

  listPlaylists: (platform: Platform) => request<Playlist[]>(`/api/playlists/${platform}`),

  listLinks: () => request<PlaylistLink[]>('/api/links'),
  getLink: (id: string) => request<PlaylistLink>(`/api/links/${id}`),
  createLink: (body: {
    name?: string;
    spotify_playlist_id?: string;
    ytmusic_playlist_id?: string;
    direction: SyncDirection;
    deletion_mode: DeletionMode;
    create_on_platform?: Platform | '';
  }) =>
    request<PlaylistLink>('/api/links', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  mirrorPublicPlaylist: (body: {
    source_platform: Platform;
    source_playlist: string;
    target_name?: string;
  }) =>
    request<PlaylistLink>('/api/links/mirror', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  updateLink: (
    id: string,
    body: {
      name?: string;
      direction?: SyncDirection;
      deletion_mode?: DeletionMode;
      keep_updating?: boolean;
    }
  ) =>
    request<PlaylistLink>(`/api/links/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteLink: (id: string) => request<{ status: string }>(`/api/links/${id}`, { method: 'DELETE' }),

  getYouTubeQuota: () => request<YouTubeQuotaStatus>('/api/quota/youtube'),
  startRepair: (
    linkId: string,
    opts?: { source?: Platform; order?: boolean; cover?: boolean; force?: boolean }
  ) => {
    const params = new URLSearchParams();
    if (opts?.source) params.set('source', opts.source);
    if (opts?.order !== undefined) params.set('order', String(opts.order));
    if (opts?.cover !== undefined) params.set('cover', String(opts.cover));
    if (opts?.force) params.set('force', 'true');
    const qs = params.toString();
    return request<RepairStatus>(`/api/links/${linkId}/repair${qs ? `?${qs}` : ''}`, { method: 'POST' });
  },
  getRepair: (linkId: string) => request<RepairStatus>(`/api/links/${linkId}/repair`),

  previewSync: (linkId: string) => request<SyncRun>(`/api/links/${linkId}/sync/preview`, { method: 'POST' }),
  applySync: (runId: string, resolutions: ItemResolutionInput[]) =>
    request<SyncRun>(`/api/sync-runs/${runId}/apply`, {
      method: 'POST',
      body: JSON.stringify({ resolutions }),
    }),
  listSyncRuns: (linkId?: string) =>
    request<SyncRun[]>(linkId ? `/api/sync-runs?link_id=${encodeURIComponent(linkId)}` : '/api/sync-runs'),
  getSyncRun: (runId: string) => request<SyncRun>(`/api/sync-runs/${runId}`),
};
