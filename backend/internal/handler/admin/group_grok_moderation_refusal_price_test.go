package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupGrokModerationRefusalPriceUpdateRequest(t *testing.T) {
	for _, test := range []struct {
		name, body string
		clear      bool
		price      *float64
		status     int
	}{
		{name: "omitted", body: `{}`, status: http.StatusOK},
		{name: "null", body: `{"grok_moderation_refusal_price":null}`, clear: true, status: http.StatusOK},
		{name: "zero", body: `{"grok_moderation_refusal_price":0}`, price: new(float64), status: http.StatusOK},
		{name: "custom", body: `{"grok_moderation_refusal_price":0.125}`, price: new(0.125), status: http.StatusOK},
		{name: "string", body: `{"grok_moderation_refusal_price":"0"}`, status: http.StatusBadRequest},
		{name: "overflow", body: `{"grok_moderation_refusal_price":1e309}`, status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc := newStubAdminService()
			h := NewGroupHandler(svc, nil, nil)
			router := gin.New()
			router.PUT("/groups/:id", h.Update)
			req := httptest.NewRequest(http.MethodPut, "/groups/12", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			require.Equal(t, test.status, res.Code, res.Body.String())
			if test.status == http.StatusOK {
				require.Len(t, svc.updatedGroups, 1)
				require.Equal(t, test.clear, svc.updatedGroups[0].ClearGrokModerationRefusalPrice)
				require.Equal(t, test.price, svc.updatedGroups[0].GrokModerationRefusalPrice)
			} else {
				require.Empty(t, svc.updatedGroups)
			}
		})
	}
}

func TestGroupGrokModerationRefusalPriceResponse(t *testing.T) {
	for _, price := range []any{nil, float64(0), 0.125} {
		group := &service.Group{}
		if value, ok := price.(float64); ok {
			group.GrokModerationRefusalPrice = &value
		}
		payload, err := json.Marshal(dto.GroupFromServiceAdmin(group))
		require.NoError(t, err)
		var fields map[string]any
		require.NoError(t, json.Unmarshal(payload, &fields))
		require.Contains(t, fields, "grok_moderation_refusal_price")
		require.Equal(t, price, fields["grok_moderation_refusal_price"])
	}
}
