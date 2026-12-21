package providers

import (
	"context"

	"playlist-sync/internal/models"
)

type MusicProvider interface {
	Platform() string
	ListPlaylists(ctx context.Context) ([]models.Playlist, error)
	GetPlaylist(ctx context.Context, playlistID string) (models.PlaylistDetail, error)
	CreatePlaylist(ctx context.Context, name, description string, public bool) (models.Playlist, error)
	AddTracks(ctx context.Context, playlistID string, tracks []models.Track) error
	RemoveTracks(ctx context.Context, playlistID string, tracks []models.Track) error
	SearchTracks(ctx context.Context, query string, limit int) ([]models.Track, error)
}
