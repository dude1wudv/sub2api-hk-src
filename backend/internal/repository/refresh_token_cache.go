package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

// consumeRefreshTokenScript atomically reads and deletes a refresh token.
// Rotation must only succeed for one concurrent caller, otherwise the same
// token can be exchanged twice (double-spend).
var consumeRefreshTokenScript = redis.NewScript(`
	local value = redis.call('GET', KEYS[1])
	if not value then
		return nil
	end
	redis.call('DEL', KEYS[1])
	return value
`)

const (
	refreshTokenKeyPrefix   = "refresh_token:"
	userRefreshTokensPrefix = "user_refresh_tokens:"
	tokenFamilyPrefix       = "token_family:"
)

// refreshTokenKey generates the Redis key for a refresh token.
func refreshTokenKey(tokenHash string) string {
	return refreshTokenKeyPrefix + tokenHash
}

// userRefreshTokensKey generates the Redis key for user's token set.
func userRefreshTokensKey(userID int64) string {
	return fmt.Sprintf("%s%d", userRefreshTokensPrefix, userID)
}

// tokenFamilyKey generates the Redis key for token family set.
func tokenFamilyKey(familyID string) string {
	return tokenFamilyPrefix + familyID
}

type refreshTokenCache struct {
	rdb *redis.Client
}

// NewRefreshTokenCache creates a new RefreshTokenCache implementation.
func NewRefreshTokenCache(rdb *redis.Client) service.RefreshTokenCache {
	return &refreshTokenCache{rdb: rdb}
}

func (c *refreshTokenCache) StoreRefreshToken(ctx context.Context, tokenHash string, data *service.RefreshTokenData, ttl time.Duration) error {
	key := refreshTokenKey(tokenHash)
	val, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal refresh token data: %w", err)
	}
	return c.rdb.Set(ctx, key, val, ttl).Err()
}

func (c *refreshTokenCache) GetRefreshToken(ctx context.Context, tokenHash string) (*service.RefreshTokenData, error) {
	key := refreshTokenKey(tokenHash)
	val, err := c.rdb.Get(ctx, key).Result()
	if err != nil {
		if err == redis.Nil {
			return nil, service.ErrRefreshTokenNotFound
		}
		return nil, err
	}
	var data service.RefreshTokenData
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		return nil, fmt.Errorf("unmarshal refresh token data: %w", err)
	}
	return &data, nil
}

func (c *refreshTokenCache) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	key := refreshTokenKey(tokenHash)
	return c.rdb.Del(ctx, key).Err()
}

var consumeRefreshTokenToTombstoneScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return 0 end
if string.find(cur, '"consumed":true', 1, true) then return 2 end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
return 1
`)

var reserveLeewayReissueScript = redis.NewScript(`
local cur = redis.call('GET', KEYS[1])
if not cur then return -1 end
if not string.find(cur, '"consumed":true', 1, true) then return -3 end
local n = tonumber(string.match(cur, '"leeway_reissues":(%d+)') or '0')
if n >= tonumber(ARGV[1]) then return -2 end
n = n + 1
local nxt
if string.find(cur, '"leeway_reissues":', 1, true) then
  nxt = string.gsub(cur, '"leeway_reissues":%d+', '"leeway_reissues":' .. n, 1)
