package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	downstreamLoginKeyPrefix        = "rate_limit:downstream-login:v1:"
	downstreamLoginSlugKeyPrefix    = "rate_limit:downstream-slug:v1:"
	downstreamSlugDelayThreshold    = 15
	downstreamSlugDelayMax          = 15 * time.Minute
	downstreamLoginBodyMaxSizeBytes = 64 << 10
)

// DownstreamLoginLimiter enforces progressive Redis backoff on failed downstream portal
// login attempts per (slug, username) and per slug to block credential stuffing.
type DownstreamLoginLimiter struct {
	redis *redis.Client
}

func NewDownstreamLoginLimiter(redisClient *redis.Client) *DownstreamLoginLimiter {
	return &DownstreamLoginLimiter{redis: redisClient}
}

func (l *DownstreamLoginLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if l == nil || l.redis == nil {
			abortLoginRateLimitUnavailable(c)
			return
		}
		slug := strings.TrimSpace(c.Param("slug"))
		username, ok := readDownstreamLoginUsername(c)
		if !ok || slug == "" {
			if !c.IsAborted() {
				c.Next()
			}
			return
		}

		userHash := hashDownstreamSubject(slug + ":" + strings.ToLower(username))
		slugHash := hashDownstreamSubject(slug)
		userStateKey := downstreamLoginKeyPrefix + userHash
		userLeaseKey := userStateKey + ":lease"
		slugStateKey := downstreamLoginSlugKeyPrefix + slugHash
		slugLeaseKey := slugStateKey + ":lease"

		leaseToken, err := newLoginAttemptLeaseToken()
		if err != nil {
			abortLoginRateLimitUnavailable(c)
			return
		}

		if allowed, retryAfter := l.checkAndAcquire(c.Request.Context(), userStateKey, userLeaseKey, leaseToken); !allowed {
			if retryAfter < 0 {
				abortLoginRateLimitUnavailable(c)
				return
			}
			abortAccountLoginRateLimited(c, retryAfter)
			return
		}
		if allowed, retryAfter := l.checkAndAcquire(c.Request.Context(), slugStateKey, slugLeaseKey, leaseToken); !allowed {
			l.finishAttempt(userStateKey, userLeaseKey, leaseToken, 0, loginDelayThreshold)
			if retryAfter < 0 {
				abortLoginRateLimitUnavailable(c)
				return
			}
			abortAccountLoginRateLimited(c, retryAfter)
			return
		}

		status := 0
		defer func() {
			l.finishAttempt(userStateKey, userLeaseKey, leaseToken, status, loginDelayThreshold)
			l.finishAttempt(slugStateKey, slugLeaseKey, leaseToken, status, downstreamSlugDelayThreshold)
		}()

		c.Next()
		status = c.Writer.Status()
	}
}

func (l *DownstreamLoginLimiter) checkAndAcquire(ctx context.Context, stateKey, leaseKey, leaseToken string) (bool, time.Duration) {
	result, err := loginAttemptBeginScript.Run(
		ctx, l.redis, []string{stateKey, leaseKey},
		leaseToken, loginAttemptLease.Milliseconds(),
	).Slice()
	if err != nil || len(result) != 2 {
		if err != nil {
			log.Printf("[DownstreamLoginLimiter] precheck failed: %v", err)
		}
		return false, -1
	}
	allowed, parseErr := parseInt64(result[0])
	retryMillis, retryErr := parseInt64(result[1])
	if parseErr != nil || retryErr != nil {
		return false, -1
	}
	if allowed != 1 {
		return false, time.Duration(retryMillis) * time.Millisecond
	}
	return true, 0
}

func (l *DownstreamLoginLimiter) finishAttempt(stateKey, leaseKey, leaseToken string, status, threshold int) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, finishErr := loginAttemptFinishScript.Run(
		ctx, l.redis, []string{stateKey, leaseKey},
		leaseToken,
		status,
		loginFailureWindow.Milliseconds(),
		threshold,
		2,
		loginDelayInitial.Milliseconds(),
		downstreamSlugDelayMax.Milliseconds(),
	).Result()
	if finishErr != nil {
		log.Printf("[DownstreamLoginLimiter] finish update failed: %v", finishErr)
	}
}

func readDownstreamLoginUsername(c *gin.Context) (string, bool) {
	if c.Request.Body == nil {
		return "", false
	}
	original := c.Request.Body
	raw, err := io.ReadAll(io.LimitReader(original, downstreamLoginBodyMaxSizeBytes+1))
	c.Request.Body = &restoredLoginBody{
		Reader: io.MultiReader(bytes.NewReader(raw), original),
		closer: original,
	}
	if len(raw) > downstreamLoginBodyMaxSizeBytes {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": "request too large", "message": "Login request exceeds the maximum size",
		})
		return "", false
	}
	if err != nil {
		abortInvalidLoginBody(c)
		return "", false
	}
	var payload struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		abortInvalidLoginBody(c)
		return "", false
	}
	username := strings.TrimSpace(payload.Username)
	length := utf8.RuneCountInString(username)
	if length < 3 || length > 64 {
		abortInvalidLoginBody(c)
		return "", false
	}
	return username, true
}

func hashDownstreamSubject(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
