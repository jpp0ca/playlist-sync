package providers

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"playlist-sync/internal/models"

	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

type SpotifyOAuth struct {
	auth *spotifyauth.Authenticator
}

func NewSpotifyOAuth(clientID, clientSecret, redirectURL string) *SpotifyOAuth {
	auth := spotifyauth.New(
		spotifyauth.WithClientID(clientID),
		spotifyauth.WithClientSecret(clientSecret),
		spotifyauth.WithRedirectURL(redirectURL),
		spotifyauth.WithScopes(
			spotifyauth.ScopeUserReadPrivate,
			spotifyauth.ScopeUserReadEmail,
			spotifyauth.ScopePlaylistReadPrivate,
			spotifyauth.ScopePlaylistReadCollaborative,
			spotifyauth.ScopePlaylistModifyPublic,
			spotifyauth.ScopePlaylistModifyPrivate,
		),
	)
	return &SpotifyOAuth{auth: auth}
}

func (s *SpotifyOAuth) AuthURL(state string) string {
	return s.auth.AuthURL(state)
}

func (s *SpotifyOAuth) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
	return s.auth.Exchange(ctx, code)
}

func (s *SpotifyOAuth) Client(ctx context.Context, token *oauth2.Token, onRefresh func(*oauth2.Token)) (*spotify.Client, error) {
	ts := oauth2.ReuseTokenSource(token, &spotifyTokenRefresher{auth: s.auth, ctx: ctx, base: token})
	fresh, err := ts.Token()
	if err != nil {
		return nil, err
	}
	if fresh.AccessToken != token.AccessToken && onRefresh != nil {
		onRefresh(fresh)
	}
	httpClient := s.auth.Client(ctx, fresh)
	return spotify.New(httpClient), nil
}

type spotifyTokenRefresher struct {
	auth *spotifyauth.Authenticator
	ctx  context.Context
	base *oauth2.Token
}

func (r *spotifyTokenRefresher) Token() (*oauth2.Token, error) {
	return r.auth.RefreshToken(r.ctx, r.base)
}

type SpotifyProvider struct {
	client *spotify.Client
	userID string
}

func NewSpotifyProvider(client *spotify.Client, spotifyUserID string) *SpotifyProvider {
	return &SpotifyProvider{client: client, userID: spotifyUserID}
}

func (p *SpotifyProvider) Platform() string {
	return models.PlatformSpotify
}

func (p *SpotifyProvider) CurrentUser(ctx context.Context) (*spotify.PrivateUser, error) {
	return p.client.CurrentUser(ctx)
}

func (p *SpotifyProvider) ListPlaylists(ctx context.Context) ([]models.Playlist, error) {
	out := make([]models.Playlist, 0)
	offset := 0
	limit := 50
	for {
		page, err := p.client.CurrentUsersPlaylists(ctx, spotify.Limit(limit), spotify.Offset(offset))
		if err != nil {
			return nil, fmt.Errorf("list spotify playlists: %w", err)
		}
		for _, pl := range page.Playlists {
			out = append(out, models.Playlist{
				ID:          string(pl.ID),
				Platform:    models.PlatformSpotify,
				Name:        pl.Name,
				Description: pl.Description,
				TrackCount:  int(pl.Tracks.Total),
				IsPublic:    pl.IsPublic,
				IsOwned:     p.userID == "" || pl.Owner.ID == p.userID,
				URL:         pl.ExternalURLs["spotify"],
			})
		}
		if page.Next == "" || len(page.Playlists) == 0 {
			break
		}
		offset += len(page.Playlists)
	}
	return out, nil
}

func (p *SpotifyProvider) GetPlaylist(ctx context.Context, rawID string) (models.PlaylistDetail, error) {
	playlistID := spotify.ID(ExtractSpotifyPlaylistID(rawID))
	pl, err := p.client.GetPlaylist(ctx, playlistID)
	if err != nil {
		return models.PlaylistDetail{}, fmt.Errorf("get spotify playlist %s: %w", playlistID, err)
	}

	tracks := make([]models.Track, 0, pl.Tracks.Total)
	offset := 0
	limit := 100
	for {
		page, err := p.client.GetPlaylistItems(ctx, playlistID, spotify.Limit(limit), spotify.Offset(offset))
		if err != nil {
			return models.PlaylistDetail{}, fmt.Errorf("get spotify playlist items: %w", err)
		}
		for _, item := range page.Items {
			if item.Track.Track == nil {
				continue
			}
			tracks = append(tracks, mapSpotifyTrack(*item.Track.Track))
		}
		if page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}

	return models.PlaylistDetail{
		ID:          string(pl.ID),
		Platform:    models.PlatformSpotify,
		Name:        pl.Name,
		Description: pl.Description,
		IsPublic:    pl.IsPublic,
		IsOwned:     p.userID == "" || pl.Owner.ID == p.userID,
		URL:         pl.ExternalURLs["spotify"],
		Tracks:      tracks,
	}, nil
}

