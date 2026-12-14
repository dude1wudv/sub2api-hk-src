//go:build unit

package handler

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestKeyRouteIDsAndEmbeddedTeamFields(t *testing.T) {
	for _, tc := range []struct {
		body    string
		want    *[]int64
		invalid bool
	}{
		{`{}`, nil, false},
		{`{"group_ids":[]}`, &[]int64{}, false},
		{`{"routing_group_ids":[]}`, &[]int64{}, false},
		{`{"group_id":7,"group_ids":[7],"routing_group_ids":[]}`, &[]int64{7}, false},
		{`{"group_ids":[7,2]}`, &[]int64{7, 2}, false},
		{`{"routing_group_ids":[7,2]}`, &[]int64{7, 2}, false},
		{`{"group_ids":[7,2],"routing_group_ids":[7,2]}`, &[]int64{7, 2}, false},
		{`{"group_id":2,"group_ids":[7,2]}`, nil, true},
		{`{"group_ids":[7,2],"routing_group_ids":[2,7]}`, nil, true},
	} {
		var req personalKeyUpdateRequest
		require.NoError(t, json.Unmarshal([]byte(tc.body), &req))
		got, err := keyRouteIDs(req.GroupID, req.RoutingGroupIDs, req.GroupIDs)
		require.Equal(t, tc.invalid, err != nil, tc.body)
		require.Equal(t, tc.want, got, tc.body)
	}
	body := []byte(`{"group_ids":[9,7],"routing_group_ids":[7,9]}`)
	var create teamAPIKeyCreateRequest
	var update teamAPIKeyUpdateRequest
	var personal personalKeyCreateRequest
	for _, request := range []any{&create, &update, &personal} {
		require.NoError(t, json.Unmarshal(body, request))
	}
	require.Equal(t, []int64{9, 7}, create.GroupIDs)
	require.Equal(t, create.GroupIDs, *update.GroupIDs)
	require.Equal(t, create.GroupIDs, *personal.GroupIDs)
	require.Equal(t, []int64{7, 9}, create.RoutingGroupIDs)
	require.Equal(t, create.RoutingGroupIDs, *update.RoutingGroupIDs)
}

func TestKeyRouteResponseCompatibility(t *testing.T) {
	for _, tc := range []struct {
		key    service.APIKey
		mode   string
		ids    []int64
		legacy []int64
	}{
		{service.APIKey{}, "none", []int64{}, []int64{}},
		{service.APIKey{GroupID: new(int64(9))}, "single", []int64{9}, []int64{}},
		{service.APIKey{GroupID: new(int64(9)), RoutingGroupIDs: []int64{9}}, "single", []int64{9}, []int64{}},
		{service.APIKey{GroupID: new(int64(9)), RoutingGroupIDs: []int64{9, 7}}, "smart", []int64{9, 7}, []int64{9, 7}},
	} {
		got := dto.APIKeyFromService(&tc.key)
		require.Equal(t, tc.ids, got.GroupIDs)
		require.Equal(t, tc.legacy, got.RoutingGroupIDs)
		require.Equal(t, tc.mode, got.RouteMode)
		require.Equal(t, len(tc.ids), got.RouteGroupCount)
		require.Equal(t, tc.mode == "smart", got.IsSmartRouting)
	}
}

func TestValidateAPIKeyCreateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	positiveDays, zeroDays, negativeDays := 1, 0, -1
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{}))
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{Quota: &zero, RateLimit5h: &large, ExpiresInDays: &positiveDays}))

	for _, req := range []CreateAPIKeyRequest{
		{Quota: &negative},
		{Quota: &nan},
		{RateLimit5h: &inf},
		{RateLimit1d: &negative},
		{RateLimit7d: &negative},
		{ExpiresInDays: &zeroDays},
		{ExpiresInDays: &negativeDays},
	} {
		require.Error(t, validateAPIKeyCreateRequest(req))
	}
}

func TestValidateAPIKeyUpdateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(-1)
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateAPIKeyUpdateRequest(req))
	}
}
