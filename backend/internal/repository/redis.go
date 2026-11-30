package repository

import (
	"crypto/tls"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"

	"github.com/redis/go-redis/v9"
)

// redisConnLifetimeJitterDivisor: ConnMaxLifetime 的抖动幅度 = 存活时间 / 10（即 ±10%），
// 让同一批建立的连接不在同一时刻集中到期、集中重建。
const redisConnLifetimeJitterDivisor = 10

// InitRedis 初始化 Redis 客户端
//
// 连接池参数（均可在 redis.* 配置里调整，默认值见 config.go）：
//  1. PoolSize: 控制最大并发连接数，同时作为背压阀；
//  2. MinIdleConns: 保持最小空闲连接，减少冷启动延迟；
//  3. MaxIdleConns: 空闲连接上限，超限归还直接关闭，使突发后的连接池快速收缩；
//  4. PoolFIFO + ConnMaxIdleTime + ConnMaxLifetime: FIFO 轮转配合惰性回收；
//  5. DialTimeout/ReadTimeout/WriteTimeout/PoolTimeout: 精确控制各阶段超时。
func InitRedis(cfg *config.Config) *redis.Client {
	client := redis.NewClient(buildRedisOptions(cfg))
	if cfg.Server.EnableServerTiming {
		client.AddHook(serverTimingRedisHook{})
	}
	return client
}

// buildRedisOptions 构建 Redis 连接选项
// 从配置文件读取连接池和超时参数，支持生产环境调优。
func buildRedisOptions(cfg *config.Config) *redis.Options {
	opts := &redis.Options{
		Addr:            cfg.Redis.Address(),
		Username:        cfg.Redis.Username,
		Password:        cfg.Redis.Password,
		DB:              cfg.Redis.DB,
		DialTimeout:     time.Duration(cfg.Redis.DialTimeoutSeconds) * time.Second,  // 建连超时
		ReadTimeout:     time.Duration(cfg.Redis.ReadTimeoutSeconds) * time.Second,  // 读取超时
		WriteTimeout:    time.Duration(cfg.Redis.WriteTimeoutSeconds) * time.Second, // 写入超时
		PoolSize:        cfg.Redis.PoolSize,                                         // 连接池大小
		MinIdleConns:    cfg.Redis.MinIdleConns,                                     // 最小空闲连接
		MaxIdleConns:    redisMaxIdleConns(cfg.Redis),                               // 空闲连接上限
		PoolFIFO:        cfg.Redis.PoolFIFO,                                         // 空闲连接 FIFO 轮转
		PoolTimeout:     time.Duration(cfg.Redis.PoolTimeoutMS) * time.Millisecond,  // 池耗尽等待上限
		ConnMaxIdleTime: redisConnMaxIdleTime(cfg.Redis.ConnMaxIdleTimeSeconds),     // 空闲连接最长存活
	}

	if lifetime := time.Duration(cfg.Redis.ConnMaxLifetimeSeconds) * time.Second; lifetime > 0 {
		opts.ConnMaxLifetime = lifetime
		opts.ConnMaxLifetimeJitter = lifetime / redisConnLifetimeJitterDivisor
	}

	if cfg.Redis.EnableTLS {
		opts.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: cfg.Redis.Host,
		}
	}

	return opts
}

// redisMaxIdleConns 把配置里的空闲连接上限规整成 go-redis 能用的值：
//   - 0 表示不限制，原样返回；
//   - 小于 MinIdleConns 时抬到 MinIdleConns，避免预热连接归还后立刻被关掉再补建；
//   - 大于 PoolSize 时收到 PoolSize。
func redisMaxIdleConns(r config.RedisConfig) int {
	maxIdle := r.MaxIdleConns
	if maxIdle <= 0 {
		return 0
	}
	if maxIdle < r.MinIdleConns {
		maxIdle = r.MinIdleConns
	}
	if r.PoolSize > 0 && maxIdle > r.PoolSize {
		maxIdle = r.PoolSize
	}
	return maxIdle
}

func redisConnMaxIdleTime(seconds int) time.Duration {
	if seconds <= 0 {
		return -1
	}
	return time.Duration(seconds) * time.Second
}
