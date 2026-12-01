package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	charitySessionPrefix        = "charity:session:"
	charityAccountSessionPrefix = "charity:account_sessions:"
)

var errCharityAuthCacheUnavailable = errors.New("charity auth cache unavailable")

func (c *charityCache) SaveOAuthState(ctx context.Context, token, value string, ttl time.Duration) error {
	return c.saveOAuthValue(ctx, "charity:oauth:state:"+token, value, ttl)
}

func (c *charityCache) ConsumeOAuthState(ctx context.Context, token string) (string, error) {
	return c.consumeOAuthValue(ctx, "charity:oauth:state:"+token)
}

func (c *charityCache) SaveOAuthTicket(ctx context.Context, token, value string, ttl time.Duration) error {
	return c.saveOAuthValue(ctx, "charity:oauth:ticket:"+token, value, ttl)
}

func (c *charityCache) ConsumeOAuthTicket(ctx context.Context, token string) (string, error) {
	return c.consumeOAuthValue(ctx, "charity:oauth:ticket:"+token)
}

func (c *charityCache) saveOAuthValue(ctx context.Context, key, value string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errCharityAuthCacheUnavailable
	}
	if ttl <= 0 {
		return errors.New("charity OAuth TTL must be positive")
	}
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

func (c *charityCache) consumeOAuthValue(ctx context.Context, key string) (string, error) {
	if c == nil || c.rdb == nil {
		return "", errCharityAuthCacheUnavailable
	}
	value, err := c.rdb.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	return value, err
}

func (c *charityCache) CreateSession(ctx context.Context, hash string, accountID int64, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return errCharityAuthCacheUnavailable
	}
	ttlMs := ttl.Milliseconds()
	if hash == "" || accountID <= 0 || ttlMs <= 0 {
		return errors.New("charity session needs a hash, an account and a positive TTL")
	}
	const script = `
		local ttlMs = tonumber(ARGV[3])
		if not redis.call('SET', KEYS[1], ARGV[1], 'PX', ttlMs, 'NX') then
			return 0
		end
		local now = redis.call('TIME')
		local nowMs = tonumber(now[1]) * 1000 + math.floor(tonumber(now[2]) / 1000)
		redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', nowMs)
		local indexTTL = redis.call('PTTL', KEYS[2])
		redis.call('ZADD', KEYS[2], nowMs + ttlMs, ARGV[2])
		if indexTTL < ttlMs then
			redis.call('PEXPIRE', KEYS[2], ttlMs)
		end
		return 1
	`
	id := strconv.FormatInt(accountID, 10)
	created, err := c.rdb.Eval(ctx, script, []string{charitySessionPrefix + hash, charityAccountSessionPrefix + id}, id, hash, ttlMs).Bool()
	if err == nil && !created {
		return errors.New("charity session already exists")
	}
	return err
}

func (c *charityCache) GetSession(ctx context.Context, hash string) (int64, error) {
	if c == nil || c.rdb == nil {
		return 0, errCharityAuthCacheUnavailable
	}
	accountID, err := c.rdb.Get(ctx, charitySessionPrefix+hash).Int64()
	if errors.Is(err, redis.Nil) {
		return 0, nil
	}
	return accountID, err
}

func (c *charityCache) DeleteSession(ctx context.Context, hash string) error {
	if c == nil || c.rdb == nil {
		return errCharityAuthCacheUnavailable
	}
	const script = `
		local accountID = redis.call('GETDEL', KEYS[1])
		if accountID then
			redis.call('ZREM', ARGV[1] .. accountID, ARGV[2])
		end
		return 1
	`
	return c.rdb.Eval(ctx, script, []string{charitySessionPrefix + hash}, charityAccountSessionPrefix, hash).Err()
}

func (c *charityCache) RevokeAccountSessions(ctx context.Context, accountID int64) error {
	if c == nil || c.rdb == nil {
		return errCharityAuthCacheUnavailable
	}
	const script = `
		for _, hash in ipairs(redis.call('ZRANGE', KEYS[1], 0, -1)) do
			local key = ARGV[1] .. hash
			if redis.call('GET', key) == ARGV[2] then
				redis.call('DEL', key)
			end
		end
		redis.call('DEL', KEYS[1])
		return 1
	`
	id := strconv.FormatInt(accountID, 10)
	return c.rdb.Eval(ctx, script, []string{charityAccountSessionPrefix + id}, charitySessionPrefix, id).Err()
}
