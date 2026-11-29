package main

import (
	"bizpilot/internal/config"
	"bizpilot/internal/db"
	"bizpilot/internal/repo"
	"bizpilot/internal/service"
	"context"
	"github.com/joho/godotenv"
	"log"
)

// 准备演示数据----在 backend 目录执行 go run ./cmd/seed
func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	database, e := db.NewDB(cfg.Database)
	if e != nil {
		log.Fatal(e)
	}
	connection, e := database.DB()
	if e != nil {
		log.Fatal(e)
	}
	defer connection.Close()
	if e = db.AutoMigrate(database); e != nil {
		log.Fatal(e)
	}
	if e = db.Seed(database); e != nil {
		log.Fatal(e)
	}
	if e = service.New(repo.New(database)).SeedDemo(context.Background()); e != nil {
		log.Fatal(e)
	}
	log.Print("演示数据已准备：3 个商品、2 位客户、7 笔历史成交；重复运行不重复写入")
}
