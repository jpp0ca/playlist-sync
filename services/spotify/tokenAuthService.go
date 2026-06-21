package spotify

import (
	"context"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2/clientcredentials"

	spotifyauth "github.com/zmb3/spotify/v2/auth"
)

var apiUrl string = "https://accounts.spotify.com/api/token"

func GetToken(c *gin.Context) {
	ctx := context.Background()

	config := &clientcredentials.Config{
		ClientID:     os.Getenv("SPOTIFY_ID"),
		ClientSecret: os.Getenv("SPOTIFY_SECRET"),
		TokenURL:     spotifyauth.TokenURL,
		Scopes:       []string{spotifyauth.ScopeUserReadPrivate, spotifyauth.ScopeUserReadEmail},
	}
	token, err := config.Token(ctx)
	if err != nil {
		log.Println("couldn't get token: %v", err)
		c.JSON(500, gin.H{"error": "couldn't get token"})
		return
	}

	log.Println(token)
	c.JSON(200, gin.H{"token": token})
}
