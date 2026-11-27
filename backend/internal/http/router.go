package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func SetupRouter(db *gorm.DB) *gin.Engine {
	return SetupRouterWithContext(context.Background(), db)
}

func SetupRouterWithContext(ctx context.Context, db *gorm.DB) *gin.Engine {
	router := gin.Default()

	router.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	})

	return router
}
