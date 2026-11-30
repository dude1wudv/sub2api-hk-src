package repository

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestBuildRedisOptions(t *testing.T) {
	cfg := &config.Config{
		Redis: config.RedisConfig{
			Host:                   "localhost",
			Port:                   6379,
			Username:               "app-user",
			Password:               "secret",
			DB:                     2,
			DialTimeoutSeconds:     5,
			ReadTimeoutSeconds:     3,
			WriteTimeoutSeconds:    4,
			PoolSize:               100,
			MinIdleConns:           10,
			MaxIdleConns:           64,
			PoolFIFO:               true,
			PoolTimeoutMS:          1000,
			ConnMaxIdleTimeSeconds: 300,
			ConnMaxLifetimeSeconds: 1800,
		},
	}

	opts := buildRedisOptions(cfg)
	require.Equal(t, "localhost:6379", opts.Addr)
	require.Equal(t, "app-user", opts.Username)
	require.Equal(t, "secret", opts.Password)
	require.Equal(t, 2, opts.DB)
	require.Equal(t, 5*time.Second, opts.DialTimeout)
	require.Equal(t, 3*time.Second, opts.ReadTimeout)
	require.Equal(t, 4*time.Second, opts.WriteTimeout)
	require.Equal(t, 100, opts.PoolSize)
	require.Equal(t, 10, opts.MinIdleConns)
	require.Equal(t, 64, opts.MaxIdleConns)
	require.True(t, opts.PoolFIFO)
	require.Equal(t, time.Second, opts.PoolTimeout)
	require.Equal(t, 300*time.Second, opts.ConnMaxIdleTime)
	require.Equal(t, 1800*time.Second, opts.ConnMaxLifetime)
	require.Equal(t, 180*time.Second, opts.ConnMaxLifetimeJitter)
	require.Nil(t, opts.TLSConfig)

	// Zero ConnMaxIdleTimeSeconds disables idle eviction via -1 sentinel.
	cfgZero := &config.Config{
		Redis: config.RedisConfig{
			Host:         "localhost",
			PoolSize:     32,
			MinIdleConns: 16,
			MaxIdleConns: 8, // clamped up to MinIdleConns
		},
	}
	optsZero := buildRedisOptions(cfgZero)
	require.Equal(t, 16, optsZero.MaxIdleConns)
	require.Equal(t, time.Duration(-1), optsZero.ConnMaxIdleTime)
	require.Equal(t, time.Duration(0), optsZero.ConnMaxLifetime)

	// MaxIdleConns exceeding PoolSize is clamped to PoolSize.
	require.Equal(t, 32, redisMaxIdleConns(config.RedisConfig{PoolSize: 32, MinIdleConns: 4, MaxIdleConns: 128}))
	require.Equal(t, 0, redisMaxIdleConns(config.RedisConfig{PoolSize: 32, MinIdleConns: 4, MaxIdleConns: 0}))

	// Test case with TLS enabled
	cfgTLS := &config.Config{
		Redis: config.RedisConfig{
			Host:      "localhost",
			EnableTLS: true,
		},
	}
	optsTLS := buildRedisOptions(cfgTLS)
	require.NotNil(t, optsTLS.TLSConfig)
	require.Equal(t, "localhost", optsTLS.TLSConfig.ServerName)
}
