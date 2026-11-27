package db

import (
	"testing"
	"time"

	"bizpilot/internal/config"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
)

// 密码带空格和特殊字符时----实际驱动也要能正确读回
func TestPostgresDSNPreservesCredentials(t *testing.T) {
	cfg := config.DatabaseConfig{
		Host: "::1", Port: "5432", Username: "biz user",
		Password: "pa ss'@:/%?#\\", Database: "biz pilot",
		Driver: config.DatabaseDriverPostgres, SSLMode: "disable",
	}
	driver, err := dbDriver(cfg)
	if err != nil {
		t.Fatal(err)
	}
	postgresDriver, ok := driver.(*postgres.Dialector)
	if !ok {
		t.Fatal("PostgreSQL 配置应选择 PostgreSQL 驱动")
	}
	parsed, err := pgx.ParseConfig(postgresDriver.DSN)
	if err != nil {
		t.Fatalf("PostgreSQL 驱动解析失败: %v", err)
	}
	if parsed.User != cfg.Username || parsed.Password != cfg.Password || parsed.Database != cfg.Database || parsed.Host != cfg.Host || parsed.Port != 5432 {
		t.Fatal("PostgreSQL 连接信息解析后发生变化")
	}
	if parsed.ConnectTimeout != 5*time.Second {
		t.Fatal("PostgreSQL 连接超时未生效")
	}
}

func TestMySQLDSNPreservesCredentials(t *testing.T) {
	cfg := config.DatabaseConfig{
		Host: "::1", Port: "3306", Username: "bizpilot",
		Password: "pa ss'@:/%?#\\", Database: "biz pilot",
		Driver: config.DatabaseDriverMySQL,
	}
	driver, err := dbDriver(cfg)
	if err != nil {
		t.Fatal(err)
	}
	mysqlDriver, ok := driver.(*mysql.Dialector)
	if !ok {
		t.Fatal("MySQL 配置应选择 MySQL 驱动")
	}
	parsed, err := mysqldriver.ParseDSN(mysqlDriver.DSN)
	if err != nil {
		t.Fatalf("MySQL 驱动解析失败: %v", err)
	}
	if parsed.User != cfg.Username || parsed.Passwd != cfg.Password || parsed.DBName != cfg.Database || parsed.Addr != "[::1]:3306" {
		t.Fatal("MySQL 连接信息解析后发生变化")
	}
	if !parsed.ParseTime || parsed.Timeout != 5*time.Second {
		t.Fatal("MySQL 时间解析或连接超时未生效")
	}
}

func TestNewDBRejectsUnknownDriver(t *testing.T) {
	if _, err := NewDB(config.DatabaseConfig{Driver: "unknown"}); err == nil {
		t.Fatal("不支持的数据库类型应该直接返回错误")
	}
}
