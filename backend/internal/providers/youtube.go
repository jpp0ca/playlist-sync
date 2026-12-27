package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"playlist-sync/internal/models"

	"golang.org/x/oauth2"
)

const (
	defaultYouTubeAPIBase    = "https://www.googleapis.com/youtube/v3"
	defaultYouTubeUploadBase = "https://youtube.googleapis.com/upload/youtube/v3"
	youtubeScope             = "https://www.googleapis.com/auth/youtube"
)

var googleOAuthEndpoint = oauth2.Endpoint{
	AuthURL:  "https://accounts.google.com/o/oauth2/auth",
	TokenURL: "https://oauth2.googleapis.com/token",
}

type YouTubeOAuth struct {
	config *oauth2.Config
}

func NewYouTubeOAuth(clientID, clientSecret, redirectURL string) *YouTubeOAuth {
	return &YouTubeOAuth{
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURL,
			Scopes:       []string{youtubeScope},
			Endpoint:     googleOAuthEndpoint,
		},
	}
}

func (y *YouTubeOAuth) AuthURL(state string) string {
	return y.config.AuthCodeURL(
		state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent"),
	)
}

func (y *YouTubeOAuth) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
	return y.config.Exchange(ctx, code)
}

func (y *YouTubeOAuth) Client(ctx context.Context, token *oauth2.Token, onRefresh func(*oauth2.Token)) (*http.Client, error) {
	ts := oauth2.ReuseTokenSource(token, y.config.TokenSource(ctx, token))
	fresh, err := ts.Token()
	if err != nil {
		return nil, err
	}
	if fresh.AccessToken != token.AccessToken && onRefresh != nil {
		onRefresh(fresh)
	}
	return oauth2.NewClient(ctx, oauth2.StaticTokenSource(fresh)), nil
}

type YouTubeChannel struct {
	ID    string
	Title string
}

// HybridYTMusicProvider uses official YouTube Data API v3 (OAuth2) for user
// playlist reads/writes and unauthenticated ytmusic-service for typed song search
// and public playlist reads (avoiding 100-unit YouTube Data API search quota costs).
type HybridYTMusicProvider struct {
	ytAPIBase     string
	ytUploadBase  string
	ytHTTPClient  *http.Client
	sidecarBase   string
	sidecarClient *http.Client
	channelID     string
}

func NewHybridYTMusicProvider(ytHTTPClient *http.Client, sidecarURL, channelID string) *HybridYTMusicProvider {
	return &HybridYTMusicProvider{
		ytAPIBase:     defaultYouTubeAPIBase,
		ytUploadBase:  defaultYouTubeUploadBase,
		ytHTTPClient:  ytHTTPClient,
		sidecarBase:   strings.TrimRight(sidecarURL, "/"),
		sidecarClient: &http.Client{Timeout: 30 * time.Second},
		channelID:     channelID,
	}
}

func (p *HybridYTMusicProvider) Platform() string {
	return models.PlatformYTMusic
}

func (p *HybridYTMusicProvider) CurrentChannel(ctx context.Context) (YouTubeChannel, error) {
	var res struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := p.doYTJSON(ctx, http.MethodGet, "/channels?part=snippet&mine=true", nil, &res); err != nil {
		return YouTubeChannel{}, err
	}
	if len(res.Items) == 0 {
		return YouTubeChannel{}, nil
	}
	return YouTubeChannel{ID: res.Items[0].ID, Title: res.Items[0].Snippet.Title}, nil
}

