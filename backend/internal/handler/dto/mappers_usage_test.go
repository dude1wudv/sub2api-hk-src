package dto

import (
	"encoding/json"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageLogFromService_Timing(t *testing.T) {
	t.Parallel()
	firstByte, write := 51, 0
	log := &service.UsageLog{UpstreamFirstByteMs: &firstByte, DownstreamWriteMs: &write}
	for _, record := range []any{UsageLogFromService(log), UsageLogFromServiceAdmin(log)} {
		data, err := json.Marshal(record)
		require.NoError(t, err)
		require.Contains(t, string(data), `"upstream_first_byte_ms":51`)
		require.Contains(t, string(data), `"downstream_write_ms":0`)
	}
	historical, err := json.Marshal(UsageLogFromService(&service.UsageLog{}))
	require.NoError(t, err)
	require.Contains(t, string(historical), `"upstream_first_byte_ms":null`)
	require.Contains(t, string(historical), `"downstream_write_ms":null`)
}

func TestUsageLogFromService_IncludesOpenAIWSMode(t *testing.T) {
	t.Parallel()

	wsLog := &service.UsageLog{
		RequestID:    "req_1",
		Model:        "gpt-5.3-codex",
		OpenAIWSMode: true,
	}
	httpLog := &service.UsageLog{
		RequestID:    "resp_1",
		Model:        "gpt-5.3-codex",
		OpenAIWSMode: false,
	}

	require.True(t, UsageLogFromService(wsLog).OpenAIWSMode)
	require.False(t, UsageLogFromService(httpLog).OpenAIWSMode)
	require.True(t, UsageLogFromServiceAdmin(wsLog).OpenAIWSMode)
	require.False(t, UsageLogFromServiceAdmin(httpLog).OpenAIWSMode)
}

func TestUsageLogFromService_PreservesNativeCompactionAndStream(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:          "resp_compaction",
		Model:              "gpt-5.6-sol",
		RequestType:        service.RequestTypeStream,
		Stream:             true,
		NativeCompactionV2: true,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)
	require.Equal(t, "stream", userDTO.RequestType)
	require.True(t, userDTO.Stream)
	require.True(t, userDTO.NativeCompactionV2)
	require.Equal(t, "stream", adminDTO.RequestType)
	require.True(t, adminDTO.Stream)
	require.True(t, adminDTO.NativeCompactionV2)
}

func TestUsageLogFromService_PrefersRequestTypeForLegacyFields(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:    "req_2",
		Model:        "gpt-5.3-codex",
		RequestType:  service.RequestTypeWSV2,
		Stream:       false,
		OpenAIWSMode: false,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "ws_v2", userDTO.RequestType)
	require.True(t, userDTO.Stream)
	require.True(t, userDTO.OpenAIWSMode)
	require.Equal(t, "ws_v2", adminDTO.RequestType)
	require.True(t, adminDTO.Stream)
	require.True(t, adminDTO.OpenAIWSMode)
}

func TestUsageCleanupTaskFromService_RequestTypeMapping(t *testing.T) {
	t.Parallel()

	requestType := int16(service.RequestTypeStream)
	task := &service.UsageCleanupTask{
		ID:     1,
		Status: service.UsageCleanupStatusPending,
		Filters: service.UsageCleanupFilters{
			RequestType: &requestType,
		},
	}

	dtoTask := UsageCleanupTaskFromService(task)
	require.NotNil(t, dtoTask)
	require.NotNil(t, dtoTask.Filters.RequestType)
	require.Equal(t, "stream", *dtoTask.Filters.RequestType)
}

func TestRequestTypeStringPtrNil(t *testing.T) {
	t.Parallel()
	require.Nil(t, requestTypeStringPtr(nil))
}

