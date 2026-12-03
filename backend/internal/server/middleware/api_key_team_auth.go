package middleware

import (
	"context"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func authorizeTeamKey(c *gin.Context, keys *service.APIKeyService, key *service.APIKey, cfg *config.Config, readOnly, google bool) bool {
	if key.TeamID == nil {
		return true
	}
	ctx := c.Request.Context()
	err := checkTeamKey(ctx, keys, key, cfg, readOnly)
	if err != nil {
		code, body := infraerrors.ToHTTP(err)
		if google {
			abortWithGoogleError(c, code, body.Message)
		} else {
			AbortWithError(c, code, body.Reason, body.Message)
		}
		return false
	}
	c.Set(string(ctxkey.TeamID), *key.TeamID)
	c.Request = c.Request.WithContext(context.WithValue(ctx, ctxkey.TeamID, *key.TeamID))
	return true
}

func checkTeamKey(ctx context.Context, keys *service.APIKeyService, key *service.APIKey, cfg *config.Config, readOnly bool) error {
	if err := keys.RefreshTeamAuth(ctx, key); err != nil {
		return err
	}
	if !key.Team.IsActive() {
		return service.ErrTeamDisabled
	}
	if !key.TeamMember.IsActive() {
		return infraerrors.Forbidden("TEAM_MEMBER_INACTIVE", "Team membership is inactive")
	}
	if key.DownstreamEnabled {
		return service.ErrTeamDownstreamNotSupported
	}
	if key.Group == nil || len(key.RoutingGroupIDs) > 0 {
		return infraerrors.Forbidden("TEAM_GROUP_REQUIRED", "Team API keys require one fixed group")
	}
	if key.Group.IsSubscriptionType() {
		return service.ErrTeamSubscriptionNotSupported
	}
	if key.Group.Platform == service.PlatformComposite || key.Group.FallbackGroupID != nil || key.Group.FallbackGroupIDOnInvalidRequest != nil {
		return service.ErrTeamAPIKeyRoutingNotSupported
	}
	if charity := getCharityAdmissionService(); charity != nil {
		blocked, err := charity.IsTeamRestrictedCharityGroup(ctx, key.Group.ID)
		if err != nil {
			return infraerrors.ServiceUnavailable("CHARITY_UNAVAILABLE", "Group eligibility could not be checked")
		}
		if blocked {
			return service.ErrTeamCharityGroupNotSupported
		}
	}
	if !readOnly {
		switch {
		case key.TeamMember.IsQuotaExhausted():
			return infraerrors.New(http.StatusTooManyRequests, "TEAM_MEMBER_QUOTA_EXHAUSTED", "Team member quota is exhausted")
		case key.Team.IsBudgetExhausted():
			return infraerrors.New(http.StatusTooManyRequests, "TEAM_BUDGET_EXHAUSTED", "Team budget is exhausted")
		case apiKeyBalanceBelowAuthThreshold(key.Team.Balance, cfg):
			return infraerrors.New(http.StatusTooManyRequests, "INSUFFICIENT_TEAM_BALANCE", "Insufficient team balance")
		}
	}
	return nil
}
