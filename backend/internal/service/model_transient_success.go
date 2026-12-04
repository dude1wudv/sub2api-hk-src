package service

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
)

// observeModelTransientSuccess clears a (account, model) transient cooldown
// streak after a genuinely successful upstream response.
func (s *RateLimitService) observeModelTransientSuccess(ctx context.Context, c *gin.Context, account *Account, model string) {
	if s == nil || s.modelTransient == nil || s.modelTransient.entryCount.Load() == 0 || account == nil || (ctx != nil && ctx.Err() != nil) {
		return
	}
	if c != nil {
		if len(c.Errors) > 0 || c.Writer.Status() >= http.StatusBadRequest || (c.Request != nil && c.Request.Context().Err() != nil) {
			return
		}
		if _, failed := GetOpsStreamError(c); failed {
			return
		}
	}
	s.modelTransient.ObserveSuccess(account.ID, model)
}

// ObserveModelTransientSuccess clears the transient fault streak for (account, model) after a clean completion.
func (s *RateLimitService) ObserveModelTransientSuccess(ctx context.Context, c *gin.Context, account *Account, model string) {
	s.observeModelTransientSuccess(ctx, c, account, model)
}
