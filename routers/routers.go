package routers

import (
	"fmt"
	"net/http"
	"os"

	"playlist-sync/routers/spotify"

	"github.com/gin-gonic/gin"
)

func health(c *gin.Context) {

	clientId := os.Getenv("CLIENT_ID")
	clientSecret := os.Getenv("CLIENT_SECRET")

	fmt.Println(clientId, clientSecret)
	c.JSON(http.StatusOK, gin.H{
		"message": "ok",
	})
}

func SetupRouter() *gin.Engine {
	r := gin.Default()

	// Define routes here
	r.GET("/health", health)

	r.GET("/spotify/token", spotify.GetToken)
	return r
}
