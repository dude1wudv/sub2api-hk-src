package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	charityCostScale         = 1e8 // 1 USD = 1e8 nano-scale units, matching NUMERIC(20,8)
	charityDailyCacheTTL     = 48 * time.Hour
	charityConcurrencySlotTT = 10 * time.Minute
	charityRPMSlotWindow     = 60 * time.Second
)

type charityCache struct {
	rdb *redis.Client
}

// NewCharityCache 创建公益池 Redis 热路径缓存实现。
func NewCharityCache(rdb *redis.Client) service.CharityCache {
	return &charityCache{rdb: rdb}
}

func charityGroupCostKey(usageDate string) string {
	return "charity:usage:group:" + usageDate
}

func charityIPCostKey(usageDate, clientIP string) string {
	return "charity:usage:ip:" + usageDate + ":" + clientIP
}

func charityGlobalConcKey() string {
	return "charity:conc:global"
}

func charityGroupConcKey(groupID int64) string {
	return fmt.Sprintf("charity:conc:group:%d", groupID)
}

func charityIPConcKey(clientIP string) string {
	return "charity:conc:ip:" + clientIP
}

func charityAccountConcKey(accountID int64) string {
	return fmt.Sprintf("charity:conc:account:%d", accountID)
}

func charityIPRPMKey(clientIP string) string {
	return "charity:rpm:ip:" + clientIP
}

func usdToScaledInt(costUSD float64) int64 {
	if costUSD <= 0 || math.IsNaN(costUSD) || math.IsInf(costUSD, 0) {
		return 0
	}
	return int64(math.Round(costUSD * charityCostScale))
}

func scaledIntToUSD(v int64) float64 {
	if v <= 0 {
		return 0
	}
	return float64(v) / charityCostScale
}

func (c *charityCache) GetDailyGroupCosts(ctx context.Context, usageDate string) (map[int64]float64, bool, error) {
	if c == nil || c.rdb == nil {
		return nil, false, nil
	}
	key := charityGroupCostKey(usageDate)
	raw, err := c.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, false, err
	}
	if len(raw) == 0 {
		return nil, false, nil
	}
	out := make(map[int64]float64, len(raw))
	for field, valStr := range raw {
		if field == "_init" {
			continue
		}
		gid, parseErr := strconv.ParseInt(field, 10, 64)
		if parseErr != nil {
			continue
		}
		scaled, _ := strconv.ParseInt(valStr, 10, 64)
		out[gid] = scaledIntToUSD(scaled)
	}
	return out, true, nil
}

func (c *charityCache) SetDailyGroupCosts(ctx context.Context, usageDate string, costs map[int64]float64) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	key := charityGroupCostKey(usageDate)
	fields := make(map[string]any, len(costs)+1)
	fields["_init"] = "1"
	for gid, cost := range costs {
		fields[strconv.FormatInt(gid, 10)] = usdToScaledInt(cost)
	}
	pipe := c.rdb.TxPipeline()
	pipe.Del(ctx, key)
	pipe.HSet(ctx, key, fields)
	pipe.Expire(ctx, key, charityDailyCacheTTL)
	_, err := pipe.Exec(ctx)
	return err
}

func (c *charityCache) IncrDailyGroupCost(ctx context.Context, usageDate string, groupID int64, costUSD float64) error {
	if c == nil || c.rdb == nil || groupID <= 0 || costUSD <= 0 {
		return nil
	}
	delta := usdToScaledInt(costUSD)
	if delta <= 0 {
		return nil
	}
	key := charityGroupCostKey(usageDate)
	// 仅在缓存已初始化时递增，避免把半截数据写入缓存导致低估当日已用金额。
	const script = `
		if redis.call('EXISTS', KEYS[1]) == 1 then
			redis.call('HINCRBY', KEYS[1], ARGV[1], tonumber(ARGV[2]))
			redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3]))
		end
		return 1
	`
	return c.rdb.Eval(ctx, script, []string{key},
		strconv.FormatInt(groupID, 10),
		delta,
		int64(charityDailyCacheTTL.Seconds()),
	).Err()
}

func (c *charityCache) GetDailyIPCost(ctx context.Context, usageDate string, clientIP string) (float64, bool, error) {
	if c == nil || c.rdb == nil || strings.TrimSpace(clientIP) == "" {
		return 0, false, nil
	}
	valStr, err := c.rdb.Get(ctx, charityIPCostKey(usageDate, clientIP)).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	scaled, _ := strconv.ParseInt(valStr, 10, 64)
	return scaledIntToUSD(scaled), true, nil
}

