package repository

import (
	"fmt"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRoutingGroupsBatchAndKeyPersistence(t *testing.T) {
	ctx := t.Context()
	keys, client := newAPIKeyRepoSQLite(t)
	groups := newGroupRepositoryWithSQL(client, nil)
	user := mustCreateAPIKeyRepoUser(t, ctx, client, "routes@example.test")
	ids := make([]int64, 12)
	for i := range ids {
		group := &service.Group{
			Name: fmt.Sprintf("route-%d", i), Platform: service.PlatformGemini,
			Status: service.StatusActive, RateMultiplier: float64(i + 1),
		}
		require.NoError(t, groups.Create(ctx, group))
		ids[i] = group.ID
	}
	key := &service.APIKey{
		Name: "batch", Key: "test-batch-routing", UserID: user.ID, Status: service.StatusActive,
		GroupID: &ids[0], RoutingGroupIDs: ids,
	}
	require.NoError(t, keys.Create(ctx, key))
	got, err := keys.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, ids, got.RoutingGroupIDs)
	require.NoError(t, client.Group.UpdateOneID(ids[1]).SetDeletedAt(time.Now()).Exec(ctx))
	loaded, err := groups.GetRoutingGroups(ctx, ids)
	require.NoError(t, err)
	require.Len(t, loaded, 11)
	require.NotContains(t, loaded, ids[1])
	require.Equal(t, 12.0, loaded[ids[11]].RateMultiplier)
	key.GroupID, key.RoutingGroupIDs = &ids[11], []int64{}
	require.NoError(t, keys.Update(ctx, key, service.APIKeyUpdateFields{GroupID: true, RoutingGroupIDs: true}))
	got, err = keys.GetByID(ctx, key.ID)
	require.NoError(t, err)
	require.Equal(t, []int64{ids[11]}, got.CandidateGroupIDs())
	require.Empty(t, got.RoutingGroupIDs)
}
