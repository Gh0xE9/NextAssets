package config

import (
	"os"
	"strconv"
)

var Cfg *Config

type Server struct {
	Host string
	Port int
}

type Mysql struct {
	Host     string
	Port     int
	Username string
	Password string
	Database string
}

type Redis struct {
	Host     string
	Port     int
	Password string
}

type Config struct {
	Server Server
	Mysql  Mysql
	Redis  Redis
}

func Get() *Config {
	return Cfg
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envOrDefaultInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// Init 仅从环境变量读取基础设施连接信息（数据库 / Redis）。
// 业务配置一律存放在数据库 system_settings 表中，通过前端「系统设置」页管理。
func Init() {
	Cfg = &Config{
		Server: Server{
			Host: envOrDefault("NEXTASSETS_SERVER_HOST", "127.0.0.1"),
			Port: envOrDefaultInt("NEXTASSETS_SERVER_PORT", 8080),
		},
		Mysql: Mysql{
			Host:     envOrDefault("NEXTASSETS_MYSQL_HOST", "127.0.0.1"),
			Port:     envOrDefaultInt("NEXTASSETS_MYSQL_PORT", 5432),
			Username: envOrDefault("NEXTASSETS_MYSQL_USERNAME", "nextassets"),
			Password: envOrDefault("NEXTASSETS_MYSQL_PASSWORD", "nextassets"),
			Database: envOrDefault("NEXTASSETS_MYSQL_DATABASE", "nextassets"),
		},
		Redis: Redis{
			Host:     envOrDefault("NEXTASSETS_REDIS_HOST", "127.0.0.1"),
			Port:     envOrDefaultInt("NEXTASSETS_REDIS_PORT", 6379),
			Password: envOrDefault("NEXTASSETS_REDIS_PASSWORD", ""),
		},
	}
}
