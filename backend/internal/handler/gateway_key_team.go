package handler

import "github.com/Wei-Shaw/sub2api/internal/service"

type teamKeyView struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Balance      float64  `json:"balance"`
	DailyLimit   *float64 `json:"daily_limit_usd,omitempty"`
	DailyUsage   float64  `json:"daily_usage_usd"`
	MonthlyLimit *float64 `json:"monthly_limit_usd,omitempty"`
	MonthlyUsage float64  `json:"monthly_usage_usd"`
	MemberLimit  float64  `json:"member_quota_limit"`
	MemberUsed   float64  `json:"member_quota_used"`
}

func teamKeyMetadata(key *service.APIKey) *teamKeyView {
	if key.TeamID == nil || key.Team == nil || key.TeamMember == nil {
		return nil
	}
	return &teamKeyView{
		ID: *key.TeamID, Name: key.Team.Name, Balance: key.Team.Balance,
		DailyLimit: key.Team.DailyLimitUSD, DailyUsage: key.Team.EffectiveDailyUsage(),
		MonthlyLimit: key.Team.MonthlyLimitUSD, MonthlyUsage: key.Team.EffectiveMonthlyUsage(),
		MemberLimit: key.TeamMember.QuotaLimit, MemberUsed: key.TeamMember.QuotaUsed,
	}
}
