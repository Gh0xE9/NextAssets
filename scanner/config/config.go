package config

import (
	"log"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Mysql MysqlConfig
}

type MysqlConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	Database string
}

var cfg *Config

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

func defaultConfig() *Config {
	return &Config{Mysql: MysqlConfig{
		Host:     "127.0.0.1",
		Port:     5432,
		Username: "nextassets",
		Password: "nextassets",
		Database: "nextassets",
	}}
}

func applyEnvOverrides() {
	cfg.Mysql.Host = envOrDefault("NEXTASSETS_MYSQL_HOST", cfg.Mysql.Host)
	cfg.Mysql.Port = envOrDefaultInt("NEXTASSETS_MYSQL_PORT", cfg.Mysql.Port)
	cfg.Mysql.Username = envOrDefault("NEXTASSETS_MYSQL_USERNAME", cfg.Mysql.Username)
	cfg.Mysql.Password = envOrDefault("NEXTASSETS_MYSQL_PASSWORD", cfg.Mysql.Password)
	cfg.Mysql.Database = envOrDefault("NEXTASSETS_MYSQL_DATABASE", cfg.Mysql.Database)
}

func LoadConfig(path string) *Config {
	file, err := os.Open(path)
	if err != nil {
		return LoadConfigTolerant(path)
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	cfg = defaultConfig()
	if err := decoder.Decode(cfg); err != nil {
		log.Fatalf("cannot parse the config file: %v", err)
	}
	applyEnvOverrides()
	return cfg
}

func LoadConfigTolerant(path string) *Config {
	file, err := os.Open(path)
	if err != nil {
		cfg = defaultConfig()
		applyEnvOverrides()
		return cfg
	}
	defer file.Close()

	decoder := yaml.NewDecoder(file)
	cfg = defaultConfig()
	if err := decoder.Decode(cfg); err != nil {
		log.Printf("Notice: failed to parse the config file, using defaults: %v", err)
	}
	applyEnvOverrides()
	return cfg
}

func GetConfig() *Config {
	return cfg
}
