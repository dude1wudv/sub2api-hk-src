package service

import (
	"context"
	"errors"
	"fmt"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func SmartRoutingPlatformSupported(platform string) bool {
	switch platform {
	case PlatformAnthropic, PlatformOpenAI, PlatformGrok, PlatformKimi, PlatformZhipu, PlatformDeepseek, PlatformMiniMax,
		PlatformGemini, PlatformAntigravity, PlatformComposite:
		return true
	}
	return false
}

type routingGroupReader interface {
	GetRoutingGroups(context.Context, []int64) (map[int64]*Group, error)
}

type routingRPMReader interface {
	GetRoutingRPMOverrides(context.Context, int64, []int64) (map[int64]*int, error)
}

func (s *APIKeyService) routingGroups(ctx context.Context, user *User, ids []int64) (map[int64]*Group, error) {
	if reader, ok := s.groupRepo.(routingGroupReader); ok {
		groups, err := reader.GetRoutingGroups(ctx, ids)
		if err != nil {
			return nil, err
		}
		var subscriptions map[int64]bool
		for id, group := range groups {
			if group.IsSubscriptionType() && subscriptions == nil {
				active, err := s.userSubRepo.ListActiveByUserID(ctx, user.ID)
				if err != nil {
					return nil, err
				}
				subscriptions = make(map[int64]bool, len(active))
				for _, sub := range active {
					subscriptions[sub.GroupID] = true
				}
			}
			if !s.canUserBindGroupInternal(user, group, subscriptions) {
				delete(groups, id)
			}
		}
		return groups, nil
	}
	groups := make(map[int64]*Group, len(ids))
	for _, id := range ids {
		group, err := s.groupRepo.GetByID(ctx, id)
		if errors.Is(err, ErrGroupNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("get routing group: %w", err)
		}
		if s.canUserBindGroup(ctx, user, group) {
			groups[id] = group
		}
	}
	return groups, nil
}

// bindingGroup validates the whole selection before a write and returns the
// already authorized primary group for the response. A singleton is fixed.
func (s *APIKeyService) bindingGroup(ctx context.Context, user *User, primary *int64, ids []int64) (*Group, error) {
	if len(ids) == 0 {
		if primary == nil {
			return nil, nil
		}
		ids = []int64{*primary}
	} else if primary != nil && *primary != ids[0] {
		return nil, infraerrors.BadRequest("SMART_ROUTING_GROUP_CONFLICT", "group_id must match the first routing group")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return nil, infraerrors.BadRequest("SMART_ROUTING_INVALID", "Routing groups must be positive and unique")
		}
		seen[id] = true
	}
	groups, err := s.routingGroups(ctx, user, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		group := groups[id]
		if group == nil || !group.IsActive() {
			return nil, ErrGroupNotAllowed
		}
		if len(ids) > 1 && !SmartRoutingPlatformSupported(group.Platform) {
			return nil, infraerrors.BadRequest("SMART_ROUTING_UNSUPPORTED_GROUP", "Choose an active group that supports smart routing")
		}
	}
	return groups[ids[0]], nil
}

// RoutingBillingGroups uses the current user loaded by self-service authentication.
// Billing reads need the ordered groups but no per-group RPM overrides.
func (s *APIKeyService) RoutingBillingGroups(ctx context.Context, key *APIKey) ([]*Group, error) {
	if key.User == nil || key.User.ID != key.UserID || !key.User.IsActive() || key.TeamID != nil {
		return nil, ErrInsufficientPerms
	}
	return s.activeRoutingGroups(ctx, key.User, key.RoutingGroupIDs)
}

func (s *APIKeyService) activeRoutingGroups(ctx context.Context, user *User, ids []int64) ([]*Group, error) {
	groups, err := s.routingGroups(ctx, user, ids)
	if err != nil {
		return nil, err
	}
	ordered := make([]*Group, 0, len(ids))
	for _, id := range ids {
		if group := groups[id]; group != nil && group.IsActive() && SmartRoutingPlatformSupported(group.Platform) {
			ordered = append(ordered, group)
		}
	}
	return ordered, nil
}

// SmartRoutingKeys reloads permissions and groups for each request.
func (s *APIKeyService) SmartRoutingKeys(ctx context.Context, key *APIKey) ([]*APIKey, error) {
	if key == nil || len(key.RoutingGroupIDs) == 0 {
		return nil, infraerrors.BadRequest("SMART_ROUTING_INVALID", "Invalid routing group configuration")
	}
	user, err := s.userRepo.GetByID(ctx, key.UserID)
	if err != nil {
		return nil, err
	}
	if !user.IsActive() {
		return nil, ErrInsufficientPerms
	}
	groups, err := s.activeRoutingGroups(ctx, user, key.RoutingGroupIDs)
	if err != nil {
		return nil, err
	}
	var overrides map[int64]*int
	reader, batch := s.userGroupRateRepo.(routingRPMReader)
	if batch {
		overrides, err = reader.GetRoutingRPMOverrides(ctx, user.ID, key.RoutingGroupIDs)
		if err != nil {
			return nil, err
		}
	}
	result := make([]*APIKey, 0, len(groups))
	for _, group := range groups {
		id := group.ID
		candidate := *key
		candidateUser := *user
		candidateUser.UserGroupRPMOverride = overrides[id]
		if !batch && s.userGroupRateRepo != nil {
			override, err := s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, user.ID, id)
			if err != nil {
				return nil, err
			}
			candidateUser.UserGroupRPMOverride = override
		}
		candidate.User = &candidateUser
		candidate.GroupID = &group.ID
		candidate.Group = group
		result = append(result, &candidate)
	}
	return result, nil
}
