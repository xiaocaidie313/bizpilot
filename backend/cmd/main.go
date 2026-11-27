package main

import (
	"fmt"
	"log"

	"bizpilot/internal/config"
	"bizpilot/internal/db"
	"bizpilot/internal/http"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// 启动入口----配置 数据库 建表 路由
func run() error {
	cfg := config.Load()

	database, err := db.NewDB(cfg.Database)
	if err != nil {
		return fmt.Errorf("连接数据库失败: %w", err)
	}
	sqlDB, err := database.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}
	defer sqlDB.Close()

	// 开发阶段自动建表----正式部署时再使用版本化迁移
	if err := db.AutoMigrate(database); err != nil {
		return err
	}

	router := http.SetupRouter(database)
	if err := router.Run(cfg.HTTPAddr); err != nil {
		return fmt.Errorf("启动 HTTP 服务失败: %w", err)
	}
	return nil
}
