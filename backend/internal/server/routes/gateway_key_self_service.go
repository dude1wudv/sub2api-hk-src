package routes

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// registerKeySelfServiceRoutes mounts what an API key may ask about itself: the key (status, expiry, quota,
// limits, bound groups), the groups it can use with their state and the multiplier it pays, its own usage, and the
// account behind it (wallet balance, subscription allowance, today's usage of all the owner's keys).
//
// It is called on the /v1 group right after authentication and BEFORE the group/model gates are mounted, on
// purpose and like /v1/sub2api/billing: these requests carry no model, so the model allowlist and the composite
// rewrite have nothing to decide, and requireGroupAnthropic must not refuse a key just because its group is not
// an Anthropic one. Authentication still applies in full (key, owner, group state, IP rules); only the billing
// checks are skipped for key-scoped reads. The path list that tells authentication to
// skip them is middleware.isKeySelfServicePath: a new endpoint here must be added there too.
//
// Each endpoint has its own per-key counter (see middleware.KeyInfoRateLimit).
func registerKeySelfServiceRoutes(gateway *gin.RouterGroup, h *handler.Handlers, redisClient *redis.Client) {
	register := func(endpoint string, handle gin.HandlerFunc, paths ...string) {
		limit := middleware.KeyInfoRateLimit(redisClient, endpoint)
		for _, path := range paths {
			gateway.GET(path, limit, handle)
		}
	}
	register("billing", h.Gateway.KeyBillingInfo, "/sub2api/billing", "/account/billing")
	register("key", h.Gateway.KeyInfo, "/sub2api/key", "/account/key")
	register("groups", h.Gateway.KeyGroups, "/sub2api/groups", "/account/groups")
	register("usage", h.Gateway.KeyUsage, "/sub2api/usage", "/account/usage")
	register("account", func(c *gin.Context) {
		// KeyAccount checks the timestamp separately. A revoked expiry status
		// must also block account-wide reads when no timestamp is present.
		if key, ok := middleware.GetAPIKeyFromContext(c); ok && key.Status == service.StatusAPIKeyExpired {
			middleware.AbortWithError(c, http.StatusUnauthorized, "API_KEY_EXPIRED", "API key has expired")
			return
		}
		h.Gateway.KeyAccount(c)
	}, "/sub2api/account", "/account", "/account/summary")
}
