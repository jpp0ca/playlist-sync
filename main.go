package main

import (
	"fmt"
	"playlist-sync/routers"
	"playlist-sync/settings"
)

func init() {
	settings.LoadEnvVariables()
}

func main() {
	fmt.Println("Starting server...")
	routers.SetupRouter().Run()
}
