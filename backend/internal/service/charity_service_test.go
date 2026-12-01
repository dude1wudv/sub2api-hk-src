package service

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

type stubCharityRepo struct {
	settings   *CharityPoolSettings
	groups     map[int64]*CharityGroup
	nextID     int64
	daily      map[string][]CharityGroupDailyUsage
	ipDaily    map[string]*CharityIPDailyUsage
	trend      []CharityDailyTrendPoint
	dailyErr   error
	ipDailyErr error
}

func newStubCharityRepo() *stubCharityRepo {
	sysUID := int64(999)
	return &stubCharityRepo{
		settings: &CharityPoolSettings{
			Enabled:          true,
			DailyBudgetUSD:   100.0,
			MaxConcurrency:   20,
			AutoRotateDaily:  true,
			RotationTimezone: CharityDefaultTimezone,
			SiteTitle:        "XJTU Free AI",
			HostAllowlist:    []string{"free.xjtu.shop"},
			SystemUserID:     &sysUID,
		},
		groups:  map[int64]*CharityGroup{},
		nextID:  1,
		daily:   map[string][]CharityGroupDailyUsage{},
		ipDaily: map[string]*CharityIPDailyUsage{},
	}
}

func (r *stubCharityRepo) GetSettings(context.Context) (*CharityPoolSettings, error) {
	cp := *r.settings
	cp.HostAllowlist = append([]string(nil), r.settings.HostAllowlist...)
	return &cp, nil
}
func (r *stubCharityRepo) UpdateSettings(_ context.Context, s *CharityPoolSettings) (*CharityPoolSettings, error) {
	cp := *s
	cp.SystemUserID = r.settings.SystemUserID
	r.settings = &cp
	return r.GetSettings(context.Background())
}
func (r *stubCharityRepo) SetSystemUserID(_ context.Context, uid int64) error {
	r.settings.SystemUserID = &uid
	return nil
}
func (r *stubCharityRepo) ListGroups(context.Context) ([]CharityGroup, error) {
	out := make([]CharityGroup, 0, len(r.groups))
	for _, g := range r.groups {
		out = append(out, *g)
	}
	return out, nil
}
func (r *stubCharityRepo) GetGroupByID(_ context.Context, id int64) (*CharityGroup, error) {
	g, ok := r.groups[id]
	if !ok {
		return nil, ErrCharityGroupNotFound
	}
	cp := *g
	return &cp, nil
}
func (r *stubCharityRepo) GetGroupByGroupID(_ context.Context, gid int64) (*CharityGroup, error) {
	for _, g := range r.groups {
		if g.GroupID == gid {
			cp := *g
			return &cp, nil
		}
	}
	return nil, ErrCharityGroupNotFound
}
func (r *stubCharityRepo) GetGroupByActiveAPIKeyID(_ context.Context, keyID int64) (*CharityGroup, error) {
	for _, g := range r.groups {
		if g.ActiveAPIKeyID != nil && *g.ActiveAPIKeyID == keyID {
			cp := *g
			return &cp, nil
		}
	}
	return nil, ErrCharityGroupNotFound
}
func (r *stubCharityRepo) CreateGroup(_ context.Context, g *CharityGroup) (*CharityGroup, error) {
	cp := *g
	cp.ID = r.nextID
	r.nextID++
	cp.GroupStatus = StatusActive
	r.groups[cp.ID] = &cp
	return r.GetGroupByID(context.Background(), cp.ID)
}
func (r *stubCharityRepo) UpdateGroup(_ context.Context, g *CharityGroup) (*CharityGroup, error) {
	cur, ok := r.groups[g.ID]
	if !ok {
		return nil, ErrCharityGroupNotFound
	}
	cur.DisplayName = g.DisplayName
	cur.Description = g.Description
	cur.Enabled = g.Enabled
	cur.DailyLimitUSD = g.DailyLimitUSD
	cur.MaxConcurrency = g.MaxConcurrency
	cur.SortOrder = g.SortOrder
	return r.GetGroupByID(context.Background(), g.ID)
}
func (r *stubCharityRepo) DeleteGroup(_ context.Context, id int64) error {
	delete(r.groups, id)
	return nil
}
func (r *stubCharityRepo) SetActiveAPIKey(_ context.Context, id int64, keyID *int64, rotatedDate string, rotatedAt time.Time) error {
	cur, ok := r.groups[id]
	if !ok {
		return ErrCharityGroupNotFound
	}
	cur.ActiveAPIKeyID = keyID
	cur.LastRotatedDate = rotatedDate
	cur.LastRotatedAt = &rotatedAt
	return nil
}
func (r *stubCharityRepo) GetDailyGroupUsage(_ context.Context, usageDate string) ([]CharityGroupDailyUsage, error) {
	return r.daily[usageDate], r.dailyErr
}
func (r *stubCharityRepo) GetDailyIPUsage(_ context.Context, usageDate string, clientIP string) (*CharityIPDailyUsage, error) {
	if r.ipDailyErr != nil {
		return nil, r.ipDailyErr
	}
	if u, ok := r.ipDaily[usageDate+"|"+clientIP]; ok {
		return u, nil
	}
	return &CharityIPDailyUsage{UsageDate: usageDate, ClientIP: clientIP}, nil
}
func (r *stubCharityRepo) GetDailyTrend(context.Context, int) ([]CharityDailyTrendPoint, error) {
	return r.trend, nil
}

