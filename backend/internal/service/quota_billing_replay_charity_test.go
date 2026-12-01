package service

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	replayCharityDay       = "2026-12-01"
	replayCharityReset     = "2026-12-02T00:00:00+08:00"
	replayCharityIP        = "192.0.2.10"
	replaySharedGroup      = 10
	replayIndependentGroup = 20
	replayCharityAccount   = 4
)

var replayCharityBeforeReset = time.Date(2026, 12, 1, 15, 59, 59, 0, time.UTC)

type charityReplayFixture struct {
	repo        *stubCharityRepo
	service     *CharityService
	shared      *APIKey
	independent *APIKey
	now         time.Time
}

func newCharityReplayFixture(sharedUsed, independentUsed float64) *charityReplayFixture {
	repo := newStubCharityRepo()
	repo.settings.DailyBudgetUSD = 200
	repo.settings.RotationTimezone = "Asia/Shanghai"
	repo.settings.MaxConcurrency = 0
	repo.groups[1] = &CharityGroup{
		ID: 1, GroupID: replaySharedGroup, Enabled: true, GroupStatus: StatusActive, DisplayName: "Shared",
	}
	repo.groups[2] = &CharityGroup{
		ID: 2, GroupID: replayIndependentGroup, Enabled: true, GroupStatus: StatusActive,
		DisplayName: "Independent", DailyLimitUSD: new(150.0),
	}
	repo.daily[replayCharityDay] = []CharityGroupDailyUsage{
		{GroupID: replaySharedGroup, TotalCostUSD: sharedUsed},
		{GroupID: replayIndependentGroup, TotalCostUSD: independentUsed},
	}
	fixture := &charityReplayFixture{
		repo:    repo,
		service: NewCharityService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil),
		now:     replayCharityBeforeReset,
	}
	fixture.service.nowFn = func() time.Time { return fixture.now }
	fixture.shared = fixture.key(101, replaySharedGroup, replayCharityAccount)
	fixture.independent = fixture.key(102, replayIndependentGroup, replayCharityAccount)
	return fixture
}

func (f *charityReplayFixture) key(keyID, groupID, accountID int64) *APIKey {
	f.repo.bindKey(keyID, groupID, accountID)
	return &APIKey{ID: keyID, UserID: *f.repo.settings.SystemUserID, GroupID: &groupID}
}

func charityReplayCases() []quotaReplayCase {
	return []quotaReplayCase{
		{"charity-shared-below", "Independent usage counts toward the $200 shared budget.", replayCharityBothAvailable},
		{"charity-shared-exact", "At $200 the shared group closes and the independent group remains available.", replayCharityPoolExhausted(100, 200, 50)},
		{"charity-shared-above", "At $225 the shared balance stays at $0 and the independent group remains available.", replayCharityPoolExhausted(125, 225, 25)},
		{"charity-independent-cap", "The independent group closes at its own $150 cap while the shared group stays open.", replayCharityIndependentCap},
		{"charity-midnight-reset", "At Shanghai midnight the overview and admission switch to the new day.", replayCharityMidnight},
		{"charity-account-cap", "A $5 account limit is shared by its keys across both groups and IPs.", replayCharityAccountCap},
	}
}

func replayCharityBothAvailable(ctx context.Context, result *quotaReplayResult) {
	f := newCharityReplayFixture(100, 75)
	f.checkOverview(ctx, result, charityReplayOverview{
		day: replayCharityDay, reset: replayCharityReset, seconds: 1,
		used: 175, remaining: 25, independentRemaining: 75,
	})
	f.checkAdmission(ctx, result, "shared", f.shared, replayCharityIP, replayCharityDay, "", "")
	f.checkAdmission(ctx, result, "independent", f.independent, replayCharityIP, replayCharityDay, "", "")
}

