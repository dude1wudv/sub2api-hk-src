package service

import "context"

// InvalidateAuthCacheByKey accepts legacy plaintext and stored hashes.
func (s *APIKeyService) InvalidateAuthCacheByKey(ctx context.Context, key string) {
	s.InvalidateAuthCacheByCredential(ctx, key)
}

// InvalidateAuthCacheByHash 按落库的 key_hash（sha256 hex）直接清除认证缓存。
func (s *APIKeyService) InvalidateAuthCacheByHash(ctx context.Context, keyHash string) {
	if keyHash == "" {
		return
	}
	s.deleteAuthCache(ctx, keyHash)
}

// InvalidateAuthCacheByCredential 兼容过渡期：同时接受 key_hash（64 位 hex）与历史明文 key。
func (s *APIKeyService) InvalidateAuthCacheByCredential(ctx context.Context, credential string) {
	if credential == "" {
		return
	}
	if IsAPIKeyHash(credential) {
		s.deleteAuthCache(ctx, credential)
	}
	// A custom plaintext key can also be a 64-character hex string.
	s.deleteAuthCache(ctx, s.authCacheKey(credential))
}

// InvalidateAuthCacheForAPIKey 根据内存 APIKey 对象失效认证缓存（优先 KeyHash，其次 Key 明文）。
func (s *APIKeyService) InvalidateAuthCacheForAPIKey(ctx context.Context, apiKey *APIKey) {
	if apiKey == nil {
		return
	}
	if apiKey.KeyHash != "" {
		s.deleteAuthCache(ctx, apiKey.KeyHash)
	}
	if apiKey.Key != "" {
		derived := s.authCacheKey(apiKey.Key)
		if derived != apiKey.KeyHash {
			s.deleteAuthCache(ctx, derived)
		}
	}
}

// InvalidateAuthCacheByUserID 清除用户相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByUserID(ctx context.Context, userID int64) {
	if userID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByUserID(ctx, userID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

// InvalidateAuthCacheByGroupID 清除分组相关的 API Key 认证缓存
func (s *APIKeyService) InvalidateAuthCacheByGroupID(ctx context.Context, groupID int64) {
	if groupID <= 0 {
		return
	}
	keys, err := s.apiKeyRepo.ListKeysByGroupID(ctx, groupID)
	if err != nil {
		return
	}
	s.deleteAuthCacheByKeys(ctx, keys)
}

func (s *APIKeyService) deleteAuthCacheByKeys(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		s.InvalidateAuthCacheByCredential(ctx, key)
	}
}

func (s *APIKeyService) InvalidateAuthCacheByTeamID(ctx context.Context, teamID int64) {
	if repo, ok := s.apiKeyRepo.(TeamAPIKeyRepository); ok {
		hashes, err := repo.ListKeyHashesByTeamID(ctx, teamID)
		if err == nil {
			for _, hash := range hashes {
				s.deleteAuthCache(ctx, hash)
			}
		}
	}
}

func (s *APIKeyService) InvalidateAuthCacheByTeamAndUserID(ctx context.Context, teamID, userID int64) {
	if repo, ok := s.apiKeyRepo.(TeamAPIKeyRepository); ok {
		hashes, err := repo.ListKeyHashesByTeamAndUserID(ctx, teamID, userID)
		if err == nil {
			for _, hash := range hashes {
				s.deleteAuthCache(ctx, hash)
			}
		}
	}
}
