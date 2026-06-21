package spotify

import (
	"playlist-sync/models"
	service "playlist-sync/services/spotify"

	"github.com/gin-gonic/gin"
)

func GetPlaylists(c *gin.Context) ([]models.BasePlaylist, error) {
	playlists, err := service.GetPlaylists(c)
	if err != nil {
		return nil, err
	}
	return playlists, nil
}