else
  nxt = string.sub(cur, 1, -2) .. ',"leeway_reissues":' .. n .. '}'
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl < 1 then ttl = 1 end
redis.call('SET', KEYS[1], nxt, 'PX', ttl)
return n
`)

func (c *refreshTokenCache) ConsumeRefreshToken(ctx context.Context, tokenHash string) (*service.RefreshTokenData, error) {
	val, err := consumeRefreshTokenScript.Run(ctx, c.rdb, []string{refreshTokenKey(tokenHash)}).Text()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, service.ErrRefreshTokenNotFound
		}
		return nil, err
	}
	var data service.RefreshTokenData
	if err := json.Unmarshal([]byte(val), &data); err != nil {
		return nil, fmt.Errorf("unmarshal refresh token data: %w", err)
	}
	return &data, nil
}

func (c *refreshTokenCache) ConsumeRefreshTokenToTombstone(ctx context.Context, tokenHash string, tombstone *service.RefreshTokenData, ttl time.Duration) (service.RefreshConsumeOutcome, error) {
	val, err := json.Marshal(tombstone)
	if err != nil {
		return service.RefreshConsumeMissing, fmt.Errorf("marshal refresh token tombstone: %w", err)
	}
	ms := ttl.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	res, err := consumeRefreshTokenToTombstoneScript.Run(ctx, c.rdb, []string{refreshTokenKey(tokenHash)}, string(val), ms).Int()
	if err != nil {
		return service.RefreshConsumeMissing, err
	}
	switch res {
	case 1:
		return service.RefreshConsumeWon, nil
	case 2:
		return service.RefreshConsumeAlready, nil
	default:
		return service.RefreshConsumeMissing, nil
	}
}

func (c *refreshTokenCache) ReserveLeewayReissue(ctx context.Context, tokenHash string, maxReissues int) (service.RefreshLeewayOutcome, int, error) {
	res, err := reserveLeewayReissueScript.Run(ctx, c.rdb, []string{refreshTokenKey(tokenHash)}, maxReissues).Int()
	if err != nil {
		return service.RefreshLeewayMissing, 0, err
	}
	switch {
	case res > 0:
		return service.RefreshLeewayReserved, res, nil
	case res == -2:
		return service.RefreshLeewayCapped, maxReissues, nil
	case res == -3:
		return service.RefreshLeewayNotConsumed, 0, nil
	default:
		return service.RefreshLeewayMissing, 0, nil
	}
}

var _ service.RefreshTokenAtomicStore = (*refreshTokenCache)(nil)

func (c *refreshTokenCache) DeleteUserRefreshTokens(ctx context.Context, userID int64) error {
	// Get all token hashes for this user
	tokenHashes, err := c.GetUserTokenHashes(ctx, userID)
	if err != nil && err != redis.Nil {
		return fmt.Errorf("get user token hashes: %w", err)
	}

	if len(tokenHashes) == 0 {
		return nil
	}

	// Build keys to delete
	keys := make([]string, 0, len(tokenHashes)+1)
	for _, hash := range tokenHashes {
		keys = append(keys, refreshTokenKey(hash))
	}
	keys = append(keys, userRefreshTokensKey(userID))

	// Delete all keys in a pipeline
	pipe := c.rdb.Pipeline()
	for _, key := range keys {
		pipe.Del(ctx, key)
	}
	_, err = pipe.Exec(ctx)
	return err
}

// Keep member discovery and deletion atomic with concurrent refresh rotations.
var deleteRefreshTokenFamilyScript = redis.NewScript(`
local hashes = redis.call('SMEMBERS', KEYS[1])
for _, hash in ipairs(hashes) do
  redis.call('DEL', ARGV[1] .. hash)
end
return redis.call('DEL', KEYS[1])
`)

func (c *refreshTokenCache) DeleteTokenFamily(ctx context.Context, familyID string) error {
	return deleteRefreshTokenFamilyScript.Run(ctx, c.rdb, []string{tokenFamilyKey(familyID)}, refreshTokenKeyPrefix).Err()
}

// The user index also tracks other devices whose sessions may expire later.
var addToUserRefreshTokenSetScript = redis.NewScript(`
redis.call('SADD', KEYS[1], ARGV[1])
if redis.call('PTTL', KEYS[1]) < tonumber(ARGV[2]) then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return 1
`)

func (c *refreshTokenCache) AddToUserTokenSet(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error {
	return addToUserRefreshTokenSetScript.Run(ctx, c.rdb, []string{userRefreshTokensKey(userID)}, tokenHash, max(1, ttl.Milliseconds())).Err()
}

func (c *refreshTokenCache) AddToFamilyTokenSet(ctx context.Context, familyID string, tokenHash string, ttl time.Duration) error {
	key := tokenFamilyKey(familyID)
	pipe := c.rdb.Pipeline()
	pipe.SAdd(ctx, key, tokenHash)
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (c *refreshTokenCache) GetUserTokenHashes(ctx context.Context, userID int64) ([]string, error) {
	key := userRefreshTokensKey(userID)
	return c.rdb.SMembers(ctx, key).Result()
}

func (c *refreshTokenCache) GetFamilyTokenHashes(ctx context.Context, familyID string) ([]string, error) {
	key := tokenFamilyKey(familyID)
	return c.rdb.SMembers(ctx, key).Result()
}

func (c *refreshTokenCache) IsTokenInFamily(ctx context.Context, familyID string, tokenHash string) (bool, error) {
	key := tokenFamilyKey(familyID)
	return c.rdb.SIsMember(ctx, key, tokenHash).Result()
}