func (c *charityCache) SetDailyIPCost(ctx context.Context, usageDate string, clientIP string, costUSD float64) error {
	if c == nil || c.rdb == nil || strings.TrimSpace(clientIP) == "" {
		return nil
	}
	return c.rdb.Set(ctx, charityIPCostKey(usageDate, clientIP), usdToScaledInt(costUSD), charityDailyCacheTTL).Err()
}

func (c *charityCache) IncrDailyIPCost(ctx context.Context, usageDate string, clientIP string, costUSD float64) error {
	if c == nil || c.rdb == nil || strings.TrimSpace(clientIP) == "" || costUSD <= 0 {
		return nil
	}
	delta := usdToScaledInt(costUSD)
	if delta <= 0 {
		return nil
	}
	const script = `
		if redis.call('EXISTS', KEYS[1]) == 1 then
			redis.call('INCRBY', KEYS[1], tonumber(ARGV[1]))
			redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
		end
		return 1
	`
	return c.rdb.Eval(ctx, script, []string{charityIPCostKey(usageDate, clientIP)},
		delta,
		int64(charityDailyCacheTTL.Seconds()),
	).Err()
}

func (c *charityCache) CheckAndIncrIPRPM(ctx context.Context, clientIP string, limit int) (bool, error) {
	if strings.TrimSpace(clientIP) == "" {
		return true, nil
	}
	return c.checkAndIncrRate(ctx, charityIPRPMKey(clientIP), limit, charityRPMSlotWindow)
}

func (c *charityCache) CheckAndIncrAccountRPM(ctx context.Context, accountID int64, limit int) (bool, error) {
	return c.checkAndIncrRate(ctx, fmt.Sprintf("charity:rpm:account:%d", accountID), limit, charityRPMSlotWindow)
}

func (c *charityCache) CheckAndIncrKeyResetRateLimit(ctx context.Context, accountID int64, limit int, window time.Duration) (bool, error) {
	return c.checkAndIncrRate(ctx, fmt.Sprintf("charity:key-reset:account:%d", accountID), limit, window)
}