func (p *HybridYTMusicProvider) ListPlaylists(ctx context.Context) ([]models.Playlist, error) {
	if p.ytHTTPClient == nil {
		return nil, fmt.Errorf("youtube oauth client is required to list playlists")
	}
	out := make([]models.Playlist, 0)
	pageToken := ""
	for {
		path := "/playlists?part=snippet,contentDetails,status&mine=true&maxResults=50"
		if pageToken != "" {
			path += "&pageToken=" + url.QueryEscape(pageToken)
		}
		var res struct {
			NextPageToken string `json:"nextPageToken"`
			Items         []struct {
				ID      string `json:"id"`
				Snippet struct {
					Title       string `json:"title"`
					Description string `json:"description"`
					ChannelID   string `json:"channelId"`
				} `json:"snippet"`
				ContentDetails struct {
					ItemCount int `json:"itemCount"`
				} `json:"contentDetails"`
				Status struct {
					PrivacyStatus string `json:"privacyStatus"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := p.doYTJSON(ctx, http.MethodGet, path, nil, &res); err != nil {
			return nil, err
		}
		for _, item := range res.Items {
			out = append(out, models.Playlist{
				ID:          item.ID,
				Platform:    models.PlatformYTMusic,
				Name:        item.Snippet.Title,
				Description: item.Snippet.Description,
				TrackCount:  item.ContentDetails.ItemCount,
				IsPublic:    strings.EqualFold(item.Status.PrivacyStatus, "public"),
				IsOwned:     p.channelID == "" || item.Snippet.ChannelID == p.channelID,
				URL:         "https://music.youtube.com/playlist?list=" + item.ID,
			})
		}
		if res.NextPageToken == "" {
			break
		}
		pageToken = res.NextPageToken
	}
	return out, nil
}

func (p *HybridYTMusicProvider) GetPlaylist(ctx context.Context, rawID string) (models.PlaylistDetail, error) {
	playlistID := ExtractYTMusicPlaylistID(rawID)
	if p.ytHTTPClient == nil {
		return p.getPublicPlaylistFromSidecar(ctx, playlistID)
	}

	var metaRes struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				ChannelID   string `json:"channelId"`
				Thumbnails  map[string]struct {
					URL string `json:"url"`
				} `json:"thumbnails"`
			} `json:"snippet"`
			Status struct {
				PrivacyStatus string `json:"privacyStatus"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := p.doYTJSON(ctx, http.MethodGet, "/playlists?part=snippet,status&id="+url.QueryEscape(playlistID), nil, &metaRes); err != nil {
		return models.PlaylistDetail{}, err
	}
	if len(metaRes.Items) == 0 {
		// Fall back to unauthenticated sidecar for public YT Music playlists not returned by Data API.
		return p.getPublicPlaylistFromSidecar(ctx, playlistID)
	}
	meta := metaRes.Items[0]
	coverURL := ""
	for _, key := range []string{"maxres", "standard", "high", "medium", "default"} {
		if thumb, ok := meta.Snippet.Thumbnails[key]; ok && thumb.URL != "" {
			coverURL = thumb.URL
			break
		}
	}

	tracks := make([]models.Track, 0)
	pageToken := ""
	for {
		path := "/playlistItems?part=snippet,contentDetails&maxResults=50&playlistId=" + url.QueryEscape(playlistID)
		if pageToken != "" {
			path += "&pageToken=" + url.QueryEscape(pageToken)
		}
		var page struct {
			NextPageToken string `json:"nextPageToken"`
			Items         []struct {
				ID      string `json:"id"` // playlistItemId, stored in SetVideoID for deletion
				Snippet struct {
					Title                  string `json:"title"`
					VideoOwnerChannelTitle string `json:"videoOwnerChannelTitle"`
					ResourceID             struct {
						VideoID string `json:"videoId"`
					} `json:"resourceId"`
				} `json:"snippet"`
				ContentDetails struct {
					VideoID string `json:"videoId"`
				} `json:"contentDetails"`
			} `json:"items"`
		}
		if err := p.doYTJSON(ctx, http.MethodGet, path, nil, &page); err != nil {
			return models.PlaylistDetail{}, err
		}
		for _, item := range page.Items {
			videoID := item.ContentDetails.VideoID
			if videoID == "" {
				videoID = item.Snippet.ResourceID.VideoID
			}
			if videoID == "" || item.Snippet.Title == "Deleted video" || item.Snippet.Title == "Private video" {
				continue
			}
			artist := strings.TrimSuffix(strings.TrimSpace(item.Snippet.VideoOwnerChannelTitle), " - Topic")
			artists := []string{}
			if artist != "" {
				artists = append(artists, artist)
			}
			tracks = append(tracks, models.Track{
				ID:         videoID,
				Title:      item.Snippet.Title,
				Artists:    artists,
				SetVideoID: item.ID,
				URL:        "https://music.youtube.com/watch?v=" + videoID,
			})
		}
		if page.NextPageToken == "" {
			break
		}
		pageToken = page.NextPageToken
	}

	return models.PlaylistDetail{
		ID:          meta.ID,
		Platform:    models.PlatformYTMusic,
		Name:        meta.Snippet.Title,
		Description: meta.Snippet.Description,
		IsPublic:    strings.EqualFold(meta.Status.PrivacyStatus, "public"),
		IsOwned:     p.channelID == "" || meta.Snippet.ChannelID == p.channelID,
		URL:         "https://music.youtube.com/playlist?list=" + meta.ID,
		CoverURL:    coverURL,
		Tracks:      tracks,
	}, nil
}

// UploadCover uploads a 1:1 custom hero cover image using YouTube Data API v3 playlistImages.insert.
func (p *HybridYTMusicProvider) UploadCover(ctx context.Context, playlistID string, imgBytes []byte, contentType string) error {
	if p.ytHTTPClient == nil {
		return fmt.Errorf("youtube oauth client is required to upload playlist cover")
	}
	if contentType == "" {
		contentType = "image/jpeg"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	metaPart, err := mw.CreatePart(metaHeader)
	if err != nil {
		return err
	}
	metaJSON, err := json.Marshal(map[string]any{
		"snippet": map[string]string{
			"playlistId": playlistID,
			"type":       "hero",
		},
	})
	if err != nil {
		return err
	}
	if _, err := metaPart.Write(metaJSON); err != nil {
		return err
	}

	imgHeader := make(textproto.MIMEHeader)
	imgHeader.Set("Content-Type", contentType)
	imgPart, err := mw.CreatePart(imgHeader)
	if err != nil {
		return err
	}
	if _, err := imgPart.Write(imgBytes); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}

	endpoint := p.ytUploadBase + "/playlistImages?uploadType=multipart&part=snippet"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "multipart/related; boundary="+mw.Boundary())

	resp, err := p.ytHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("youtube cover upload failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("youtube cover upload returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (p *HybridYTMusicProvider) CreatePlaylist(ctx context.Context, name, description string, public bool) (models.Playlist, error) {
	if p.ytHTTPClient == nil {
		return models.Playlist{}, fmt.Errorf("youtube oauth client is required to create playlists")
	}
	privacy := "private"
	if public {
		privacy = "public"
	}
	body := map[string]any{
		"snippet": map[string]string{
			"title":       name,
			"description": description,
		},
		"status": map[string]string{
			"privacyStatus": privacy,
		},
	}
	var res struct {
		ID      string `json:"id"`
		Snippet struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"snippet"`
	}
	if err := p.doYTJSON(ctx, http.MethodPost, "/playlists?part=snippet,status", body, &res); err != nil {
		return models.Playlist{}, err
	}
	return models.Playlist{
		ID:          res.ID,
		Platform:    models.PlatformYTMusic,
		Name:        res.Snippet.Title,
		Description: res.Snippet.Description,
		IsPublic:    public,
		IsOwned:     true,
		URL:         "https://music.youtube.com/playlist?list=" + res.ID,
	}, nil
}

func (p *HybridYTMusicProvider) AddTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	return p.AddTracksWithProgress(ctx, playlistID, tracks, nil)
}

func (p *HybridYTMusicProvider) AddTracksWithProgress(ctx context.Context, playlistID string, tracks []models.Track, onProgress func(done, total int, track models.Track)) error {
	if p.ytHTTPClient == nil {
		return fmt.Errorf("youtube oauth client is required to add tracks")
	}
	total := len(tracks)
	for i, t := range tracks {
		if t.ID == "" {
			continue
		}
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		}
		body := map[string]any{
			"snippet": map[string]any{
				"playlistId": playlistID,
				"resourceId": map[string]string{
					"kind":    "youtube#video",
					"videoId": t.ID,
				},
			},
		}
		if err := p.doYTJSONWithRetry(ctx, http.MethodPost, "/playlistItems?part=snippet", body, nil); err != nil {
			return fmt.Errorf("add track %s to youtube playlist: %w", t.ID, err)
		}
		if onProgress != nil {
			onProgress(i+1, total, t)
		}
	}
	return nil
}

func (p *HybridYTMusicProvider) RemoveTracks(ctx context.Context, playlistID string, tracks []models.Track) error {
	if p.ytHTTPClient == nil {
		return fmt.Errorf("youtube oauth client is required to remove tracks")
	}
	for i, t := range tracks {
		if t.SetVideoID == "" {
			continue
		}
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
		}
		path := "/playlistItems?id=" + url.QueryEscape(t.SetVideoID)
		if err := p.doYTJSONWithRetry(ctx, http.MethodDelete, path, nil, nil); err != nil {
			return fmt.Errorf("remove playlist item %s from youtube: %w", t.SetVideoID, err)
		}
	}
	return nil
}

// doYTJSONWithRetry retries transient YouTube Data API errors (409 ABORTED playlist lock, 429, 5xx).
func (p *HybridYTMusicProvider) doYTJSONWithRetry(ctx context.Context, method, path string, body any, out any) error {
	const maxAttempts = 4
	backoff := 400 * time.Millisecond
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		status, err := p.doYTJSONStatus(ctx, method, path, body, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryableYTStatus(status) || attempt == maxAttempts {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
	return lastErr
}

func isRetryableYTStatus(status int) bool {
	return status == http.StatusConflict ||
		status == http.StatusTooManyRequests ||
		status == http.StatusInternalServerError ||
		status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
}

// SearchTracks uses the unauthenticated ytmusic-service so searches get typed YT Music
// song metadata without consuming YouTube Data API v3's 100-unit search quota.
func (p *HybridYTMusicProvider) SearchTracks(ctx context.Context, query string, limit int) ([]models.Track, error) {
	return p.SearchTracksWithFilter(ctx, query, limit, "songs")
}

func (p *HybridYTMusicProvider) SearchTracksWithFilter(ctx context.Context, query string, limit int, filter string) ([]models.Track, error) {
	if limit <= 0 {
		limit = 20
	}
	if filter == "" {
		filter = "songs"
	}
	path := fmt.Sprintf("/search/songs?q=%s&limit=%d&filter=%s", url.QueryEscape(query), limit, url.QueryEscape(filter))
	var res struct {
		Tracks []models.Track `json:"tracks"`
	}
	if err := p.doSidecarJSON(ctx, http.MethodGet, path, &res); err != nil {
		return nil, err
	}
	if res.Tracks == nil {
		return []models.Track{}, nil
	}
	return res.Tracks, nil
}

func (p *HybridYTMusicProvider) getPublicPlaylistFromSidecar(ctx context.Context, playlistID string) (models.PlaylistDetail, error) {
	var raw struct {
		ID          string         `json:"id"`
		Name        string         `json:"name"`
		Description string         `json:"description"`
		IsPublic    bool           `json:"is_public"`
		URL         string         `json:"url"`
		Tracks      []models.Track `json:"tracks"`
	}
	if err := p.doSidecarJSON(ctx, http.MethodGet, "/playlists/"+url.PathEscape(playlistID), &raw); err != nil {
		return models.PlaylistDetail{}, err
	}
	return models.PlaylistDetail{
		ID:          raw.ID,
		Platform:    models.PlatformYTMusic,
		Name:        raw.Name,
		Description: raw.Description,
		IsPublic:    raw.IsPublic,
		IsOwned:     false,
		URL:         raw.URL,
		Tracks:      raw.Tracks,
	}, nil
}

func (p *HybridYTMusicProvider) doYTJSON(ctx context.Context, method, path string, body any, out any) error {
	_, err := p.doYTJSONStatus(ctx, method, path, body, out)
	return err
}

func (p *HybridYTMusicProvider) doYTJSONStatus(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.ytAPIBase+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.ytHTTPClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("youtube api request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("youtube api returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode youtube api response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func (p *HybridYTMusicProvider) doSidecarJSON(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, p.sidecarBase+path, nil)
	if err != nil {
		return err
	}
	resp, err := p.sidecarClient.Do(req)
	if err != nil {
		return fmt.Errorf("ytmusic-service request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("ytmusic-service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode ytmusic-service response: %w", err)
		}
	}
	return nil
}

func ExtractYTMusicPlaylistID(input string) string {
	trimmed := strings.TrimSpace(input)
	if parsed, err := url.Parse(trimmed); err == nil {
		if list := parsed.Query().Get("list"); list != "" {
			return list
		}
	}
	return trimmed
}