type stubCharityCache struct {
	groupCosts     map[string]map[int64]float64
	ipCosts        map[string]float64
	rpmCount       map[string]int
	globalSlot     map[string]bool
	groupSlot      map[int64]map[string]bool
	ipSlot         map[string]map[string]bool
	rotLocks       map[string]bool
	rpmErr         error
	concurrencyErr error
}

func newStubCharityCache() *stubCharityCache {
	return &stubCharityCache{
		groupCosts: map[string]map[int64]float64{},
		ipCosts:    map[string]float64{},
		rpmCount:   map[string]int{},
		globalSlot: map[string]bool{},
		groupSlot:  map[int64]map[string]bool{},
		ipSlot:     map[string]map[string]bool{},
		rotLocks:   map[string]bool{},
	}
}

func (c *stubCharityCache) GetDailyGroupCosts(_ context.Context, d string) (map[int64]float64, bool, error) {
	m, ok := c.groupCosts[d]
	if !ok {
		return nil, false, nil
	}
	cp := make(map[int64]float64, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp, true, nil
}
func (c *stubCharityCache) SetDailyGroupCosts(_ context.Context, d string, costs map[int64]float64) error {
	cp := make(map[int64]float64, len(costs))
	for k, v := range costs {
		cp[k] = v
	}
	c.groupCosts[d] = cp
	return nil
}
func (c *stubCharityCache) IncrDailyGroupCost(_ context.Context, d string, gid int64, delta float64) error {
	if _, ok := c.groupCosts[d]; ok {
		c.groupCosts[d][gid] += delta
	}
	return nil
}
func (c *stubCharityCache) GetDailyIPCost(_ context.Context, d, ip string) (float64, bool, error) {
	v, ok := c.ipCosts[d+"|"+ip]
	return v, ok, nil
}
func (c *stubCharityCache) SetDailyIPCost(_ context.Context, d, ip string, v float64) error {
	c.ipCosts[d+"|"+ip] = v
	return nil
}
func (c *stubCharityCache) IncrDailyIPCost(_ context.Context, d, ip string, delta float64) error {
	if _, ok := c.ipCosts[d+"|"+ip]; ok {
		c.ipCosts[d+"|"+ip] += delta
	}
	return nil
}
func (c *stubCharityCache) CheckAndIncrIPRPM(_ context.Context, ip string, limit int) (bool, error) {
	if c.rpmErr != nil {
		return false, c.rpmErr
	}
	if limit <= 0 {
		return true, nil
	}
	if c.rpmCount[ip] >= limit {
		return false, nil
	}
	c.rpmCount[ip]++
	return true, nil
}
func (c *stubCharityCache) AcquireConcurrencySlots(_ context.Context, reqID string, globalLimit int, gid int64, groupLimit int, ip string, ipLimit int) (bool, string, error) {
	if c.concurrencyErr != nil {
		return false, "", c.concurrencyErr
	}
	if globalLimit > 0 && len(c.globalSlot) >= globalLimit {
		return false, "global", nil
	}
	if groupLimit > 0 && len(c.groupSlot[gid]) >= groupLimit {
		return false, "group", nil
	}
	if ip != "" && ipLimit > 0 && len(c.ipSlot[ip]) >= ipLimit {
		return false, "ip", nil
	}
	c.globalSlot[reqID] = true
	if c.groupSlot[gid] == nil {
		c.groupSlot[gid] = map[string]bool{}
	}
	c.groupSlot[gid][reqID] = true
	if ip != "" {
		if c.ipSlot[ip] == nil {
			c.ipSlot[ip] = map[string]bool{}
		}
		c.ipSlot[ip][reqID] = true
	}
	return true, "", nil
}
func (c *stubCharityCache) ReleaseConcurrencySlots(_ context.Context, reqID string, gid int64, ip string) error {
	delete(c.globalSlot, reqID)
	delete(c.groupSlot[gid], reqID)
	delete(c.ipSlot[ip], reqID)
	return nil
}
func (c *stubCharityCache) GetLiveConcurrency(_ context.Context, gids []int64) (*CharityLiveConcurrency, error) {
	byGroup := make(map[int64]int, len(gids))
	for _, gid := range gids {
		byGroup[gid] = len(c.groupSlot[gid])
	}
	return &CharityLiveConcurrency{Global: len(c.globalSlot), ByGroup: byGroup}, nil
}
func (c *stubCharityCache) GetLiveIPConcurrency(_ context.Context, ip string) (int, error) {
	return len(c.ipSlot[ip]), nil
}
func (c *stubCharityCache) TryAcquireRotationLock(_ context.Context, dateKey string, _ time.Duration) (bool, error) {
	if c.rotLocks[dateKey] {
		return false, nil
	}
	c.rotLocks[dateKey] = true
	return true, nil
}

func TestCharityAdmitRequest_PoolAndPerGroupSubCaps(t *testing.T) {
	repo := newStubCharityRepo()
	cache := newStubCharityCache()
	svc := NewCharityService(repo, cache, nil, nil, nil, nil, nil, nil, nil)
	fixedNow := time.Date(2026, 11, 28, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	svc.nowFn = func() time.Time { return fixedNow }

	claudeLimit := 50.0
	claudeKeyID := int64(101)
	deepseekKeyID := int64(102)
	claudeGID := int64(10)
	deepseekGID := int64(20)

	repo.groups[1] = &CharityGroup{
		ID:              1,
		GroupID:         claudeGID,
		DisplayName:     "Claude 公益组",
		Enabled:         true,
		DailyLimitUSD:   &claudeLimit,
		MaxConcurrency:  2,
		ActiveAPIKeyID:  &claudeKeyID,
		ActiveAPIKey:    "sk-free-claude",
		LastRotatedDate: "2026-11-28",
		GroupStatus:     StatusActive,
	}
	repo.groups[2] = &CharityGroup{
		ID:              2,
		GroupID:         deepseekGID,
		DisplayName:     "DeepSeek 公益组",
		Enabled:         true,
		DailyLimitUSD:   nil, // 不设单独子上限，共享总池
		MaxConcurrency:  0,
		ActiveAPIKeyID:  &deepseekKeyID,
		ActiveAPIKey:    "sk-free-deepseek",
		LastRotatedDate: "2026-11-28",
		GroupStatus:     StatusActive,
	}

	// Claude 组已用 $50（触及单组子上限），但总池才用 $50 / $100
	repo.daily["2026-11-28"] = []CharityGroupDailyUsage{
		{UsageDate: "2026-11-28", GroupID: claudeGID, TotalCostUSD: 50.0, RequestCount: 10},
	}

	claudeKey := &APIKey{ID: claudeKeyID, UserID: 999, GroupID: &claudeGID, Key: "sk-free-claude", Status: StatusAPIKeyActive}
	deepseekKey := &APIKey{ID: deepseekKeyID, UserID: 999, GroupID: &deepseekGID, Key: "sk-free-deepseek", Status: StatusAPIKeyActive}

	// Claude 组应因单组子上限返回 429
	_, err := svc.AdmitRequest(context.Background(), claudeKey, "10.0.0.1", false, nil)
	require.ErrorIs(t, err, ErrCharityGroupLimitExhausted)
	require.Contains(t, infraerrors.Message(err), "「DeepSeek 公益组」")
	require.Contains(t, infraerrors.Message(err), "https://free.xjtu.shop/#groups")

	// DeepSeek 组未设独立子上限，应正常放行并共享剩余 $50 总池
	res, err := svc.AdmitRequest(context.Background(), deepseekKey, "10.0.0.1", false, nil)
	require.NoError(t, err)
	require.True(t, res.IsCharity)
	require.NotNil(t, res.Meta)
	require.Equal(t, deepseekGID, res.Meta.GroupID)
	require.Equal(t, "2026-11-28", res.Meta.UsageDate)
	res.Release()

	// 计入 DeepSeek 折前消费 $50，总池达到 $100 → DeepSeek 也被拦截
	repo.daily["2026-11-28"] = append(repo.daily["2026-11-28"], CharityGroupDailyUsage{
		UsageDate: "2026-11-28", GroupID: deepseekGID, TotalCostUSD: 50.0, RequestCount: 1,
	})
	svc.RecordBilledUsage(context.Background(), "2026-11-28", deepseekGID, "10.0.0.1", 50.0)
	_, err = svc.AdmitRequest(context.Background(), deepseekKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityDailyBudgetExhausted)
	require.NotContains(t, infraerrors.Message(err), "仍有日额度")

	// 总池仍然用满，Claude 按自己的额度继续接收请求。
	repo.daily["2026-11-28"][0].TotalCostUSD = 40
	repo.daily["2026-11-28"][1].TotalCostUSD = 60
	_, err = svc.AdmitRequest(context.Background(), deepseekKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityDailyBudgetExhausted)
	require.Contains(t, infraerrors.Message(err), "「Claude 公益组」")
	require.Contains(t, infraerrors.Message(err), "2026-11-29 00:00 (UTC+08:00)")
	res, err = svc.AdmitRequest(context.Background(), claudeKey, "10.0.0.2", false, nil)
	require.NoError(t, err)
	res.Release()

	repo.settings.PerIPDailyLimitUSD = 5
	repo.ipDaily["2026-11-28|10.0.0.2"] = &CharityIPDailyUsage{TotalCostUSD: 5}
	svc.InvalidateSnapshot()
	_, err = svc.AdmitRequest(context.Background(), deepseekKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityDailyBudgetExhausted)
	require.Contains(t, infraerrors.Message(err), "当前网络也已达到")
	require.NotContains(t, infraerrors.Message(err), "仍有日额度")

	// Claude 的消费继续计入总池，共享组停止，Claude 也在达到自己的上限后停止。
	repo.daily["2026-11-28"][0].TotalCostUSD = 50
	_, err = svc.AdmitRequest(context.Background(), deepseekKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityDailyBudgetExhausted)
	_, err = svc.AdmitRequest(context.Background(), claudeKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityGroupLimitExhausted)

	// 昨日旧轮换 Key 应返回 ErrCharityKeyRotated
	oldKey := &APIKey{ID: 888, UserID: 999, GroupID: &deepseekGID, Key: "sk-free-old", Status: StatusAPIKeyExpired}
	_, err = svc.AdmitRequest(context.Background(), oldKey, "10.0.0.2", false, nil)
	require.ErrorIs(t, err, ErrCharityKeyRotated)
}

func TestCharityAdmitRequest_ConcurrencyAndIPLimits(t *testing.T) {
	repo := newStubCharityRepo()
	repo.settings.MaxConcurrency = 2
	repo.settings.PerIPMaxConcurrency = 1
	repo.settings.PerIPRPMLimit = 2
	cache := newStubCharityCache()
	svc := NewCharityService(repo, cache, nil, nil, nil, nil, nil, nil, nil)

	gid := int64(10)
	kid := int64(101)
	repo.groups[1] = &CharityGroup{
		ID:             1,
		GroupID:        gid,
		Enabled:        true,
		MaxConcurrency: 2,
		ActiveAPIKeyID: &kid,
		ActiveAPIKey:   "sk-free-test",
		GroupStatus:    StatusActive,
	}
	key := &APIKey{ID: kid, UserID: 999, GroupID: &gid, Key: "sk-free-test", Status: StatusAPIKeyActive}

	r1, err := svc.AdmitRequest(context.Background(), key, "1.2.3.4", false, nil)
	require.NoError(t, err)

	// 同 IP 并发上限 1 → 第二并发立即被拒绝
	_, err = svc.AdmitRequest(context.Background(), key, "1.2.3.4", false, nil)
	require.ErrorIs(t, err, ErrCharityConcurrencyExceeded)

	// 释放后再次请求成功，但消耗第 2 次 RPM（注意上面拒绝前已计入 RPM）
	r1.Release()
	_, err = svc.AdmitRequest(context.Background(), key, "1.2.3.4", false, nil)
	require.ErrorIs(t, err, ErrCharityIPRPMExceeded)

	// 换另一 IP 可正常请求
	r2, err := svc.AdmitRequest(context.Background(), key, "5.6.7.8", false, nil)
	require.NoError(t, err)
	r2.Release()
}

func TestCharityAdmitRequest_UsesPersistedDailyUsage(t *testing.T) {
	repo := newStubCharityRepo()
	cache := newStubCharityCache()
	svc := NewCharityService(repo, cache, nil, nil, nil, nil, nil, nil, nil)
	svc.nowFn = func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) }
	groupID, keyID := int64(10), int64(101)
	groupLimit := 50.0
	repo.groups[1] = &CharityGroup{ID: 1, GroupID: groupID, Enabled: true, DailyLimitUSD: &groupLimit, ActiveAPIKeyID: &keyID, GroupStatus: StatusActive}
	key := &APIKey{ID: keyID, UserID: 999, GroupID: &groupID, Key: "sk-free-test"}
	date, ip := "2026-11-28", "10.0.0.1"
	cache.groupCosts[date] = map[int64]float64{groupID: 0}
	cache.ipCosts[date+"|"+ip] = 0

	repo.daily[date] = []CharityGroupDailyUsage{{GroupID: groupID, TotalCostUSD: 50}}
	_, err := svc.AdmitRequest(context.Background(), key, ip, false, nil)
	require.ErrorIs(t, err, ErrCharityGroupLimitExhausted)

	repo.groups[1].DailyLimitUSD = nil
	svc.InvalidateSnapshot()
	repo.daily[date] = []CharityGroupDailyUsage{{GroupID: groupID, TotalCostUSD: 100}}
	_, err = svc.AdmitRequest(context.Background(), key, ip, false, nil)
	require.ErrorIs(t, err, ErrCharityDailyBudgetExhausted)

	repo.daily[date] = nil
	repo.settings.PerIPDailyLimitUSD = 5
	repo.ipDaily[date+"|"+ip] = &CharityIPDailyUsage{TotalCostUSD: 5}
	svc.InvalidateSnapshot()
	_, err = svc.AdmitRequest(context.Background(), key, ip, false, nil)
	require.ErrorIs(t, err, ErrCharityIPDailyLimitExhausted)
}

