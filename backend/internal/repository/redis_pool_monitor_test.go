package repository

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zapcore"
)

func TestBuildRedisPoolReport(t *testing.T) {
	prev := redisPoolSample{Total: 10, Idle: 5, Hits: 100}

	// No change and below pressure threshold -> skipped.
	_, ok := buildRedisPoolReport(prev, prev, 100)
	require.False(t, ok)

	// Normal change -> INFO.
	cur := redisPoolSample{Total: 12, Idle: 4, Hits: 110, Misses: 2}
	rep, ok := buildRedisPoolReport(prev, cur, 100)
	require.True(t, ok)
	require.Equal(t, zapcore.InfoLevel, rep.Level)
	require.Equal(t, "redis pool stats", rep.Message)

	// Near capacity (>80%) -> WARN even if sample unchanged.
	high := redisPoolSample{Total: 81, Idle: 1}
	rep, ok = buildRedisPoolReport(high, high, 100)
	require.True(t, ok)
	require.Equal(t, zapcore.WarnLevel, rep.Level)
	require.Equal(t, "redis pool under pressure", rep.Message)

	// Timeout delta > 0 -> WARN.
	withTimeout := prev
	withTimeout.Timeouts = 1
	rep, ok = buildRedisPoolReport(prev, withTimeout, 100)
	require.True(t, ok)
	require.Equal(t, zapcore.WarnLevel, rep.Level)
}

type fakeRedisPoolSource struct {
	sampleVal atomic.Pointer[redisPoolSample]
	isClosed  atomic.Bool
}

func (f *fakeRedisPoolSource) sample() redisPoolSample {
	if v := f.sampleVal.Load(); v != nil {
		return *v
	}
	return redisPoolSample{}
}

func (f *fakeRedisPoolSource) closed() bool { return f.isClosed.Load() }

func TestRedisPoolMonitorStopsOnClientClose(t *testing.T) {
	src := &fakeRedisPoolSource{}
	var emitted atomic.Int32
	s1 := redisPoolSample{Total: 5, Hits: 3}
	src.sampleVal.Store(&s1)

	m := runRedisPoolMonitor(src, 100, 10*time.Millisecond, func(redisPoolReport) {
		emitted.Add(1)
	})
	require.Eventually(t, func() bool { return emitted.Load() >= 1 }, time.Second, 10*time.Millisecond)

	s0 := redisPoolSample{Total: 0}
	src.sampleVal.Store(&s0)
	src.isClosed.Store(true)

	select {
	case <-m.Done():
	case <-time.After(time.Second):
		t.Fatal("redisPoolMonitor did not exit after client closed")
	}

	// Disabled when interval == 0.
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	defer func() { _ = client.Close() }()
	require.Nil(t, observeRedisPool(client, &config.Config{}))
}
