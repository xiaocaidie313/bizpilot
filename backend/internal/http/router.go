package http

import (
	"bizpilot/internal/handler"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"context"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// HTTP 包只负责依赖装配，业务处理位于 handler → service → repo。
func SetupRouter(db *gorm.DB) *gin.Engine { return SetupRouterWithContext(context.Background(), db) }
func SetupRouterWithContext(_ context.Context, db *gorm.DB) *gin.Engine {
	return NewRouter(service.New(repo.New(db)))
}
func NewRouter(s *service.Service) *gin.Engine {
	router := gin.Default()
	router.HandleMethodNotAllowed = true
	handler.New(s).Register(router)
	return router
}