func TestUsageLogFromService_IncludesServiceTierForUserAndAdmin(t *testing.T) {
	t.Parallel()

	serviceTier := "priority"
	inboundEndpoint := "/v1/chat/completions"
	upstreamEndpoint := "/v1/responses"
	log := &service.UsageLog{
		RequestID:             "req_3",
		Model:                 "gpt-5.4",
		ServiceTier:           &serviceTier,
		InboundEndpoint:       &inboundEndpoint,
		UpstreamEndpoint:      &upstreamEndpoint,
		AccountRateMultiplier: f64Ptr(1.5),
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.NotNil(t, userDTO.ServiceTier)
	require.Equal(t, serviceTier, *userDTO.ServiceTier)
	require.NotNil(t, userDTO.InboundEndpoint)
	require.Equal(t, inboundEndpoint, *userDTO.InboundEndpoint)
	require.Nil(t, userDTO.UpstreamEndpoint)
	require.NotNil(t, adminDTO.ServiceTier)
	require.Equal(t, serviceTier, *adminDTO.ServiceTier)
	require.NotNil(t, adminDTO.InboundEndpoint)
	require.Equal(t, inboundEndpoint, *adminDTO.InboundEndpoint)
	require.NotNil(t, adminDTO.UpstreamEndpoint)
	require.Equal(t, upstreamEndpoint, *adminDTO.UpstreamEndpoint)
	require.NotNil(t, adminDTO.AccountRateMultiplier)
	require.InDelta(t, 1.5, *adminDTO.AccountRateMultiplier, 1e-12)
}

func TestUsageLogFromService_UsesRequestedModelAndKeepsUpstreamAdminOnly(t *testing.T) {
	t.Parallel()

	upstreamModel := "claude-sonnet-4-20250514"
	upstreamResponseModel := "claude-sonnet-4-20250513"
	upstreamModelMismatch := true
	log := &service.UsageLog{
		RequestID:             "req_4",
		Model:                 upstreamModel,
		RequestedModel:        "claude-sonnet-4",
		UpstreamModel:         &upstreamModel,
		UpstreamResponseModel: &upstreamResponseModel,
		UpstreamModelMismatch: &upstreamModelMismatch,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "claude-sonnet-4", userDTO.Model)
	require.Equal(t, "claude-sonnet-4", adminDTO.Model)

	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "upstream_model")
	require.NotContains(t, string(userJSON), "upstream_response_model")
	require.NotContains(t, string(userJSON), "upstream_model_mismatch")

	adminJSON, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"upstream_model":"claude-sonnet-4-20250514"`)
	require.Contains(t, string(adminJSON), `"upstream_response_model":"claude-sonnet-4-20250513"`)
	require.Contains(t, string(adminJSON), `"upstream_model_mismatch":true`)
}

func TestUsageLogFromService_KeepsUserBillingAndIPWithoutAdminCostFields(t *testing.T) {
	t.Parallel()

	ipAddress := "203.0.113.10"
	accountRateMultiplier := 1.5
	accountStatsCost := 0.21
	log := &service.UsageLog{
		RequestID:             "req_user_visible_billing",
		Model:                 "gpt-5.4",
		InputCost:             0.01,
		OutputCost:            0.02,
		CacheCreationCost:     0.03,
		CacheReadCost:         0.04,
		TotalCost:             0.10,
		ActualCost:            0.08,
		RateMultiplier:        0.8,
		IPAddress:             &ipAddress,
		AccountRateMultiplier: &accountRateMultiplier,
		AccountStatsCost:      &accountStatsCost,
	}

	userDTO := UsageLogFromService(log)
	require.Equal(t, 0.01, userDTO.InputCost)
	require.Equal(t, 0.02, userDTO.OutputCost)
	require.Equal(t, 0.03, userDTO.CacheCreationCost)
	require.Equal(t, 0.04, userDTO.CacheReadCost)
	require.Equal(t, 0.10, userDTO.TotalCost)
	require.Equal(t, 0.08, userDTO.ActualCost)
	require.Equal(t, 0.8, userDTO.RateMultiplier)
	require.NotNil(t, userDTO.IPAddress)
	require.Equal(t, ipAddress, *userDTO.IPAddress)

	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "account_rate_multiplier")
	require.NotContains(t, string(userJSON), "account_stats_cost")
	require.NotContains(t, string(userJSON), "account_cost")
}

func TestUsageLogFromService_UsersSeeRequestedReasoningEffortOnly(t *testing.T) {
	t.Parallel()

	requested := "max"
	forwarded := "xhigh"
	log := &service.UsageLog{
		RequestID:                "req_effort",
		Model:                    "gpt-5.4",
		ReasoningEffort:          &forwarded,
		RequestedReasoningEffort: &requested,
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.NotNil(t, userDTO.ReasoningEffort)
	require.Equal(t, requested, *userDTO.ReasoningEffort)
	require.NotNil(t, adminDTO.ReasoningEffort)
	require.Equal(t, requested, *adminDTO.ReasoningEffort)
	require.NotNil(t, adminDTO.UpstreamReasoningEffort)
	require.Equal(t, forwarded, *adminDTO.UpstreamReasoningEffort)

	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.Contains(t, string(userJSON), `"reasoning_effort":"max"`)
	require.NotContains(t, string(userJSON), "upstream_reasoning_effort")
	require.NotContains(t, string(userJSON), "requested_reasoning_effort")

	adminJSON, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"reasoning_effort":"max"`)
	require.Contains(t, string(adminJSON), `"upstream_reasoning_effort":"xhigh"`)
}

