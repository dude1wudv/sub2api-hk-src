package middleware

import (
	"net/http"
	"testing"
)

func TestPersonalAPIKeyCannotAccessTeams(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{"/api/v1/teams", "/api/v1/teams/42", "/api/v1/teams/42/keys", "/api/v1/teams/invitations/preview"} {
			for _, keyCanWrite := range []bool{false, true} {
				if forbidden, _, _ := checkPersonalAPIKeyRouteAccess(method, path, path, keyCanWrite); !forbidden {
					t.Errorf("personal API key allowed access to %s %s (key write permission: %t)", method, path, keyCanWrite)
				}
			}
		}
	}
}
