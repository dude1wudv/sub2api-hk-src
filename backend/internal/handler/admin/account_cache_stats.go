package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// POST /api/v1/admin/accounts/cache-stats/batch
func (h *AccountHandler) GetBatchCacheStats(c *gin.Context) {
	var req struct {
		AccountIDs    []int64 `json:"account_ids" binding:"required,min=1,max=200,dive,gt=0"`
		GroupID       int64   `json:"group_id" binding:"min=-1"`
		WindowMinutes int     `json:"window_minutes" binding:"oneof=5 15 60"`
	}
	req.WindowMinutes = 5
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid account_ids, group_id or window_minutes")
		return
	}
	stats, err := h.accountUsageService.GetBatchCacheStats(c.Request.Context(), normalizeInt64IDList(req.AccountIDs), req.GroupID, req.WindowMinutes)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"stats": stats, "group_id": req.GroupID, "window_minutes": req.WindowMinutes})
}
