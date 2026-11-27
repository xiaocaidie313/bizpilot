package config

import "testing"

func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HTTP_ADDR", "DB_DRIVER", "DB_HOST", "DB_PORT", "DB_USER",
		"DB_PASSWORD", "DB_NAME", "DB_SSLMODE",
	} {
		t.Setenv(key, "")
	}
}

// 切换数据库时----默认端口和账号也要一起切换
func TestLoadMySQLDefaults(t *testing.T) {
	clearConfigEnv(t)
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("DB_PASSWORD", " password with spaces ")
	cfg := Load()
	if cfg.Database.Port != "3306" || cfg.Database.Username != "root" {
		t.Fatalf("MySQL 配置不正确: port=%s user=%q", cfg.Database.Port, cfg.Database.Username)
	}
	if cfg.Database.Password != " password with spaces " {
		t.Fatal("密码中的空格不应该被修改")
	}
}