func TestUsageLogFromService_DefaultReasoningIsNotClientRequested(t *testing.T) {
	t.Parallel()
	source, forwarded, staleRequested := service.ReasoningEffortSourceDefault, "medium", "high"
	log := &service.UsageLog{
		Model: "gpt-6.1-sol", ReasoningEffort: &forwarded,
		RequestedReasoningEffort: &staleRequested, ReasoningEffortSource: &source,
	}
	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)
	require.Nil(t, userDTO.ReasoningEffort)
	require.Nil(t, adminDTO.ReasoningEffort)
	require.Equal(t, &forwarded, adminDTO.UpstreamReasoningEffort)
	require.Equal(t, &source, adminDTO.ReasoningEffortSource)
	userJSON, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userJSON), "reasoning_effort_source")
	adminJSON, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.Contains(t, string(adminJSON), `"reasoning_effort_source":"default"`)
	require.Contains(t, string(adminJSON), `"upstream_reasoning_effort":"medium"`)
}

func TestUsageLogFromService_OmitsUpstreamReasoningEffortWhenUnmapped(t *testing.T) {
	t.Parallel()

	effort := "high"
	log := &service.UsageLog{
		RequestID:                "req_effort_same",
		Model:                    "gpt-5.4",
		ReasoningEffort:          &effort,
		RequestedReasoningEffort: &effort,
	}

	adminDTO := UsageLogFromServiceAdmin(log)
	require.NotNil(t, adminDTO.ReasoningEffort)
	require.Equal(t, effort, *adminDTO.ReasoningEffort)
	require.Nil(t, adminDTO.UpstreamReasoningEffort)

	adminJSON, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.NotContains(t, string(adminJSON), "upstream_reasoning_effort")

	// Persistent mode: omitted upstream_reasoning_effort when unmapped, preserved when downgraded
	persistent := "persistent"
	samePersistent := UsageLogFromServiceAdmin(&service.UsageLog{
		RequestID:                "req_persistent_same",
		Model:                    "gpt-6.3-astra",
		ReasoningEffort:          &persistent,
		RequestedReasoningEffort: &persistent,
	})
	require.NotNil(t, samePersistent.ReasoningEffort)
	require.Equal(t, "persistent", *samePersistent.ReasoningEffort)
	require.Nil(t, samePersistent.UpstreamReasoningEffort)

	downgradedPersistent := UsageLogFromServiceAdmin(&service.UsageLog{
		RequestID:                "req_persistent_capped",
		Model:                    "gpt-6.3-astra",
		ReasoningEffort:          &effort,
		RequestedReasoningEffort: &persistent,
	})
	require.NotNil(t, downgradedPersistent.ReasoningEffort)
	require.Equal(t, "persistent", *downgradedPersistent.ReasoningEffort)
	require.NotNil(t, downgradedPersistent.UpstreamReasoningEffort)
	require.Equal(t, "high", *downgradedPersistent.UpstreamReasoningEffort)

	// Distinct non-ceiling values ("none" vs "persistent") must not collide as equal
	none := "none"
	distinctNonCeiling := UsageLogFromServiceAdmin(&service.UsageLog{
		RequestID:                "req_none_vs_persistent",
		Model:                    "gpt-6.3-astra",
		ReasoningEffort:          &persistent,
		RequestedReasoningEffort: &none,
	})
	require.NotNil(t, distinctNonCeiling.UpstreamReasoningEffort)
	require.Equal(t, "persistent", *distinctNonCeiling.UpstreamReasoningEffort)
}

