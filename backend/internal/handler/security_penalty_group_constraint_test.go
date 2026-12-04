package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSecurityAuditBindsConstraintAndChecksSelectedGroup(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	groupA := int64(11)
	groupB := int64(22)
	user := &service.User{ID: 7}
	key := &service.APIKey{ID: 1, UserID: 7, User: user, GroupID: &groupA}
	selected := &service.APIKey{
		ID: 1, UserID: 7, User: user, GroupID: &groupB,
		Group: &service.Group{ID: groupB, Status: service.StatusActive},
	}

	// Single-group key cannot bind a penalty target outside its own group.
	rejected := bindSecurityAuditGroupConstraint(c, key, securityaudit.Decision{
		Kind:              securityaudit.DecisionAllow,
		AllowNextStage:    true,
		RestrictedGroupID: &groupB,
	})
	require.False(t, rejected.AllowNextStage)
	require.Equal(t, http.StatusForbidden, rejected.HTTPStatus)
	require.Equal(t, "security_penalty_group_restricted", rejected.ErrorCode)

	// Matching group binds cleanly and enforces CheckSecurityPenaltySelectedGroup.
	allowed := bindSecurityAuditGroupConstraint(c, selected, securityaudit.Decision{
		Kind:              securityaudit.DecisionAllow,
		AllowNextStage:    true,
		RestrictedGroupID: &groupB,
	})
	require.True(t, allowed.AllowNextStage)
	require.ErrorIs(t, service.CheckSecurityPenaltySelectedGroup(c.Request.Context(), key), service.ErrSecurityPenaltyGroupRestricted)
	require.NoError(t, service.CheckSecurityPenaltySelectedGroup(c.Request.Context(), selected))
}

func TestPenaltyGroupForbiddenIsNotAnUpstreamOrBillingError(t *testing.T) {
	fallback := noAccountErrorClassification{Status: http.StatusServiceUnavailable, ErrType: "api_error", Message: "unavailable"}
	got := classifySelectionFailureError(service.ErrSecurityPenaltyGroupRestricted, fallback)
	require.Equal(t, http.StatusForbidden, got.Status)
	require.Equal(t, "security_penalty_group_restricted", got.ErrType)
	got = classifySelectionFailureError(errors.New("upstream HTTP 403"), fallback)
	require.Equal(t, fallback, got, "arbitrary upstream errors must preserve their original path")
	status, code, _, _ := billingErrorDetails(service.ErrSecurityPenaltyGroupRestricted)
	require.Equal(t, http.StatusForbidden, status)
	require.Equal(t, "security_penalty_group_restricted", code)
}
