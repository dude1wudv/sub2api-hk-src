//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type stubChatCredKeys struct {
	groups  []Group
	lastReq CreateAPIKeyRequest
}

func (s *stubChatCredKeys) GetAvailableGroups(_ context.Context, _ int64) ([]Group, error) {
	return s.groups, nil
}

func (s *stubChatCredKeys) Create(_ context.Context, userID int64, req CreateAPIKeyRequest) (*APIKey, error) {
	s.lastReq = req
	return &APIKey{
		ID:                    99,
		UserID:                userID,
		GroupID:               req.GroupID,
		Key:                   "sk-chat-generated-0123456789abcdef",
		Status:                StatusActive,
		PreserveManagedSecret: req.PreserveManagedSecret,
	}, nil
}

type stubChatCredRepo struct {
	binding *ChatCredentialRecord
}

func (r *stubChatCredRepo) WithCredential(
	ctx context.Context,
	_ int64,
	_ int64,
	fn func(context.Context, *ChatCredentialRecord) (*APIKey, error),
) (*APIKey, error) {
	return fn(ctx, r.binding)
}

func TestChatCredentialService_SetsPreserveManagedSecretOnCreate(t *testing.T) {
	keys := &stubChatCredKeys{groups: []Group{{ID: 7, Name: "default"}}}
	svc := &ChatCredentialService{
		repo: &stubChatCredRepo{},
		keys: keys,
	}

	got, err := svc.Ensure(context.Background(), 42, 7)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, keys.lastReq.PreserveManagedSecret, "Web Chat keys must opt into dual-track key_cipher preservation")
}

func TestCharityService_RecognizesHashOnlyCharityKeyByKeyPrefix(t *testing.T) {
	// Fallback path when snapshot lookup fails (snap == nil) must match CharityKeyPrefix on KeyPrefix even when Key is empty.
	svc := &CharityService{
		repo: &failingCharitySnapshotRepo{},
	}
	hashOnlyKey := &APIKey{
		ID:        10,
		UserID:    999,
		Key:       "",
		KeyPrefix: CharityKeyPrefix, // "sk-free-"
		KeyHash:   HashAPIKey(CharityKeyPrefix + "0123456789abcdef0123456789abcdef"),
	}
	require.True(t, svc.IsCharityAPIKey(context.Background(), hashOnlyKey))

	res, err := svc.AdmitRequest(context.Background(), hashOnlyKey, "127.0.0.1", false, nil)
	require.Error(t, err)
	require.NotNil(t, res)
	require.True(t, res.IsCharity)
}

type failingCharitySnapshotRepo struct {
	CharityRepository
}

func (f *failingCharitySnapshotRepo) GetSettings(_ context.Context) (*CharityPoolSettings, error) {
	return nil, errors.New("db unavailable")
}

func TestDownstreamPortal_HashOnlyKeyHintAndCacheInvalidation(t *testing.T) {
	hashOnlyKey := &APIKey{
		ID:        5,
		Key:       "",
		KeyPrefix: "sk-abcde",
		KeyHash:   HashAPIKey("sk-abcdef0123456789abcdef"),
	}
	require.Equal(t, "sk-abcde••••", maskAPIKeyHintForKey(hashOnlyKey))
	require.Equal(t, hashOnlyKey.KeyHash, hashOnlyKey.AuthCacheIdentifier())
}