func TestCharityAdmitRequest_LimitChecksUnavailable(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(*stubCharityRepo, *stubCharityCache)
		reason string
	}{
		{"group ledger", func(repo *stubCharityRepo, _ *stubCharityCache) { repo.dailyErr = errors.New("database unavailable") }, "CHARITY_QUOTA_CHECK_FAILED"},
		{"IP ledger", func(repo *stubCharityRepo, _ *stubCharityCache) {
			repo.settings.PerIPDailyLimitUSD = 5
			repo.ipDailyErr = errors.New("database unavailable")
		}, "CHARITY_QUOTA_CHECK_FAILED"},
		{"RPM", func(repo *stubCharityRepo, cache *stubCharityCache) {
			repo.settings.PerIPRPMLimit = 5
			cache.rpmErr = errors.New("redis unavailable")
		}, "CHARITY_RATE_CHECK_FAILED"},
		{"concurrency", func(_ *stubCharityRepo, cache *stubCharityCache) {
			cache.concurrencyErr = errors.New("redis unavailable")
		}, "CHARITY_CONCURRENCY_CHECK_FAILED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newStubCharityRepo()
			cache := newStubCharityCache()
			tt.setup(repo, cache)
			groupID, keyID := int64(10), int64(101)
			repo.groups[1] = &CharityGroup{ID: 1, GroupID: groupID, Enabled: true, ActiveAPIKeyID: &keyID, GroupStatus: StatusActive}
			svc := NewCharityService(repo, cache, nil, nil, nil, nil, nil, nil, nil)
			key := &APIKey{ID: keyID, UserID: 999, GroupID: &groupID, Key: "sk-free-test"}
			_, err := svc.AdmitRequest(context.Background(), key, "10.0.0.1", false, nil)
			require.Equal(t, http.StatusServiceUnavailable, infraerrors.Code(err))
			require.Equal(t, tt.reason, infraerrors.Reason(err))
		})
	}
}

