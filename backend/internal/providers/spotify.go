package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"playlist-sync/internal/models"

	"github.com/zmb3/spotify/v2"
	spotifyauth "github.com/zmb3/spotify/v2/auth"
	"golang.org/x/oauth2"
)

const defaultSpotifyAPIBase = "https://api.spotify.com/v1"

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
			spotifyauth.ScopeImageUpload,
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

func (s *SpotifyOAuth) Client(ctx context.Context, token *oauth2.Token, onRefresh func(*oauth2.Token)) (*spotify.Client, *http.Client, error) {
	ts := oauth2.ReuseTokenSource(token, &spotifyTokenRefresher{auth: s.auth, ctx: ctx, base: token})
	fresh, err := ts.Token()
	if err != nil {
		return nil, nil, err
	}
	if fresh.AccessToken != token.AccessToken && onRefresh != nil {
		onRefresh(fresh)
	}
	httpClient := s.auth.Client(ctx, fresh)
	return spotify.New(httpClient), httpClient, nil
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
	client     *spotify.Client
	httpClient *http.Client
	apiBase    string
	userID     string
}

func NewSpotifyProvider(client *spotify.Client, httpClient *http.Client, spotifyUserID string) *SpotifyProvider {
	return &SpotifyProvider{
		client:     client,
		httpClient: httpClient,
		apiBase:    defaultSpotifyAPIBase,
		userID:     spotifyUserID,
	}
}

func (p *SpotifyProvider) Platform() string {
	return models.PlatformSpotify
}

func (p *SpotifyProvider) CurrentUser(ctx context.Context) (*spotify.PrivateUser, error) {
	return p.client.CurrentUser(ctx)
}

type spotifyRawTrack struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Artists []struct {
		Name string `json:"name"`
	} `json:"artists"`
	Album struct {
		Name string `json:"name"`
	} `json:"album"`
	DurationMS   int               `json:"duration_ms"`
	ExternalIDs  map[string]string `json:"external_ids"`
	ExternalURLs map[string]string `json:"external_urls"`
}

func (p *SpotifyProvider) ListPlaylists(ctx context.Context) ([]models.Playlist, error) {
	out := make([]models.Playlist, 0)
	offset := 0
	const limit = 50
	for {
		var page struct {
			Next  string `json:"next"`
			Items []struct {
				ID           string            `json:"id"`
				Name         string            `json:"name"`
				Description  string            `json:"description"`
				Public       bool              `json:"public"`
				ExternalURLs map[string]string `json:"external_urls"`
				Owner        struct {
					ID string `json:"id"`
				} `json:"owner"`
				Items struct {
					Total int `json:"total"`
				} `json:"items"`
				Tracks struct {
					Total int `json:"total"`
				} `json:"tracks"`
			} `json:"items"`
		}
		path := fmt.Sprintf("/me/playlists?limit=%d&offset=%d", limit, offset)
		if _, err := p.doJSON(ctx, http.MethodGet, path, nil, &page); err != nil {
			return nil, fmt.Errorf("list spotify playlists: %w", err)
		}
		for _, pl := range page.Items {
			total := pl.Items.Total
			if total == 0 {
				total = pl.Tracks.Total
			}
			out = append(out, models.Playlist{
				ID:          pl.ID,
				Platform:    models.PlatformSpotify,
				Name:        pl.Name,
				Description: pl.Description,
				TrackCount:  total,
				IsPublic:    pl.Public,
				IsOwned:     p.userID == "" || pl.Owner.ID == p.userID,
				URL:         pl.ExternalURLs["spotify"],
			})
		}
		if page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}
	return out, nil
}

func (p *SpotifyProvider) GetPlaylist(ctx context.Context, rawID string) (models.PlaylistDetail, error) {
	playlistID := ExtractSpotifyPlaylistID(rawID)
	var pl struct {
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		Description  string            `json:"description"`
		Public       bool              `json:"public"`
		ExternalURLs map[string]string `json:"external_urls"`
		Images       []struct {
			URL string `json:"url"`
		} `json:"images"`
		Owner struct {
			ID string `json:"id"`
		} `json:"owner"`
	}
	if _, err := p.doJSON(ctx, http.MethodGet, "/playlists/"+url.PathEscape(playlistID), nil, &pl); err != nil {
		return models.PlaylistDetail{}, fmt.Errorf("get spotify playlist %s: %w", playlistID, err)
	}
	isOwned := p.userID == "" || pl.Owner.ID == p.userID
	coverURL := ""
	if len(pl.Images) > 0 {
		coverURL = pl.Images[0].URL
	}

	tracks := make([]models.Track, 0)
	offset := 0
	const limit = 100
	for {
		var page struct {
			Next  string `json:"next"`
			Items []struct {
				Item  *spotifyRawTrack `json:"item"`
				Track *spotifyRawTrack `json:"track"`
			} `json:"items"`
		}
		path := fmt.Sprintf("/playlists/%s/items?limit=%d&offset=%d&additional_types=track", url.PathEscape(playlistID), limit, offset)
		status, err := p.doJSON(ctx, http.MethodGet, path, nil, &page)
		if err != nil {
			if status == http.StatusForbidden && !isOwned {
				return models.PlaylistDetail{}, fmt.Errorf("spotify blocked reading items from a playlist you do not own or collaborate on (Development Mode restriction). Copy it into your own Spotify playlist first, or mirror a public YouTube Music playlist")
			}
			return models.PlaylistDetail{}, fmt.Errorf("get spotify playlist items: %w", err)
		}
		for _, entry := range page.Items {
			// Spotify Feb 2026 API renamed `track` to `item`; accept both.
			raw := entry.Item
			if raw == nil {
				raw = entry.Track
			}
			if raw == nil || raw.ID == "" {
				continue
			}
			tracks = append(tracks, mapRawSpotifyTrack(*raw))
		}
		if page.Next == "" || len(page.Items) == 0 {
			break
		}
		offset += len(page.Items)
	}

	return models.PlaylistDetail{
		ID:          pl.ID,
		Platform:    models.PlatformSpotify,
		Name:        pl.Name,
		Description: pl.Description,
		IsPublic:    pl.Public,
		IsOwned:     isOwned,
		URL:         pl.ExternalURLs["spotify"],
		CoverURL:    coverURL,
		Tracks:      tracks,
	}, nil
}

