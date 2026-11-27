package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 路由入口----后面在这里接业务接口
func SetupRouter(db *gorm.DB) *gin.Engine {
	return SetupRouterWithContext(context.Background(), db)
}

func SetupRouterWithContext(ctx context.Context, db *gorm.DB) *gin.Engine {
	router := gin.Default()

	// 健康检查----这里只检查 HTTP 服务是否存活
	router.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "OK"})
	})

	return router
}
