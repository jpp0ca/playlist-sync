package spotify

import (
	"encoding/json"
	"io"
	"net/http"
	"playlist-sync/models"
	"playlist-sync/models/spotify"

	"github.com/gin-gonic/gin"
)

func ParseSpotifyResponse(resp spotify.SpotifyResponse) ([]models.BasePlaylist, error) {
	playlists := resp.Items
	var basePlaylists []models.BasePlaylist
	for _, playlist := range playlists {
		basePlaylists = append(basePlaylists, models.BasePlaylist{
			Id:   playlist.ID,
			Name: playlist.Name,
		})
	}
	return basePlaylists, nil
}

func GetPlaylists(c *gin.Context) ([]models.BasePlaylist, error) {
	// 1. Create the target URL
	targetURL := "https://api.example.com/protected-resource"

	// 2. Create a new HTTP GET request
	req, err := http.NewRequest("GET", targetURL, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create request"})
		return nil, err
	}

	// 3. Add your Authorization header
	token := "Bearer 1POdFZRZbvb...qqillRxMr2z"
	req.Header.Add("Authorization", token)

	// 4. Send the request using an HTTP client
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to send request"})
		return nil, err
	}
	defer resp.Body.Close()

	// 5. Read and return the response
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read response"})
		return nil, err
	}

	// Return the data back to the client calling your Gin endpoint
	c.Data(resp.StatusCode, "application/json", body)

	var spotifyResponse spotify.SpotifyResponse
	if err := json.Unmarshal(body, &spotifyResponse); err != nil {
		return nil, err
	}

	basePlaylists, err := ParseSpotifyResponse(spotifyResponse)
	if err != nil {
		return nil, err
	}

	return basePlaylists, nil
}
