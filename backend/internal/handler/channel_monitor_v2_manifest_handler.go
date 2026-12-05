package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *ChannelMonitorV2Handler) AdminModelManifest(c *gin.Context) {
	filter, err := h.service.ParseFilter(c.Query("range"), nil, nil, nil)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := h.service.ModelManifest(c.Request.Context(), filter)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}
