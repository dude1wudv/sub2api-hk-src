package repository

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// redisPoolNearCapacityPercent: 池里的连接数超过 PoolSize 的这个百分比就升级成 WARN。
const redisPoolNearCapacityPercent = 80

// redisPoolSample 是 go-redis 连接池统计的一份拷贝。
type redisPoolSample struct {
	Total   uint32 // 池里现有连接数（含空闲和在用）
	Idle    uint32 // 其中空闲的
	Pending uint32 // 此刻正在排队等连接的请求数
	PubSub  uint32 // Subscribe 占用的独立连接数

	Hits     uint32 // 命中空闲连接
	Misses   uint32 // 没有空闲连接、新建了连接
	Timeouts uint32 // 等连接超时（redis: connection pool timeout）
	Stale    uint32 // 被池关闭并移出的连接
	Waits    uint32 // 需要排队等连接的次数
}

func sampleRedisPoolStats(s *redis.PoolStats) redisPoolSample {
	if s == nil {
		return redisPoolSample{}
	}
	return redisPoolSample{
		Total:    s.TotalConns,
		Idle:     s.IdleConns,
		Pending:  s.PendingRequests,
		PubSub:   s.PubSubStats.Active,
		Hits:     s.Hits,
		Misses:   s.Misses,
		Timeouts: s.Timeouts,
		Stale:    s.StaleConns,
		Waits:    s.WaitCount,
	}
}

type redisPoolReport struct {
	Level   zapcore.Level
	Message string
	Fields  []zap.Field
}

// buildRedisPoolReport 决定这一轮要不要写日志、写成什么级别：
//   - 连接数超过 PoolSize 的 80%，或这一轮出现了池超时：WARN；
//   - 否则只在统计相比上一轮有变化时写 INFO。
func buildRedisPoolReport(prev, cur redisPoolSample, poolSize int) (redisPoolReport, bool) {
	nearCapacity := poolSize > 0 && uint64(cur.Total)*100 > uint64(poolSize)*redisPoolNearCapacityPercent
	timeoutsDelta := cur.Timeouts - prev.Timeouts
	if !nearCapacity && timeoutsDelta == 0 && cur == prev {
		return redisPoolReport{}, false
	}

	report := redisPoolReport{
		Level:   zapcore.InfoLevel,
		Message: "redis pool stats",
		Fields: []zap.Field{
			zap.Int("pool_size", poolSize),
			zap.Uint32("total_conns", cur.Total),
			zap.Uint32("idle_conns", cur.Idle),
			zap.Uint32("pending_requests", cur.Pending),
			zap.Uint32("pubsub_conns", cur.PubSub),
			zap.Uint32("hits_delta", cur.Hits-prev.Hits),
			zap.Uint32("misses_delta", cur.Misses-prev.Misses),
			zap.Uint32("timeouts_delta", timeoutsDelta),
			zap.Uint32("stale_delta", cur.Stale-prev.Stale),
			zap.Uint32("waits_delta", cur.Waits-prev.Waits),
		},
	}
	if nearCapacity || timeoutsDelta > 0 {
		report.Level = zapcore.WarnLevel
		report.Message = "redis pool under pressure"
		report.Fields = append(report.Fields,
			zap.Bool("near_capacity", nearCapacity),
			zap.Bool("pool_timeouts", timeoutsDelta > 0),
		)
	}
	return report, true
}

func emitRedisPoolReport(r redisPoolReport) {
	if ce := logger.L().Check(r.Level, r.Message); ce != nil {
		ce.Write(r.Fields...)
	}
}

// observeRedisPool 打印最终生效的连接池参数（不含密码与地址），并按配置启动周期性状态日志。
func observeRedisPool(client *redis.Client, cfg *config.Config) *redisPoolMonitor {
	if client == nil || cfg == nil {
		return nil
	}
	opts := client.Options()
	logger.L().Info("redis pool configured", redisPoolLogFields(opts)...)
	return startRedisPoolMonitor(client, opts.PoolSize, time.Duration(cfg.Redis.PoolStatsIntervalSeconds)*time.Second)
}

func redisPoolLogFields(opts *redis.Options) []zap.Field {
	nonNegative := func(d time.Duration) time.Duration {
		if d < 0 {
			return 0
		}
		return d
	}
	return []zap.Field{
		zap.Int("pool_size", opts.PoolSize),
		zap.Int("min_idle_conns", opts.MinIdleConns),
		zap.Int("max_idle_conns", opts.MaxIdleConns),
		zap.Bool("pool_fifo", opts.PoolFIFO),
		zap.Duration("pool_timeout", opts.PoolTimeout),
		zap.Duration("conn_max_idle_time", nonNegative(opts.ConnMaxIdleTime)),
		zap.Duration("conn_max_lifetime", nonNegative(opts.ConnMaxLifetime)),
		zap.Duration("conn_max_lifetime_jitter", nonNegative(opts.ConnMaxLifetimeJitter)),
		zap.Duration("dial_timeout", opts.DialTimeout),
		zap.Duration("read_timeout", opts.ReadTimeout),
		zap.Duration("write_timeout", opts.WriteTimeout),
		zap.Int("max_retries", opts.MaxRetries),
		zap.Bool("tls", opts.TLSConfig != nil),
	}
}

type redisPoolSource interface {
	sample() redisPoolSample
	closed() bool
}

type redisClientPoolSource struct{ client *redis.Client }

func (s redisClientPoolSource) sample() redisPoolSample {
	return sampleRedisPoolStats(s.client.PoolStats())
}

func (s redisClientPoolSource) closed() bool {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return errors.Is(s.client.Ping(ctx).Err(), redis.ErrClosed)
}

type redisPoolMonitor struct {
	stopOnce sync.Once
	stopCh   chan struct{}
	doneCh   chan struct{}
}

func startRedisPoolMonitor(client *redis.Client, poolSize int, interval time.Duration) *redisPoolMonitor {
	if client == nil || interval <= 0 {
		return nil
	}
	return runRedisPoolMonitor(redisClientPoolSource{client: client}, poolSize, interval, emitRedisPoolReport)
}

func runRedisPoolMonitor(src redisPoolSource, poolSize int, interval time.Duration, emit func(redisPoolReport)) *redisPoolMonitor {
	m := &redisPoolMonitor{stopCh: make(chan struct{}), doneCh: make(chan struct{})}
	go func() {
		defer close(m.doneCh)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		var prev redisPoolSample
		for {
			select {
			case <-m.stopCh:
				return
			case <-ticker.C:
			}
			cur := src.sample()
			if cur.Total == 0 && src.closed() {
				return
			}
			if report, ok := buildRedisPoolReport(prev, cur, poolSize); ok {
				emit(report)
			}
			prev = cur
		}
	}()
	return m
}

func (m *redisPoolMonitor) Stop() {
	if m == nil {
		return
	}
	m.stopOnce.Do(func() { close(m.stopCh) })
	<-m.doneCh
}

func (m *redisPoolMonitor) Done() <-chan struct{} {
	if m == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return m.doneCh
}
