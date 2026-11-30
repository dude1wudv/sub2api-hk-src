package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 本文件在 gin 路由匹配之前规范化网关协议路径，容忍客户端把 Base URL 填错：
//  1. 重复版本段折叠：任意受支持前缀（根、/anthropic、/antigravity、/backend-api/codex …）之后
//     连续重复的同一族版本段折叠成一个（如 /v1/v1/messages、/anthropic/v1/v1/messages、
//     /antigravity/v1/v1/messages、/antigravity/v1beta/v1beta/models）；不同族（/v1/v1beta）绝不折叠。
//  2. 无版本段前缀族剥离版本段：/backend-api/codex 的真实路由本身不带版本段，多写的版本段全部剥掉。
//  3. 缺版本段补齐：根前缀与各前缀之后漏写版本段的路径补上，且必须真实命中已注册网关路由
//     （如 /messages -> /v1/messages、/chat/completions -> /v1/chat/completions）。
//
// 规范写法、/api/v1/*、/v1beta/*、/admin/*、静态资源、/health 和 SPA 页面路由（含 /usage）不会被改写。
// 规范化后请求仍进入同一套 gin 路由与中间件链（包括 CharityHostGuard、鉴权、限流、计费与审计）。

const gatewayVersionSegmentPrefix = "v1"

// PathAliasRule 描述一次网关路径规范化采用的规则。
type PathAliasRule string

const (
	PathAliasRuleDuplicateVersionPrefix PathAliasRule = "duplicate_version_prefix"
	PathAliasRuleMissingVersionPrefix   PathAliasRule = "missing_version_prefix"
	PathAliasRuleCleanedSlashes         PathAliasRule = "cleaned_slashes"
)

// gatewayBarePathExclusions 定义不参与"漏写 /v1 自动补齐"的网关路径。
// /v1/usage 与浏览器 SPA 页面 /usage 同路径；/v1/sub2api/* 不是客户端 SDK 协议根路径。
var gatewayBarePathExclusions = []string{
	"/v1/usage",
	"/v1/sub2api/",
}

type gatewayPathAliasInfo struct {
	Original          string
	Normalized        string
	Rule              PathAliasRule
	Prefix            string
	Version           string
	DuplicatePrefixes int
	VersionlessPrefix bool
}

type gatewayPathAliasContextKey struct{}

func withGatewayPathAliasInfo(ctx context.Context, info gatewayPathAliasInfo) context.Context {
	return context.WithValue(ctx, gatewayPathAliasContextKey{}, info)
}

func gatewayPathAliasInfoFromContext(ctx context.Context) (gatewayPathAliasInfo, bool) {
	if ctx == nil {
		return gatewayPathAliasInfo{}, false
	}
	info, ok := ctx.Value(gatewayPathAliasContextKey{}).(gatewayPathAliasInfo)
	return info, ok
}

type gatewayPathDiagnosticContextKey struct{}

func withGatewayPathDiagnostic(ctx context.Context, info gatewayPathAliasInfo) context.Context {
	return context.WithValue(ctx, gatewayPathDiagnosticContextKey{}, info)
}

func gatewayPathDiagnosticFromContext(ctx context.Context) (gatewayPathAliasInfo, bool) {
	if ctx == nil {
		return gatewayPathAliasInfo{}, false
	}
	info, ok := ctx.Value(gatewayPathDiagnosticContextKey{}).(gatewayPathAliasInfo)
	return info, ok
}

// isGatewayVersionSegment 判断一个路径段是不是协议版本段（v1、v1beta、v1alpha …）。
func isGatewayVersionSegment(segment string) bool {
	if !strings.HasPrefix(segment, gatewayVersionSegmentPrefix) {
		return false
	}
	for _, ch := range segment[len(gatewayVersionSegmentPrefix):] {
		if ch < 'a' || ch > 'z' {
			return false
		}
	}
	return true
}

func isExcludedBareGatewayPath(path string) bool {
	for _, excluded := range gatewayBarePathExclusions {
		if path == excluded || strings.HasPrefix(path, excluded) {
			return true
		}
	}
	return false
}

// GatewayPathAlias 包装 gin 引擎，在路由匹配之前规范化网关协议路径。
// router 必须已完成路由注册；索引在启动时计算一次。
func GatewayPathAlias(router *gin.Engine) http.Handler {
	var next http.Handler
	if router != nil {
		next = router
		router.Use(gatewayPathNotFoundDiagnostic)
	} else {
		next = http.NotFoundHandler()
	}
	return &gatewayPathAliasHandler{
		next:  next,
		index: newGatewayRouteIndex(router),
	}
}

type gatewayPathAliasHandler struct {
	next  http.Handler
	index gatewayRouteIndex
}

