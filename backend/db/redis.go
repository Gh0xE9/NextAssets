package data

import (
	"context"
	"fmt"
	"github.com/Gh0xE9/NextAssets/backend/config"
	"sync"

	"github.com/redis/go-redis/v9"
)

var (
	redisClient *redis.Client
	once        sync.Once
)

func RedisClient() *redis.Client {
	once.Do(func() {
		cfg := config.Get().Redis
		redisClient = redis.NewClient(&redis.Options{
			Addr:     fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
			Password: cfg.Password,
			DB:       0,
		})
	})
	return redisClient
}

// 测试连接
func PingRedis() error {
	return RedisClient().Ping(context.Background()).Err()
}
