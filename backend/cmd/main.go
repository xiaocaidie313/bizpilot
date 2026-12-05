package main

import (
	"bizpilot/internal/config"
	"bizpilot/internal/db"
	"bizpilot/internal/http"
	"bizpilot/internal/model"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"bizpilot/internal/types"
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// 启动入口----配置 数据库 建表 路由
func run() error {

	if err := godotenv.Load(); err != nil {
		log.Printf("加载 .env 文件失败: %v", err)
	}
	cfg := config.Load()
	// Reserve the port before migrations, models or background workers run.
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("HTTP 地址 %s 无法监听，请检查是否已启动另一个后端（go run 与 start-local.ps1 只能选择一个）: %w", cfg.HTTPAddr, err)
	}
	defer listener.Close()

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
	if err := db.Seed(database); err != nil {
		return fmt.Errorf("准备测试店铺失败: %w", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	var chat types.ChatModel
	if client, err := model.NewFromEnv(cfg.AgentEnvFile); err != nil {
		log.Printf("模型聊天未启用: %v", err)
	} else {
		chat = client
	}
	services := service.New(repo.New(database), chat)
	router := http.NewRouter(services)
	log.Printf("HTTP 服务监听 %s", listener.Addr())
	return serve(ctx, listener, router, services.RunDataTasks, services.RunBusinessTasks, services.RunAgentMaintenance, services.RunRadarCollector)
}