func (p *SpotifyProvider) CreatePlaylist(ctx context.Context, name, description string, public bool) (models.Playlist, error) {
	userID := p.userID
	if userID == "" {
		me, err := p.client.CurrentUser(ctx)
		if err != nil {
			return models.Playlist{}, err
		}
		userID = me.ID
		p.userID = userID
	}
	pl, err := p.client.CreatePlaylistForUser(ctx, userID, name, description, public, false)
	if err != nil {
		return models.Playlist{}, fmt.Errorf("create spotify playlist: %w", err)
	}
	return models.Playlist{
		ID:          string(pl.ID),
		Platform:    models.PlatformSpotify,
		Name:        pl.Name,
		Description: pl.Description,
		TrackCount:  0,
		IsPublic:    pl.IsPublic,
		IsOwned:     true,
		URL:         pl.ExternalURLs["spotify"],
	}, nil
}

func (p *SpotifyProvider) AddTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	ids := make([]spotify.ID, 0, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			ids = append(ids, spotify.ID(t.ID))
		}
	}
	pid := spotify.ID(playlistID)
	for i := 0; i < len(ids); i += 100 {
		end := i + 100
		if end > len(ids) {
			end = len(ids)
		}
		if _, err := p.client.AddTracksToPlaylist(ctx, pid, ids[i:end]...); err != nil {
			return fmt.Errorf("add spotify tracks: %w", err)
		}
	}
	return nil
}

func (p *SpotifyProvider) RemoveTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	ids := make([]spotify.ID, 0, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			ids = append(ids, spotify.ID(t.ID))
		}
	}
	pid := spotify.ID(playlistID)
	for i := 0; i < len(ids); i += 100 {
		end := i + 100
		if end > len(ids) {
			end = len(ids)
		}
		if _, err := p.client.RemoveTracksFromPlaylist(ctx, pid, ids[i:end]...); err != nil {
			return fmt.Errorf("remove spotify tracks: %w", err)
		}
	}
	return nil
}

func (p *SpotifyProvider) SearchTracks(ctx context.Context, query string, limit int) ([]models.Track, error) {
	if limit <= 0 {
		limit = 5
	}
	res, err := p.client.Search(ctx, query, spotify.SearchTypeTrack, spotify.Limit(limit))
	if err != nil {
		return nil, fmt.Errorf("search spotify tracks: %w", err)
	}
	if res.Tracks == nil {
		return []models.Track{}, nil
	}
	out := make([]models.Track, 0, len(res.Tracks.Tracks))
	for _, t := range res.Tracks.Tracks {
		out = append(out, mapSpotifyTrack(t))
	}
	return out, nil
}

func mapSpotifyTrack(t spotify.FullTrack) models.Track {
	artists := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		artists = append(artists, a.Name)
	}
	return models.Track{
		ID:         string(t.ID),
		Title:      t.Name,
		Artists:    artists,
		Album:      t.Album.Name,
		DurationMS: int(t.Duration),
		ISRC:       t.ExternalIDs["isrc"],
		URL:        t.ExternalURLs["spotify"],
	}
}

func ExtractSpotifyPlaylistID(input string) string {
	trimmed := strings.TrimSpace(input)
	if strings.HasPrefix(trimmed, "spotify:playlist:") {
		return strings.TrimPrefix(trimmed, "spotify:playlist:")
	}
	if parsed, err := url.Parse(trimmed); err == nil && strings.Contains(parsed.Path, "/playlist/") {
		parts := strings.Split(parsed.Path, "/playlist/")
		if len(parts) > 1 {
			id := strings.Split(parts[1], "/")[0]
			if id != "" {
				return id
			}
		}
	}
	return trimmed
}