func replayCharityPoolExhausted(independentUsed, totalUsed, independentRemaining float64) func(context.Context, *quotaReplayResult) {
	return func(ctx context.Context, result *quotaReplayResult) {
		f := newCharityReplayFixture(100, independentUsed)
		f.checkOverview(ctx, result, charityReplayOverview{
			day: replayCharityDay, reset: replayCharityReset, seconds: 1,
			used: totalUsed, independentRemaining: independentRemaining, sharedExhausted: "pool_exhausted",
		})
		f.checkAdmission(ctx, result, "shared", f.shared, replayCharityIP, replayCharityDay, "CHARITY_DAILY_BUDGET_EXHAUSTED", "Independent")
		f.checkAdmission(ctx, result, "independent", f.independent, replayCharityIP, replayCharityDay, "", "")
	}
}

func replayCharityIndependentCap(ctx context.Context, result *quotaReplayResult) {
	f := newCharityReplayFixture(0, 150)
	f.checkOverview(ctx, result, charityReplayOverview{
		day: replayCharityDay, reset: replayCharityReset, seconds: 1,
		used: 150, remaining: 50, independentExhausted: "group_limit_exhausted",
	})
	f.checkAdmission(ctx, result, "shared", f.shared, replayCharityIP, replayCharityDay, "", "")
	f.checkAdmission(ctx, result, "independent", f.independent, replayCharityIP, replayCharityDay, "CHARITY_GROUP_LIMIT_EXHAUSTED", "Shared")
}

func replayCharityMidnight(ctx context.Context, result *quotaReplayResult) {
	f := newCharityReplayFixture(100, 150)
	f.checkOverview(ctx, result, charityReplayOverview{
		day: replayCharityDay, reset: replayCharityReset, seconds: 1, used: 250,
		sharedExhausted: "pool_exhausted", independentExhausted: "group_limit_exhausted",
	})
	f.checkAdmission(ctx, result, "before.midnight", f.shared, replayCharityIP, replayCharityDay, "CHARITY_DAILY_BUDGET_EXHAUSTED", "")

	f.now = f.now.Add(time.Second)
	f.checkOverview(ctx, result, charityReplayOverview{
		day: "2026-12-02", reset: "2026-12-03T00:00:00+08:00", seconds: 86400,
		remaining: 200, independentRemaining: 150,
	})
	f.checkAdmission(ctx, result, "at.midnight.shared", f.shared, replayCharityIP, "2026-12-02", "", "")
	f.checkAdmission(ctx, result, "at.midnight.independent", f.independent, replayCharityIP, "2026-12-02", "", "")
}

func replayCharityAccountCap(ctx context.Context, result *quotaReplayResult) {
	f := newCharityReplayFixture(3, 2)
	f.repo.settings.PerAccountDailyLimitUSD = 5
	f.repo.accountUsage[replayCharityAccount] = &CharityAccountDailyUsage{
		UsageDate: replayCharityDay, CharityAccountID: replayCharityAccount, TotalCostUSD: 5,
	}
	f.checkOverview(ctx, result, charityReplayOverview{
		day: replayCharityDay, reset: replayCharityReset, seconds: 1,
		used: 5, remaining: 195, independentRemaining: 148, accountLimit: 5,
	})
	f.checkAdmission(ctx, result, "shared.same_account", f.shared, replayCharityIP, replayCharityDay, "CHARITY_ACCOUNT_DAILY_LIMIT_EXHAUSTED", "")
	f.checkAdmission(ctx, result, "independent.same_account", f.independent, "192.0.2.11", replayCharityDay, "CHARITY_ACCOUNT_DAILY_LIMIT_EXHAUSTED", "")
	f.checkAdmission(ctx, result, "shared.other_account", f.key(103, replaySharedGroup, 5), replayCharityIP, replayCharityDay, "", "")
}

type charityReplayOverview struct {
	day, reset                            string
	seconds                               int64
	used, remaining, independentRemaining float64
	accountLimit                          float64
	sharedExhausted, independentExhausted string
}