func TestUsageLogFromService_FallsBackToLegacyModelWhenRequestedModelMissing(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID: "req_legacy",
		Model:     "claude-3",
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	require.Equal(t, "claude-3", userDTO.Model)
	require.Equal(t, "claude-3", adminDTO.Model)
}

func TestUsageLogFromService_IncludesImageBillingMetadataForUserAndAdmin(t *testing.T) {
	t.Parallel()

	imageSize := "4K"
	inputSize := "1024x1024"
	outputSize := "3840x2160"
	source := "output"
	log := &service.UsageLog{
		RequestID:          "req_image_metadata",
		Model:              "gpt-image-2",
		ImageCount:         2,
		ImageSize:          &imageSize,
		ImageInputSize:     &inputSize,
		ImageOutputSize:    &outputSize,
		ImageSizeSource:    &source,
		ImageSizeBreakdown: map[string]int{"4K": 2},
	}

	userDTO := UsageLogFromService(log)
	adminDTO := UsageLogFromServiceAdmin(log)

	for _, got := range []*UsageLog{userDTO, &adminDTO.UsageLog} {
		require.Equal(t, 2, got.ImageCount)
		require.NotNil(t, got.ImageSize)
		require.Equal(t, imageSize, *got.ImageSize)
		require.NotNil(t, got.ImageInputSize)
		require.Equal(t, inputSize, *got.ImageInputSize)
		require.NotNil(t, got.ImageOutputSize)
		require.Equal(t, outputSize, *got.ImageOutputSize)
		require.NotNil(t, got.ImageSizeSource)
		require.Equal(t, source, *got.ImageSizeSource)
		require.Equal(t, map[string]int{"4K": 2}, got.ImageSizeBreakdown)
	}
}

func TestUsageLogFromService_PreservesHistoricalMissingImageSize(t *testing.T) {
	t.Parallel()

	log := &service.UsageLog{
		RequestID:  "req_legacy_image_missing_size",
		Model:      "gpt-image-2",
		ImageCount: 1,
		ImageSize:  nil,
	}

	dto := UsageLogFromService(log)
	require.Equal(t, 1, dto.ImageCount)
	require.Nil(t, dto.ImageSize)
	require.Nil(t, dto.ImageInputSize)
	require.Nil(t, dto.ImageOutputSize)
	require.Nil(t, dto.ImageSizeSource)
	require.Nil(t, dto.ImageSizeBreakdown)

	body, err := json.Marshal(dto)
	require.NoError(t, err)
	require.Contains(t, string(body), `"image_size":null`)
	require.NotContains(t, string(body), `"image_size":"2K"`)
}

func f64Ptr(value float64) *float64 {
	return &value
}

