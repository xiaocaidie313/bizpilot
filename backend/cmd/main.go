package main

import (
	"bizpilot/internal/http"
)

func main() {
	router := http.SetupRouter()
	router.Run(":8080")
}