func (c *charityCache) checkAndIncrRate(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	if c == nil || c.rdb == nil {
		return false, errors.New("charity rate limit cache unavailable")
	}
	windowMs := window.Milliseconds()
	if windowMs <= 0 {
		return false, errors.New("charity rate limit window must be at least one millisecond")
	}
	const script = `
		local now = redis.call('TIME')
		local nowMs = tonumber(now[1]) * 1000 + math.floor(tonumber(now[2]) / 1000)
		local windowMs = tonumber(ARGV[1])
		redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', nowMs - windowMs)
		if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[2]) then
			return 0
		end
		redis.call('ZADD', KEYS[1], nowMs, ARGV[3])
		redis.call('PEXPIRE', KEYS[1], windowMs)
		return 1
	`
	res, err := c.rdb.Eval(ctx, script, []string{key}, windowMs, limit, uuid.NewString()).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

// AcquireConcurrencySlots checks all dimensions before recording a lease.
func (c *charityCache) AcquireConcurrencySlots(
	ctx context.Context,
	requestID string,
	globalLimit int,
	groupID int64,
	groupLimit int,
	clientIP string,
	ipLimit int,
	accountID int64,
	accountLimit int,
) (bool, string, error) {
	if c == nil || c.rdb == nil {
		if globalLimit > 0 || groupLimit > 0 || accountLimit > 0 || (strings.TrimSpace(clientIP) != "" && ipLimit > 0) {
			return false, "", errors.New("charity concurrency cache unavailable")
		}
		return true, "", nil
	}
	nowMs := time.Now().UnixMilli()
	staleBefore := nowMs - charityConcurrencySlotTT.Milliseconds()
	ttlMs := (charityConcurrencySlotTT + time.Minute).Milliseconds()

	keys := charityConcurrencyKeys(groupID, clientIP, accountID)
	const script = `
		local reqID       = ARGV[1]
		local nowMs       = tonumber(ARGV[2])
		local staleBefore = tonumber(ARGV[3])
		local ttlMs       = tonumber(ARGV[4])
		local reasons = {'global', 'group', 'account', 'ip'}
		for i, key in ipairs(KEYS) do
			if key ~= '' then
				redis.call('ZREMRANGEBYSCORE', key, '-inf', staleBefore)
				local limit = tonumber(ARGV[4+i])
				if limit > 0 and redis.call('ZCARD', key) >= limit then
					return reasons[i]
				end
			end
		end
		for _, key in ipairs(KEYS) do
			if key ~= '' then
				redis.call('ZADD', key, nowMs, reqID)
				redis.call('PEXPIRE', key, ttlMs)
			end
		end
		return 'ok'
	`
	res, err := c.rdb.Eval(ctx, script, keys,
		requestID,
		nowMs,
		staleBefore,
		ttlMs,
		globalLimit,
		groupLimit,
		accountLimit,
		ipLimit,
	).Text()
	if err != nil {
		return false, "", err
	}
	if res == "ok" {
		return true, "", nil
	}
	return false, res, nil
}

func charityConcurrencyKeys(groupID int64, clientIP string, accountID int64) []string {
	keys := []string{charityGlobalConcKey(), "", "", ""}
	if groupID > 0 {
		keys[1] = charityGroupConcKey(groupID)
	}
	if accountID > 0 {
		keys[2] = charityAccountConcKey(accountID)
	}
	if strings.TrimSpace(clientIP) != "" {
		keys[3] = charityIPConcKey(clientIP)
	}
	return keys
}

func (c *charityCache) ReleaseConcurrencySlots(ctx context.Context, requestID string, groupID int64, clientIP string, accountID int64) error {
	if c == nil || c.rdb == nil || requestID == "" {
		return nil
	}
	const script = `
		for _, key in ipairs(KEYS) do
			if key ~= '' then
				redis.call('ZREM', key, ARGV[1])
			end
		end
		return 1
	`
	return c.rdb.Eval(ctx, script, charityConcurrencyKeys(groupID, clientIP, accountID), requestID).Err()
}

func (c *charityCache) GetLiveAccountConcurrency(ctx context.Context, accountID int64) (int, error) {
	counts, err := c.GetLiveAccountConcurrencies(ctx, []int64{accountID})
	return counts[accountID], err
}

func (c *charityCache) GetLiveAccountConcurrencies(ctx context.Context, accountIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(accountIDs))
	if c == nil || c.rdb == nil || len(accountIDs) == 0 {
		return out, nil
	}
	staleBefore := strconv.FormatInt(time.Now().UnixMilli()-charityConcurrencySlotTT.Milliseconds(), 10)
	pipe := c.rdb.Pipeline()
	counts := make(map[int64]*redis.IntCmd, len(accountIDs))
	for _, id := range accountIDs {
		if id <= 0 || counts[id] != nil {
			continue
		}
		key := charityAccountConcKey(id)
		pipe.ZRemRangeByScore(ctx, key, "-inf", staleBefore)
		counts[id] = pipe.ZCard(ctx, key)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	for id, count := range counts {
		out[id] = int(count.Val())
	}
	return out, nil
}

func (c *charityCache) GetLiveConcurrency(ctx context.Context, groupIDs []int64) (*service.CharityLiveConcurrency, error) {
	out := &service.CharityLiveConcurrency{
		ByGroup: make(map[int64]int, len(groupIDs)),
	}
	if c == nil || c.rdb == nil {
		return out, nil
	}
	staleBefore := strconv.FormatInt(time.Now().UnixMilli()-charityConcurrencySlotTT.Milliseconds(), 10)
	pipe := c.rdb.Pipeline()
	pipe.ZRemRangeByScore(ctx, charityGlobalConcKey(), "-inf", staleBefore)
	globalCmd := pipe.ZCard(ctx, charityGlobalConcKey())
	groupCmds := make(map[int64]*redis.IntCmd, len(groupIDs))
	for _, gid := range groupIDs {
		k := charityGroupConcKey(gid)
		pipe.ZRemRangeByScore(ctx, k, "-inf", staleBefore)
		groupCmds[gid] = pipe.ZCard(ctx, k)
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return out, err
	}
	out.Global = int(globalCmd.Val())
	for gid, cmd := range groupCmds {
		out.ByGroup[gid] = int(cmd.Val())
	}
	return out, nil
}

func (c *charityCache) GetLiveIPConcurrency(ctx context.Context, clientIP string) (int, error) {
	if c == nil || c.rdb == nil || strings.TrimSpace(clientIP) == "" {
		return 0, nil
	}
	k := charityIPConcKey(clientIP)
	staleBefore := strconv.FormatInt(time.Now().UnixMilli()-charityConcurrencySlotTT.Milliseconds(), 10)
	pipe := c.rdb.Pipeline()
	pipe.ZRemRangeByScore(ctx, k, "-inf", staleBefore)
	cntCmd := pipe.ZCard(ctx, k)
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return 0, err
	}
	return int(cntCmd.Val()), nil
}