func TestCharityAdmitRequest_ConfiguredLimitsRequireCache(t *testing.T) {
	repo := newStubCharityRepo()
	groupID, keyID := int64(10), int64(101)
	repo.groups[1] = &CharityGroup{ID: 1, GroupID: groupID, Enabled: true, ActiveAPIKeyID: &keyID, GroupStatus: StatusActive}
	svc := NewCharityService(repo, nil, nil, nil, nil, nil, nil, nil, nil)
	key := &APIKey{ID: keyID, UserID: 999, GroupID: &groupID, Key: "sk-free-test"}
	_, err := svc.AdmitRequest(context.Background(), key, "10.0.0.1", false, nil)
	require.Equal(t, "CHARITY_CONCURRENCY_CHECK_FAILED", infraerrors.Reason(err))

	repo.settings.MaxConcurrency = 0
	repo.settings.PerIPRPMLimit = 1
	svc.InvalidateSnapshot()
	_, err = svc.AdmitRequest(context.Background(), key, "10.0.0.1", false, nil)
	require.Equal(t, "CHARITY_RATE_CHECK_FAILED", infraerrors.Reason(err))
}

func TestBuildUsageBillingCommand_CharityUsesPreDiscountTotalCostAndZeroBalance(t *testing.T) {
	gid := int64(10)
	cmd := buildUsageBillingCommand("req-charity-1", &UsageLog{
		Model:        "gpt-5.4",
		InputTokens:  1000,
		OutputTokens: 500,
	}, &postUsageBillingParams{
		Cost: &CostBreakdown{
			TotalCost:  1.25, // 折前 1x 含 Fast/Ultra 档位倍率
			ActualCost: 0.25, // 即使分组有 0.2x 折扣，公益池也必须按折前 TotalCost 扣减
		},
		User:    &User{ID: 999},
		APIKey:  &APIKey{ID: 101, UserID: 999, GroupID: &gid},
		Account: &Account{ID: 55, Type: AccountTypeAPIKey},
		Charity: &CharityBillingMeta{
			GroupID:   gid,
			UsageDate: "2026-11-28",
			ClientIP:  "10.1.2.3",
		},
	})
	require.NotNil(t, cmd)
	require.Equal(t, 0.0, cmd.BalanceCost)
	require.Equal(t, 0.0, cmd.SubscriptionCost)
	require.Equal(t, gid, cmd.CharityGroupID)
	require.Equal(t, "2026-11-28", cmd.CharityUsageDate)
	require.InDelta(t, 1.25, cmd.CharityCostUSD, 1e-8)
	require.Equal(t, int64(1500), cmd.CharityTokens)
	require.Equal(t, "10.1.2.3", cmd.CharityClientIP)
}

