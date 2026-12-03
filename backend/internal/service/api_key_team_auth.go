package service

import "context"

func (s *APIKeyService) SetTeamSettings(settings *SettingService) {
	s.teamSettings = settings
}

func (s *APIKeyService) RefreshTeamAuth(ctx context.Context, key *APIKey) error {
	if !s.teamSettings.IsTeamsEnabled(ctx) {
		return ErrTeamsDisabled
	}
	repo, ok := s.apiKeyRepo.(interface {
		LoadTeamAuthContext(context.Context, *APIKey) error
	})
	if !ok {
		return ErrTeamNotFound
	}
	return repo.LoadTeamAuthContext(ctx, key)
}
