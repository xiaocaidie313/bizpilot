package config

import "os"

// 数据库类型
type DatabaseDriver string

const (
	DatabaseDriverPostgres DatabaseDriver = "postgres"
	DatabaseDriverMySQL    DatabaseDriver = "mysql"
)

// 数据库配置----从环境变量读取 密码不写进代码
type DatabaseConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	Database string
	Driver   DatabaseDriver
	SSLMode  string // PostgreSQL 连接方式----本地默认 disable
}

// 服务配置
type Config struct {
	HTTPAddr     string
	AgentEnvFile string
	Database     DatabaseConfig
}

// 加载配置----不设置环境变量时使用本地开发默认值
func Load() Config {
	driver := DatabaseDriver(env("DB_DRIVER", "postgres"))
	defaultPort, defaultUser := "5432", "postgres"
	if driver == DatabaseDriverMySQL {
		defaultPort, defaultUser = "3306", "root"
	}

	return Config{
		HTTPAddr:     env("HTTP_ADDR", ":8080"),
		AgentEnvFile: env("AGENT_ENV_FILE", "agent/.env"),
		Database: DatabaseConfig{
			Host:     env("DB_HOST", "127.0.0.1"),
			Port:     env("DB_PORT", defaultPort),
			Username: env("DB_USER", defaultUser),
			Password: os.Getenv("DB_PASSWORD"),
			Database: env("DB_NAME", "bizpilot"),
			Driver:   driver,
			SSLMode:  env("DB_SSLMODE", "disable"),
		},
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
