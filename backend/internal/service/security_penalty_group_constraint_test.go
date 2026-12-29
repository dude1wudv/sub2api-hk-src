package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func penaltyRouteFixture() (*APIKey, *Group, *Group) {
	primary := &Group{ID: 10, Status: StatusActive, Platform: PlatformOpenAI}
	target := &Group{ID: 20, Status: StatusActive, Platform: PlatformOpenAI}
	key := &APIKey{ID: 8, UserID: 7, User: &User{ID: 7}, GroupID: &target.ID, Group: target}
	return key, primary, target
}

func TestPenaltyGroupConstraintCannotGrantOrTransferAuthorization(t *testing.T) {
	key, primary, target := penaltyRouteFixture()
	ctx, err := ContextWithSecurityPenaltyGroupConstraint(context.Background(), key, &target.ID)
	require.NoError(t, err)
	require.NoError(t, CheckSecurityPenaltySelectedGroup(ctx, key))

	otherGroupKey := *key
	otherGroupKey.GroupID = &primary.ID
	otherGroupKey.Group = primary
	require.ErrorIs(t, CheckSecurityPenaltySelectedGroup(ctx, &otherGroupKey), ErrSecurityPenaltyGroupRestricted)

	otherKey := *key
	otherKey.ID++
	require.ErrorIs(t, CheckSecurityPenaltySelectedGroup(ctx, &otherKey), ErrSecurityPenaltyGroupRestricted)

	otherUser := *key
	otherUser.UserID++
	require.ErrorIs(t, CheckSecurityPenaltySelectedGroup(ctx, &otherUser), ErrSecurityPenaltyGroupRestricted)

	target.IsExclusive = true
	require.ErrorIs(t, CheckSecurityPenaltySelectedGroup(ctx, key), ErrSecurityPenaltyGroupRestricted, "revoked user ACL remains authoritative")
	_, err = ContextWithSecurityPenaltyGroupConstraint(context.Background(), key, &target.ID)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted, "initial admission checks the user ACL")

	_, err = ContextWithSecurityPenaltyGroupConstraint(context.Background(), &otherGroupKey, &target.ID)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted, "an unbound target is never granted")

	require.NoError(t, CheckSecurityPenaltySelectedGroup(context.Background(), nil), "disabled feature changes no existing route")
	cleared, err := ContextWithSecurityPenaltyGroupConstraint(ctx, key, nil)
	require.NoError(t, err)
	require.NoError(t, CheckSecurityPenaltySchedulingGroup(cleared, &primary.ID), "a freshly audited WebSocket turn can clear an expired restriction")
}

func TestPenaltyConstraintPrecedesStickyAndPreviousResponseLookups(t *testing.T) {
	key, primary, target := penaltyRouteFixture()
	ctx, err := ContextWithSecurityPenaltyGroupConstraint(context.Background(), key, &target.ID)
	require.NoError(t, err)
	// Nil services intentionally panic if any database/cache/scheduler is touched.
	var gateway *GatewayService
	_, err = gateway.SelectAccountForModelWithExclusions(ctx, &primary.ID, "old-sticky", "model", nil)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted)
	_, err = gateway.SelectAccountWithLoadAwareness(ctx, &primary.ID, "old-sticky", "model", nil, "", 7)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted)
	var openai *OpenAIGatewayService
	_, err = openai.selectAccountForModelWithExclusions(ctx, &primary.ID, PlatformOpenAI, "old-sticky", "model", nil, false, 123, OpenAIEndpointCapabilityResponses, false)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted)
	_, err = openai.selectAccountWithLoadAwareness(ctx, &primary.ID, PlatformOpenAI, "old-sticky", "model", nil, false, OpenAIEndpointCapabilityResponses,"", false, OpenAIUpstreamTransportAny)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted)
	_, _, err = openai.selectAccountWithSchedulerOnce(ctx, &primary.ID, "resp_old", "old-sticky", "model", nil, OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, "", false, PlatformOpenAI, false, false)
	require.ErrorIs(t, err, ErrSecurityPenaltyGroupRestricted)
}