type charityCatalogGroupRepo struct {
	GroupRepository
	groups map[int64]*Group
}

func (r charityCatalogGroupRepo) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	if group := r.groups[id]; group != nil {
		return group, nil
	}
	return nil, ErrGroupNotFound
}

type charityCatalogChannelRepo struct {
	ChannelRepository
	channels []Channel
}

func (r charityCatalogChannelRepo) ListAll(context.Context) ([]Channel, error) {
	return r.channels, nil
}

func (r charityCatalogChannelRepo) GetGroupPlatforms(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{255: PlatformOpenAI, 256: PlatformOpenAI}, nil
}

func TestCharityPublicOverviewUsesGroupCatalogAndUndiscountedPricing(t *testing.T) {
	groupInput, groupOutput, channelInput := 7e-6, 21e-6, 3e-6
	flashInput, flashOutput, flashCacheRead := 2e-6, 8e-6, 4e-8
	group := &Group{ID: 255, Platform: PlatformOpenAI, Status: StatusActive, RateMultiplier: .2,
		ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"deepseek-v4.1-flash", "deepseek-v4.1-flash-1017", "no-price", "qwen3-reranker-4b"}},
		ModelPricing:   []ChannelModelPricing{{Models: []string{"deepseek-v4.1-flash"}, InputPrice: &groupInput, OutputPrice: &groupOutput}},
	}
	otherGroup := &Group{ID: 256, Platform: PlatformOpenAI, Status: StatusActive}
	groupRepo := charityCatalogGroupRepo{groups: map[int64]*Group{255: group, 256: otherGroup}}
	repo := newStubCharityRepo()
	repo.groups[1] = &CharityGroup{ID: 1, GroupID: 255, Enabled: true, GroupStatus: StatusActive}
	groupLimit := 50.0
	repo.groups[2] = &CharityGroup{
		ID:            2,
		GroupID:       256,
		Enabled:       true,
		DailyLimitUSD: &groupLimit,
		GroupStatus:   StatusActive,
	}
	repo.daily["2026-11-28"] = []CharityGroupDailyUsage{
		{GroupID: 255, TotalCostUSD: 90},
		{GroupID: 256, TotalCostUSD: 20},
	}
	accounts := &modelsListAccountRepoStub{byGroup: map[int64][]Account{
		255: {{Platform: PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{
			"deepseek-v4.1-flash": "deepseek-v4.1-flash", "deepseek-v4.1-flash-1017": "deepseek-v4.1-flash", "no-price": "no-price",
			"qwen3-reranker-4b": "qwen3-reranker-4b", "blocked": "blocked",
		}}}},
		256: {{Platform: PlatformOpenAI, Credentials: map[string]any{"model_mapping": map[string]any{
			"gpt-5.6-sol": "gpt-5.6-sol",
		}}}},
	}}
	channels := charityCatalogChannelRepo{channels: []Channel{{
		ID: 1, Name: "shared", Status: StatusActive, GroupIDs: []int64{255, 256},
		ModelPricing: []ChannelModelPricing{{
			Platform: PlatformOpenAI, Models: []string{"deepseek-v4.1-flash", "gpt-5.6-sol", "channel-only"}, InputPrice: &channelInput,
		}, {
			Platform: PlatformOpenAI, Models: []string{"deepseek-v4-1-flash-1017"},
			InputPrice: &flashInput, OutputPrice: &flashOutput, CacheReadPrice: &flashCacheRead,
		}},
	}}}
	channelService := NewChannelService(channels, groupRepo, nil, nil, nil)
	billing := NewBillingService(&config.Config{}, nil)
	plaza := NewModelPlazaService(channels, groupRepo, nil, billing, NewModelPricingResolver(channelService, billing))
	catalog := NewGatewayModelCatalogService(&GatewayService{accountRepo: accounts}, nil, 10)
	svc := NewCharityService(repo, nil, nil, groupRepo, nil, nil, nil, plaza, catalog)
	svc.nowFn = func() time.Time { return time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC) }

	overview, err := svc.GetPublicOverview(t.Context(), "192.0.2.1")
	require.NoError(t, err)
	require.True(t, overview.PoolExhausted)
	require.Equal(t, 110.0, overview.UsedTodayUSD)
	require.Len(t, overview.Groups, 2)
	for _, entry := range overview.Groups {
		require.NotNil(t, entry.RemainingTodayUSD)
		switch entry.GroupID {
		case 255:
			require.Equal(t, 0.0, *entry.RemainingTodayUSD)
			require.True(t, entry.Exhausted)
			require.Equal(t, "pool_exhausted", entry.ExhaustedReason)
			require.Len(t, entry.Models, 4)
			require.Equal(t, "deepseek-v4.1-flash", entry.Models[0].Name)
			require.NotNil(t, entry.Models[0].InputPricePerMillion)
			require.NotNil(t, entry.Models[0].OutputPricePerMillion)
			require.InDelta(t, 7, *entry.Models[0].InputPricePerMillion, 1e-12)
			require.InDelta(t, 21, *entry.Models[0].OutputPricePerMillion, 1e-12)
			flash := entry.Models[1]
			require.Equal(t, "deepseek-v4.1-flash-1017", flash.Name)
			require.Equal(t, "CNY", flash.PriceCurrency)
			require.InDelta(t, 2, *flash.InputPricePerMillion, 1e-12)
			require.InDelta(t, 8, *flash.OutputPricePerMillion, 1e-12)
			require.InDelta(t, .04, *flash.CacheReadPerMillion, 1e-12)
			require.Equal(t, "no-price", entry.Models[2].Name)
			require.Nil(t, entry.Models[2].InputPricePerMillion)
			require.Equal(t, "qwen3-reranker-4b", entry.Models[3].Name)
			require.Equal(t, "CNY", entry.Models[3].PriceCurrency)
			require.NotNil(t, entry.Models[3].InputPricePerMillion)
			require.InDelta(t, .14, *entry.Models[3].InputPricePerMillion, 1e-12)
		case 256:
			require.Equal(t, 30.0, *entry.RemainingTodayUSD)
			require.False(t, entry.Exhausted)
			require.Len(t, entry.Models, 1)
			require.Equal(t, "gpt-5.6-sol", entry.Models[0].Name)
			require.Equal(t, "USD", entry.Models[0].PriceCurrency)
			require.NotNil(t, entry.Models[0].InputPricePerMillion)
			require.InDelta(t, 3, *entry.Models[0].InputPricePerMillion, 1e-12)
		default:
			t.Fatalf("unexpected public group %d", entry.GroupID)
		}
	}
}
