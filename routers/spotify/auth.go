package spotify

import (
	service "playlist-sync/services/spotify"

	"fmt"

	"github.com/gin-gonic/gin"
)

func GetToken(c *gin.Context) {
	fmt.Println("entered controller")
	service.GetToken(c)
}
