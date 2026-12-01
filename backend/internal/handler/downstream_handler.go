package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type DownstreamHandler struct {
	portalService *service.DownstreamPortalService
}

func NewDownstreamHandler(portalService *service.DownstreamPortalService) *DownstreamHandler {
	return &DownstreamHandler{portalService: portalService}
}

func (h *DownstreamHandler) PortalService() *service.DownstreamPortalService {
	if h == nil {
		return nil
	}
	return h.portalService
}

type downstreamLoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *DownstreamHandler) GetMeta(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h == nil || h.portalService == nil {
		response.Success(c, service.DownstreamPortalMeta{Available: false})
		return
	}
	meta := h.portalService.GetPublicMeta(c.Request.Context(), c.Param("slug"))
	response.Success(c, meta)
}

func (h *DownstreamHandler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if h == nil || h.portalService == nil {
		response.InternalError(c, "Downstream portal service unavailable")
		return
	}
	var req downstreamLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid downstream login request")
		return
	}
	res, err := h.portalService.Login(c.Request.Context(), c.Param("slug"), req.Username, req.Password)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

func (h *DownstreamHandler) GetSummary(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	c.Header("Cache-Control", "no-store")
	summary, err := h.portalService.GetSummary(c.Request.Context(), key)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, summary)
}

func (h *DownstreamHandler) GetAnalytics(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	startTime, endTime, valid := parseDownstreamRange(c, true)
	if !valid {
		return
	}
	granularity := strings.ToLower(strings.TrimSpace(c.DefaultQuery("granularity", "day")))
	if granularity != "hour" && granularity != "day" {
		granularity = "day"
	}
	c.Header("Cache-Control", "no-store")
	analytics, err := h.portalService.GetAnalytics(c.Request.Context(), key, startTime, endTime, granularity)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, analytics)
}

func (h *DownstreamHandler) ListLogs(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	page, pageSize := response.ParsePagination(c)
	params := pagination.PaginationParams{
		Page:      page,
		PageSize:  pageSize,
		SortBy:    c.DefaultQuery("sort_by", "created_at"),
		SortOrder: c.DefaultQuery("sort_order", "desc"),
	}
	startTime, endTime, valid := parseDownstreamRange(c, false)
	if !valid {
		return
	}
	var startPtr, endPtr *time.Time
	if !startTime.IsZero() {
		startPtr = &startTime
	}
	if !endTime.IsZero() {
		endPtr = &endTime
	}

	var requestType *int16
	var stream *bool
	if rtStr := strings.TrimSpace(c.Query("request_type")); rtStr != "" {
		parsed, err := service.ParseUsageRequestType(rtStr)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		v := int16(parsed)
		requestType = &v
	} else if streamStr := strings.TrimSpace(c.Query("stream")); streamStr != "" {
		v, err := strconv.ParseBool(streamStr)
		if err != nil {
			response.BadRequest(c, "Invalid stream value")
			return
		}
		stream = &v
	}
	billingMode := strings.TrimSpace(c.Query("billing_mode"))
	if billingMode != "" && !service.BillingMode(billingMode).IsValidUsageFilter() {
		response.BadRequest(c, "Invalid billing_mode")
		return
	}

	c.Header("Cache-Control", "no-store")
	result, err := h.portalService.ListLogs(c.Request.Context(), key, params, usagestats.UsageLogFilters{
		Model:       strings.TrimSpace(c.Query("model")),
		RequestID:   strings.TrimSpace(c.Query("request_id")),
		RequestType: requestType,
		Stream:      stream,
		BillingMode: billingMode,
		StartTime:   startPtr,
		EndTime:     endPtr,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, result.Items, result.Total, result.Page, result.PageSize)
}

func (h *DownstreamHandler) GetLogDetail(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	logID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || logID <= 0 {
		response.BadRequest(c, "Invalid usage log ID")
		return
	}
	c.Header("Cache-Control", "no-store")
	item, err := h.portalService.GetLogDetail(c.Request.Context(), key, logID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *DownstreamHandler) ListErrors(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	page, pageSize := response.ParsePagination(c)
	startTime, endTime, valid := parseDownstreamRange(c, false)
	if !valid {
		return
	}
	var startPtr, endPtr *time.Time
	if !startTime.IsZero() {
		startPtr = &startTime
	}
	if !endTime.IsZero() {
		endPtr = &endTime
	}
	filter := &service.OpsErrorLogFilter{
		StartTime: startPtr,
		EndTime:   endPtr,
		Model:     strings.TrimSpace(c.Query("model")),
		RequestID: strings.TrimSpace(c.Query("request_id")),
		Page:      page,
		PageSize:  pageSize,
	}
	filter.SetSort(c.Query("sort_by"), c.Query("sort_order"))
	if category := strings.TrimSpace(c.Query("category")); category != "" && category != "all" {
		phases, errTypes := service.CategoryToFilter(category)
		filter.ErrorPhasesAny = phases
		filter.ErrorTypesAny = errTypes
	}
	if scRaw := strings.TrimSpace(c.Query("status_code")); scRaw != "" {
		if sc, convErr := strconv.Atoi(scRaw); convErr == nil && sc > 0 {
			filter.StatusCodes = []int{sc}
		}
	}

	c.Header("Cache-Control", "no-store")
	list, err := h.portalService.ListErrors(c.Request.Context(), key, filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, list.Items, int64(list.Total), list.Page, list.PageSize)
}

func (h *DownstreamHandler) GetErrorDetail(c *gin.Context) {
	key, ok := middleware2.GetDownstreamAPIKeyFromContext(c)
	if !ok {
		response.Unauthorized(c, "Invalid downstream session")
		return
	}
	errID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || errID <= 0 {
		response.BadRequest(c, "Invalid error ID")
		return
	}
	c.Header("Cache-Control", "no-store")
	detail, err := h.portalService.GetErrorDetail(c.Request.Context(), key, errID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, detail)
}

func parseDownstreamRange(c *gin.Context, requireRange bool) (time.Time, time.Time, bool) {
	userTZ := c.Query("timezone")
	now := timezone.NowInUserLocation(userTZ)
	var startTime, endTime time.Time

	startDateStr := strings.TrimSpace(c.Query("start_date"))
	endDateStr := strings.TrimSpace(c.Query("end_date"))
	if startDateStr != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", startDateStr, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid start_date format, use YYYY-MM-DD")
			return time.Time{}, time.Time{}, false
		}
		startTime = t
	}
	if endDateStr != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", endDateStr, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid end_date format, use YYYY-MM-DD")
			return time.Time{}, time.Time{}, false
		}
		endTime = t.AddDate(0, 0, 1)
	}

	if requireRange {
		if startTime.IsZero() {
			switch strings.TrimSpace(c.DefaultQuery("period", "")) {
			case "today":
				startTime = timezone.StartOfDayInUserLocation(now, userTZ)
			case "month":
				startTime = timezone.StartOfDayInUserLocation(now.AddDate(0, -1, 0), userTZ)
			default:
				startTime = timezone.StartOfDayInUserLocation(now.AddDate(0, 0, -7), userTZ)
			}
		}
		if endTime.IsZero() {
			endTime = timezone.StartOfDayInUserLocation(now.AddDate(0, 0, 1), userTZ)
		}
	}
	return startTime, endTime, true
}