func TestUsageLogFromServiceAdmin_SessionTransitionFields(t *testing.T) {
	t.Parallel()

	sessionID := "session-admin"
	previousAccountID := int64(41)
	previous := &service.Account{
		ID:   previousAccountID,
		Name: "previous-account",
		Credentials: map[string]any{
			"access_token": "previous-secret",
		},
		Proxy: &service.Proxy{ID: 7, Name: "private-proxy"},
	}
	current := &service.Account{
		ID:   42,
		Name: "current-account",
		Credentials: map[string]any{
			"api_key": "current-secret",
		},
		Proxy: &service.Proxy{ID: 8, Name: "private-proxy"},
	}
	log := &service.UsageLog{
		ID:                     123,
		UserID:                 9,
		AccountID:              current.ID,
		RequestID:              "req_session_admin",
		Model:                  "gpt-5.4",
		SessionID:              &sessionID,
		Account:                current,
		SessionAccountSwitched: true,
		PreviousAccountID:      &previousAccountID,
		PreviousAccount:        previous,
	}

	adminDTO := UsageLogFromServiceAdmin(log)
	require.Equal(t, &sessionID, adminDTO.SessionID)
	require.True(t, adminDTO.SessionAccountSwitched)
	require.NotNil(t, adminDTO.PreviousAccountID)
	require.Equal(t, previousAccountID, *adminDTO.PreviousAccountID)
	require.Equal(t, &AccountSummary{ID: previousAccountID, Name: previous.Name}, adminDTO.PreviousAccount)
	require.Equal(t, &AccountSummary{ID: current.ID, Name: current.Name}, adminDTO.Account)

	adminBody, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	var adminPayload map[string]any
	require.NoError(t, json.Unmarshal(adminBody, &adminPayload))
	require.Equal(t, sessionID, adminPayload["session_id"])
	require.Equal(t, true, adminPayload["session_account_switched"])
	require.Equal(t, float64(previousAccountID), adminPayload["previous_account_id"])
	previousPayload, ok := adminPayload["previous_account"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, float64(previousAccountID), previousPayload["id"])
	require.Equal(t, previous.Name, previousPayload["name"])
	require.NotContains(t, previousPayload, "credentials")
	require.NotContains(t, previousPayload, "proxy")

	userDTO := UsageLogFromService(log)
	userBody, err := json.Marshal(userDTO)
	require.NoError(t, err)
	var userPayload map[string]any
	require.NoError(t, json.Unmarshal(userBody, &userPayload))
	require.Equal(t, sessionID, userPayload["session_id"])
	require.NotContains(t, userPayload, "session_account_switched")
	require.NotContains(t, userPayload, "previous_account_id")
	require.NotContains(t, userPayload, "previous_account")
}

func TestChatAuxiliaryUsageDTO(t *testing.T) {
	metadata := &service.ChatAuxiliaryUsage{PriceBasis: service.ChatAuxiliaryPriceBasis, Provider: "deepseek", Items: []service.ChatAuxiliaryUsageItem{{Kind: "native_files", Unit: "page", UnitPrice: "0", PriceQuantity: 1, ChargedCost: "0.00000000", MeteringStatus: "unreported", QuantitySource: "provider_unreported"}}}
	got := UsageLogFromService(&service.UsageLog{ChatAuxiliaryUsage: metadata})
	require.Equal(t, metadata, got.ChatAuxiliaryUsage)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"quantity":null`)
	require.Contains(t, string(raw), `"chat_auxiliary_usage"`)
}

func TestUsageLogFromService_OmitsAccountIDForUserAndKeepsForAdmin(t *testing.T) {
	t.Parallel()
	log := &service.UsageLog{
		ID:        100,
		UserID:    20,
		APIKeyID:  30,
		AccountID: 42,
		Model:     "claude-sonnet-4-5",
	}

	userDTO := UsageLogFromService(log)
	require.Equal(t, int64(0), userDTO.AccountID)
	userRaw, err := json.Marshal(userDTO)
	require.NoError(t, err)
	require.NotContains(t, string(userRaw), `"account_id"`)

	adminDTO := UsageLogFromServiceAdmin(log)
	require.Equal(t, int64(42), adminDTO.AccountID)
	adminRaw, err := json.Marshal(adminDTO)
	require.NoError(t, err)
	require.Contains(t, string(adminRaw), `"account_id":42`)
}
