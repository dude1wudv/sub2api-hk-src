package service

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

// DownstreamPortalRepository provides database queries scoped specifically to downstream API keys
// and owner-side downstream billing reconciliation.
type DownstreamPortalRepository interface {
	GetKeyByDownstreamSlug(ctx context.Context, slug string) (*APIKey, error)
	WithDownstreamKeyLock(ctx context.Context, keyID int64, update func(context.Context, *APIKey) error) error
	GetDownstreamKeySummaryStats(ctx context.Context, apiKeyID int64, since *time.Time, fallbackMultiplier float64) (*DownstreamSummaryStats, error)
	GetDownstreamKeyRangeStats(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, fallbackMultiplier float64) (*DownstreamRangeSummary, []DownstreamEndpointStat, error)
	GetDownstreamKeyTrend(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, granularity string, fallbackMultiplier float64) ([]DownstreamTrendPoint, error)
	GetDownstreamKeyModels(ctx context.Context, apiKeyID int64, startTime, endTime time.Time, fallbackMultiplier float64) ([]DownstreamModelStat, error)
	GetOwnerDownstreamTotalCost(ctx context.Context, filters usagestats.UsageLogFilters) (float64, error)
}

// DownstreamPeriodSummary holds aggregated metrics for a single window (today / total / range).
type DownstreamPeriodSummary struct {
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`
}

// DownstreamSummaryStats holds raw DB aggregates for the downstream portal overview.
type DownstreamSummaryStats struct {
	Today             DownstreamPeriodSummary
	Total             DownstreamPeriodSummary
	AverageDurationMs float64
	Rpm               int64
	Tpm               int64
}

// DownstreamRangeSummary holds aggregated metrics for a queried analytics range.
type DownstreamRangeSummary struct {
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`
	AverageDurationMs   float64 `json:"average_duration_ms"`
}

// DownstreamTrendPoint holds one time-bucket point for the downstream analytics chart.
type DownstreamTrendPoint struct {
	Date                string  `json:"date"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`
}

// DownstreamModelStat holds per-model usage breakdown for the downstream portal.
type DownstreamModelStat struct {
	Model               string  `json:"model"`
	Requests            int64   `json:"requests"`
	InputTokens         int64   `json:"input_tokens"`
	OutputTokens        int64   `json:"output_tokens"`
	CacheCreationTokens int64   `json:"cache_creation_tokens"`
	CacheReadTokens     int64   `json:"cache_read_tokens"`
	TotalTokens         int64   `json:"total_tokens"`
	Cost                float64 `json:"cost"`
}

// DownstreamEndpointStat holds per-inbound-endpoint breakdown for the downstream portal.
type DownstreamEndpointStat struct {
	Endpoint    string  `json:"endpoint"`
	Requests    int64   `json:"requests"`
	TotalTokens int64   `json:"total_tokens"`
	Cost        float64 `json:"cost"`
}

// DownstreamErrorRequest is a strictly whitelisted error log item for downstream portal users.
// It physically omits group_id, group_name, platform, account_id, upstream_status_code, and key_name.
type DownstreamErrorRequest struct {
	ID              int64     `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	RequestID       string    `json:"request_id"`
	Model           string    `json:"model"`
	InboundEndpoint string    `json:"inbound_endpoint"`
	StatusCode      int       `json:"status_code"`
	Category        string    `json:"category"`
	Message         string    `json:"message"`
	ClientIP        string    `json:"client_ip,omitempty"`
	RequestType     *int16    `json:"request_type,omitempty"`
	Stream          bool      `json:"stream"`
	UserAgent       string    `json:"user_agent,omitempty"`
}

// DownstreamErrorRequestList is a paginated list of DownstreamErrorRequest.
type DownstreamErrorRequestList struct {
	Items    []*DownstreamErrorRequest `json:"items"`
	Total    int                       `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"page_size"`
}

// DownstreamErrorRequestDetail adds public response details for single-row inspection.
type DownstreamErrorRequestDetail struct {
	DownstreamErrorRequest
	DurationMs *int64 `json:"duration_ms,omitempty"`
	ErrorBody  string `json:"error_body"` // Reserved as an empty string for wire compatibility.
}

// ToDownstreamErrorRequest maps an OpsErrorLog to a strictly whitelisted downstream view.
func ToDownstreamErrorRequest(e *OpsErrorLog) *DownstreamErrorRequest {
	if e == nil {
		return nil
	}
	reqID := e.ClientRequestID
	if reqID == "" {
		reqID = e.RequestID
	}
	clientIP := ""
	if e.ClientIP != nil {
		clientIP = *e.ClientIP
	}
	message := http.StatusText(e.StatusCode)
	if e.StatusCode < http.StatusBadRequest || message == "" {
		message = "Request failed"
	}
	return &DownstreamErrorRequest{
		ID:              e.ID,
		CreatedAt:       e.CreatedAt,
		RequestID:       reqID,
		Model:           strings.TrimSpace(e.RequestedModel),
		InboundEndpoint: e.InboundEndpoint,
		StatusCode:      e.StatusCode,
		Category:        MapUserErrorCategory(e.Phase, e.Type),
		Message:         message,
		ClientIP:        clientIP,
		RequestType:     e.RequestType,
		Stream:          e.Stream,
		UserAgent:       e.UserAgent,
	}
}

// ToDownstreamErrorRequestDetail maps an OpsErrorLogDetail to a strictly whitelisted downstream detail view.
func ToDownstreamErrorRequestDetail(e *OpsErrorLogDetail) *DownstreamErrorRequestDetail {
	if e == nil {
		return nil
	}
	log := e.OpsErrorLog
	if e.GatewayStatusCode != nil {
		log.StatusCode = *e.GatewayStatusCode
	}
	base := ToDownstreamErrorRequest(&log)
	return &DownstreamErrorRequestDetail{
		DownstreamErrorRequest: *base,
		DurationMs:             e.ResponseLatencyMs,
	}
}