// UploadCover uploads a JPEG cover image (<=256KB) to a Spotify playlist.
func (p *SpotifyProvider) UploadCover(ctx context.Context, playlistID string, imgBytes []byte, contentType string) error {
	if !strings.HasPrefix(contentType, "image/jpeg") {
		return fmt.Errorf("spotify playlist covers require image/jpeg, got %s", contentType)
	}
	if len(imgBytes) > 256*1024 {
		return fmt.Errorf("spotify playlist cover exceeds 256KB limit (%d bytes)", len(imgBytes))
	}
	encoded := base64.StdEncoding.EncodeToString(imgBytes)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, p.apiBase+"/playlists/"+url.PathEscape(playlistID)+"/images", strings.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "image/jpeg")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("spotify cover upload returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (p *SpotifyProvider) CreatePlaylist(ctx context.Context, name, description string, public bool) (models.Playlist, error) {
	var pl struct {
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		Description  string            `json:"description"`
		Public       bool              `json:"public"`
		ExternalURLs map[string]string `json:"external_urls"`
	}
	body := map[string]any{
		"name":        name,
		"description": description,
		"public":      public,
	}
	if _, err := p.doJSON(ctx, http.MethodPost, "/me/playlists", body, &pl); err != nil {
		return models.Playlist{}, fmt.Errorf("create spotify playlist: %w", err)
	}
	return models.Playlist{
		ID:          pl.ID,
		Platform:    models.PlatformSpotify,
		Name:        pl.Name,
		Description: pl.Description,
		TrackCount:  0,
		IsPublic:    pl.Public,
		IsOwned:     true,
		URL:         pl.ExternalURLs["spotify"],
	}, nil
}

func (p *SpotifyProvider) AddTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	uris := make([]string, 0, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			uris = append(uris, "spotify:track:"+t.ID)
		}
	}
	path := "/playlists/" + url.PathEscape(playlistID) + "/items"
	for i := 0; i < len(uris); i += 100 {
		end := i + 100
		if end > len(uris) {
			end = len(uris)
		}
		if _, err := p.doJSON(ctx, http.MethodPost, path, map[string][]string{"uris": uris[i:end]}, nil); err != nil {
			return fmt.Errorf("add spotify tracks: %w", err)
		}
	}
	return nil
}

func (p *SpotifyProvider) RemoveTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	type rmItem struct {
		URI string `json:"uri"`
	}
	items := make([]rmItem, 0, len(tracks))
	for _, t := range tracks {
		if t.ID != "" {
			items = append(items, rmItem{URI: "spotify:track:" + t.ID})
		}
	}
	path := "/playlists/" + url.PathEscape(playlistID) + "/items"
	for i := 0; i < len(items); i += 100 {
		end := i + 100
		if end > len(items) {
			end = len(items)
		}
		if _, err := p.doJSON(ctx, http.MethodDelete, path, map[string][]rmItem{"items": items[i:end]}, nil); err != nil {
			return fmt.Errorf("remove spotify tracks: %w", err)
		}
	}
	return nil
}

// MoveItem moves the item at index `from` so it lands before the item currently at `insertBefore`
// (both indexes refer to positions before the move, per Spotify reorder semantics).
func (p *SpotifyProvider) MoveItem(ctx context.Context, playlistID string, from, insertBefore int) error {
	body := map[string]int{"range_start": from, "insert_before": insertBefore, "range_length": 1}
	path := "/playlists/" + url.PathEscape(playlistID) + "/items"
	if _, err := p.doJSON(ctx, http.MethodPut, path, body, nil); err != nil {
		return fmt.Errorf("reorder spotify playlist item %d: %w", from, err)
	}
	return nil
}

func (p *SpotifyProvider) SearchTracks(ctx context.Context, query string, limit int) ([]models.Track, error) {
	if limit <= 0 {
		limit = 5
	}
	// Spotify Feb 2026 API caps /v1/search limit at 10 in Development Mode.
	if limit > 10 {
		limit = 10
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

func (p *SpotifyProvider) doJSON(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.apiBase+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("spotify api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode spotify api response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func mapRawSpotifyTrack(t spotifyRawTrack) models.Track {
	artists := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		artists = append(artists, a.Name)
	}
	return models.Track{
		ID:         t.ID,
		Title:      t.Name,
		Artists:    artists,
		Album:      t.Album.Name,
		DurationMS: t.DurationMS,
		ISRC:       t.ExternalIDs["isrc"],
		URL:        t.ExternalURLs["spotify"],
	}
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