func (f *charityReplayFixture) checkOverview(ctx context.Context, result *quotaReplayResult, want charityReplayOverview) {
	label := "overview." + want.day + "."
	overview, err := f.service.GetPublicOverview(ctx, replayCharityIP, nil)
	replayCheck(result, label+"error", "", replayErrorText(err))
	replayCheck(result, label+"returned", true, overview != nil)
	if overview == nil {
		return
	}
	replayCheck(result, label+"usage_date", want.day, overview.UsageDate)
	replayCheck(result, label+"next_reset_at", want.reset, overview.NextResetAt.Format(time.RFC3339))
	replayCheck(result, label+"seconds_until_reset", want.seconds, overview.SecondsUntilReset)
	replayCheck(result, label+"shared_budget_usd", 200.0, overview.DailyBudgetUSD)
	replayCheck(result, label+"all_groups_used_usd", want.used, overview.UsedTodayUSD)
	replayCheck(result, label+"shared_remaining_usd", want.remaining, replayRemaining(overview.RemainingTodayUSD))
	replayCheck(result, label+"shared_budget_exhausted", want.sharedExhausted != "", overview.PoolExhausted)
	replayCheck(result, label+"default_account_limit_usd", want.accountLimit, overview.DefaultAccountLimits.DailyLimitUSD)
	replayCheck(result, label+"group_count", 2, len(overview.Groups))
	for _, group := range []struct {
		id           int64
		name, reason string
		remaining    float64
	}{
		{replaySharedGroup, "shared", want.sharedExhausted, want.remaining},
		{replayIndependentGroup, "independent", want.independentExhausted, want.independentRemaining},
	} {
		index := slices.IndexFunc(overview.Groups, func(g CharityPublicGroupView) bool { return g.GroupID == group.id })
		prefix := label + group.name + "."
		replayCheck(result, prefix+"present", true, index >= 0)
		if index < 0 {
			continue
		}
		got := overview.Groups[index]
		replayCheck(result, prefix+"remaining_usd", group.remaining, replayRemaining(got.RemainingTodayUSD))
		replayCheck(result, prefix+"exhausted", group.reason != "", got.Exhausted)
		replayCheck(result, prefix+"exhausted_reason", group.reason, got.ExhaustedReason)
	}
}

func (f *charityReplayFixture) checkAdmission(ctx context.Context, result *quotaReplayResult, label string, key *APIKey, ip, day, reason, alternative string) {
	prefix := "admission." + label + "."
	admission, err := f.service.AdmitRequest(ctx, key, ip, false, nil)
	replayCheck(result, prefix+"is_charity", true, admission != nil && admission.IsCharity)
	replayCheck(result, prefix+"allowed", reason == "", err == nil)
	if err == nil {
		if admission != nil && admission.Release != nil {
			admission.Release()
		}
		var actualDay string
		if admission != nil && admission.Meta != nil {
			actualDay = admission.Meta.UsageDate
		}
		replayCheck(result, prefix+"usage_date", day, actualDay)
		return
	}
	appErr := infraerrors.FromError(err)
	replayCheck(result, prefix+"status", http.StatusTooManyRequests, int(appErr.Code))
	replayCheck(result, prefix+"reason", reason, appErr.Reason)
	if reason == "CHARITY_DAILY_BUDGET_EXHAUSTED" || reason == "CHARITY_GROUP_LIMIT_EXHAUSTED" {
		replayCheck(result, prefix+"midnight_in_message", true, strings.Contains(appErr.Message, "2026-12-02 00:00 (UTC+08:00)"))
		replayCheck(result, prefix+"alternative_link", alternative != "", strings.Contains(appErr.Message, "https://free.xjtu.shop/#groups"))
		if alternative != "" {
			replayCheck(result, prefix+"alternative_group", true, strings.Contains(appErr.Message, "「"+alternative+"」"))
			replayCheck(result, prefix+"switch_key_model_endpoint", true, strings.Contains(appErr.Message, "专属 Key") &&
				strings.Contains(appErr.Message, "模型") && strings.Contains(appErr.Message, "接口"))
		}
	}
}

func replayRemaining(remaining *float64) float64 {
	if remaining == nil {
		return -1
	}
	return *remaining
}

func replayErrorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
