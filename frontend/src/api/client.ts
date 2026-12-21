import type {
  CredentialStatus,
  DeletionMode,
  ItemResolutionInput,
  Platform,
  Playlist,
  PlaylistLink,
  SyncDirection,
  SyncRun,
} from './types';

export const API_BASE_URL = (import.meta.env.VITE_API_URL as string) || 'http://localhost:8080';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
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
    throw new Error(message);
  }
  return (await res.json()) as T;
}

export const api = {
  getAuthStatus: () => request<CredentialStatus[]>('/api/auth/status'),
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