func (h *gatewayPathAliasHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r == nil || r.URL == nil {
		h.next.ServeHTTP(w, r)
		return
	}
	path := r.URL.Path

	info, ok := h.index.canonicalGatewayPath(r.Method, path)
	if !ok {
		if cleaned, cleanedOK := h.index.canonicalCleanedGatewayPath(r.Method, path); cleanedOK {
			h.rewriteAndServe(w, r, cleaned)
			return
		}
		if gatewayUnmatchedDiagnostic(info) && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
			r = r.WithContext(withGatewayPathDiagnostic(r.Context(), info))
		}
		h.next.ServeHTTP(w, r)
		return
	}
	h.rewriteAndServe(w, r, info)
}

func (h *gatewayPathAliasHandler) rewriteAndServe(w http.ResponseWriter, r *http.Request, info gatewayPathAliasInfo) {
	ctx := withGatewayPathAliasInfo(r.Context(), info)
	logGatewayPathNormalized(ctx, r, info)

	rewritten := r.WithContext(ctx)
	urlCopy := *r.URL
	urlCopy.Path = info.Normalized
	urlCopy.RawPath = ""
	rewritten.URL = &urlCopy
	h.next.ServeHTTP(w, rewritten)
}

func gatewayPathNotFoundDiagnostic(c *gin.Context) {
	info, ok := gatewayPathDiagnosticFromContext(c.Request.Context())
	if !ok || c.Writer.Written() || c.Writer.Status() != http.StatusNotFound {
		c.Next()
		return
	}
	writeUnmatchedDiagnostic(c.Writer, c.Request, info)
	c.Abort()
}

func writeUnmatchedDiagnostic(w http.ResponseWriter, r *http.Request, info gatewayPathAliasInfo) {
	host := sanitizeGatewayHost(r)
	hint := fmt.Sprintf(
		"Base URL 请填写 https://%s（Anthropic SDK / Claude Code 推荐）或 https://%s/v1（OpenAI SDK 推荐）；"+
			"重复的 /v1 前缀会被自动折叠为单个 /v1，但 %s 不在网关支持的协议路径内，请检查路径是否拼错。",
		host, host, info.Normalized,
	)
	logGatewayPathNormalized(r.Context(), r, info)
	payload := map[string]any{
		"error": map[string]any{
			"type":            "invalid_request_error",
			"code":            "gateway_path_not_found",
			"message":         fmt.Sprintf("Gateway path %q does not exist after collapsing duplicated /v1 prefixes to %q.", info.Original, info.Normalized),
			"hint":            hint,
			"original_path":   info.Original,
			"normalized_path": info.Normalized,
		},
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusNotFound)
	_ = json.NewEncoder(w).Encode(payload)
}

func logGatewayPathNormalized(ctx context.Context, r *http.Request, info gatewayPathAliasInfo) {
	method := ""
	userAgent := ""
	remoteAddr := ""
	if r != nil {
		method = r.Method
		userAgent = r.UserAgent()
		remoteAddr = r.RemoteAddr
	}
	prefix := info.Prefix
	if prefix == "" {
		prefix = "/"
	}
	duplicateV1Prefixes := 0
	if info.Prefix == "" {
		duplicateV1Prefixes = info.DuplicatePrefixes
	}
	logger.FromContext(ctx).Info("gateway base url path normalized",
		zap.String("component", "gateway.path_alias"),
		zap.String("rule", string(info.Rule)),
		zap.String("gateway_prefix", prefix),
		zap.String("gateway_version", info.Version),
		zap.String("original_path", info.Original),
		zap.String("normalized_path", info.Normalized),
		zap.Int("duplicate_version_segments", info.DuplicatePrefixes),
		zap.Int("duplicate_v1_prefixes", duplicateV1Prefixes),
		zap.Bool("versionless_prefix", info.VersionlessPrefix),
		zap.String("method", method),
		zap.String("remote_addr", remoteAddr),
		zap.String("user_agent", truncateGatewayLogField(userAgent, 256)),
		zap.Bool(logger.OpsSystemLogSkipField, true),
	)
}

func truncateGatewayLogField(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}

func sanitizeGatewayHost(r *http.Request) string {
	host := ""
	if r != nil {
		host = strings.TrimSpace(r.Host)
	}
	if host == "" {
		return "your-gateway-host"
	}
	for _, ch := range host {
		switch {
		case ch >= 'a' && ch <= 'z':
		case ch >= 'A' && ch <= 'Z':
		case ch >= '0' && ch <= '9':
		case ch == '.', ch == '-', ch == ':', ch == '[', ch == ']':
		default:
			return "your-gateway-host"
		}
	}
	return host
}
