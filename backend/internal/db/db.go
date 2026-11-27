package db

import (
	"fmt"
	"log"

	"bizpilot/internal/types"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type DatabaseDriver string

const (
	DatabaseDriverPostgres DatabaseDriver = "postgres"
	DatabaseDriverMySQL    DatabaseDriver = "mysql"
)

type dbConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	Database string
	Driver   DatabaseDriver
}

func NewDB(config dbConfig) *gorm.DB {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable", config.Host, config.Port, config.Username, config.Password, config.Database)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	return db
}

func dbDSN(config dbConfig) string {
	switch config.Driver {
	case "postgres":
		return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable", config.Host, config.Port, config.Username, config.Password, config.Database)
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local", config.Username, config.Password, config.Host, config.Port, config.Database)
	default:
		log.Fatalf("Unsupported database driver: %s", config.Driver)
	}
	return ""
}

func AutoMigrate(db *gorm.DB) {
	err := db.AutoMigrate(&types.User{})
	if err != nil {
		log.Fatalf("Failed to auto migrate: %v", err)
	}
}
