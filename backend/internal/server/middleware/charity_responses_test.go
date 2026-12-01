package middleware

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type charityResponsesTestRepo struct {
	service.CharityRepository
	groups     []service.CharityGroup
	bindings   map[int64]*service.CharityAccountKeyBinding
	quotaReads int
}

const charityTestOwnerID int64 = 73

func (*charityResponsesTestRepo) GetSettings(context.Context) (*service.CharityPoolSettings, error) {
	owner := charityTestOwnerID
	return &service.CharityPoolSettings{Enabled: true, DailyBudgetUSD: 100, SystemUserID: &owner}, nil
}

func (r *charityResponsesTestRepo) ListGroups(context.Context) ([]service.CharityGroup, error) {
	return r.groups, nil
}

func (r *charityResponsesTestRepo) GetAccountKeyBindingByAPIKeyID(_ context.Context, id int64) (*service.CharityAccountKeyBinding, error) {
	return r.bindings[id], nil
}

func charityTestKey(id, groupID int64, key string) (*service.APIKey, *service.CharityAccountKeyBinding) {
	return &service.APIKey{ID: id, Key: key, GroupID: &groupID, UserID: charityTestOwnerID, Status: service.StatusAPIKeyActive},
		&service.CharityAccountKeyBinding{
			CharityAccountKey: service.CharityAccountKey{APIKeyID: id, GroupID: groupID, CharityAccountID: 5},
			Account:           service.CharityAccount{ID: 5, Status: service.StatusActive},
		}
}

func (r *charityResponsesTestRepo) GetDailyGroupUsage(context.Context, string) ([]service.CharityGroupDailyUsage, error) {
	r.quotaReads++
	return nil, nil
}

func TestCharityResponsesAdmission(t *testing.T) {
	gptKey, gptBinding := charityTestKey(1, 20, "sk-free-test-gpt")
	chatKey, chatBinding := charityTestKey(2, 21, "sk-free-test-chat")
	regularKey := &service.APIKey{ID: 3, Key: "regular-test-key"}
	repo := &charityResponsesTestRepo{
		groups: []service.CharityGroup{
			{ID: 10, GroupID: 20, Enabled: true, ResponsesOnly: true, GroupStatus: service.StatusActive},
			{ID: 11, GroupID: 21, Enabled: true, GroupStatus: service.StatusActive},
		},
		bindings: map[int64]*service.CharityAccountKeyBinding{1: gptBinding, 2: chatBinding},
	}
	previous := getCharityAdmissionService()
	SetCharityAdmissionService(service.NewCharityService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil))
	t.Cleanup(func() { SetCharityAdmissionService(previous) })

	const simple = `{"model":"gpt-test","input":"hello"}`
	const chat = `{"model":"legacy","messages":[{"role":"user","content":"hi"}]}`
	atLimit := fmt.Sprintf(`{"model":"gpt-test","input":%q}`, strings.Repeat(" x", service.CharityResponsesInputTokenLimit))
	overLimit := fmt.Sprintf(`{"model":"gpt-test","input":%q}`, strings.Repeat(" x", service.CharityResponsesInputTokenLimit+1))
	compact := fmt.Sprintf(`{"model":"gpt-test","stream":true,"store":false,"input":[{"role":"user","content":%q},{"type":"compaction_trigger"}]}`, strings.Repeat(" x", 240_000))
	const continued = `{"model":"gpt-test","previous_response_id":"resp_existing","input":"continue"}`
	cases := []struct {
		name, method, path, body string
		key                      *service.APIKey
		wantError                string
		quotaReads               int
	}{
		{"chat rejected", http.MethodPost, "/v1/chat/completions", chat, gptKey, "accepts Responses requests only", 0},
		{"root chat rejected", http.MethodPost, "/chat/completions", chat, gptKey, "accepts Responses requests only", 0},
		{"messages rejected", http.MethodPost, "/v1/messages", chat, gptKey, "accepts Responses requests only", 0},
		{"wrong inference endpoint rejected", http.MethodPost, "/v1/embeddings", simple, gptKey, "accepts Responses requests only", 0},
		{"non-JSON rejected", http.MethodPost, "/v1/responses", `not json`, gptKey, "UTF-8 JSON object", 0},
		{"missing model rejected", http.MethodPost, "/v1/responses", `{"input":"hi"}`, gptKey, "model must be", 0},
		{"missing input rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":[ ]}`, gptKey, "Provide input", 0},
		{"chat body rejected", http.MethodPost, "/v1/responses", chat, gptKey, `belongs to Chat Completions`, 0},
		{"chat tool definition rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":"hi","tools":[{"type":"function","function":{"name":"clock"}}]}`, gptKey, "put name, description and parameters directly", 0},
		{"invalid stream rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":"hi","stream":"true"}`, gptKey, "stream must be a boolean", 0},
		{"invalid token limit rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":"hi","max_output_tokens":"1000"}`, gptKey, "max_output_tokens must be a positive integer", 0},
		{"responses passes", http.MethodPost, "/v1/responses", simple, gptKey, "", 1},
		{"root responses passes", http.MethodPost, "/responses", simple, gptKey, "", 1},
		{"codex responses passes", http.MethodPost, "/backend-api/codex/responses", `{"model":"gpt-test","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}],"tools":[{"type":"function","name":"clock","parameters":{"type":"object"}}]}`, gptKey, "", 1},
		{"tool output passes", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":[{"type":"function_call","name":"clock","call_id":"call_1","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"done"}]}`, gptKey, "", 1},
		{"272000 input tokens pass", http.MethodPost, "/v1/responses", atLimit, gptKey, "", 1},
		{"272001 input tokens rejected before quota", http.MethodPost, "/v1/responses", overLimit, gptKey, "请压缩对话历史后重试，或开启新会话", 0},
		{"root responses also limited", http.MethodPost, "/responses", overLimit, gptKey, "请压缩对话历史后重试，或开启新会话", 0},
		{"codex responses also limited", http.MethodPost, "/backend-api/codex/responses", overLimit, gptKey, "请压缩对话历史后重试，或开启新会话", 0},
		{"native compact passes intact", http.MethodPost, "/v1/responses", compact, gptKey, "", 1},
		{"encrypted compaction replay passes intact", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":[{"type":"compaction","encrypted_content":"opaque-compact-state"},{"role":"user","content":"continue"}]}`, gptKey, "", 1},
		{"null context fields pass", http.MethodPost, "/v1/responses", `{"model":"gpt-test","previous_response_id":null,"conversation":null,"prompt":null,"input":"continue"}`, gptKey, "", 1},
		{"previous response reference rejected", http.MethodPost, "/v1/responses", continued, gptKey, "previous_response_id", 0},
		{"conversation ID rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","conversation":"conv_1","input":"continue"}`, gptKey, "conversation", 0},
		{"conversation object rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","conversation":{"id":"conv_1"},"input":"continue"}`, gptKey, "conversation", 0},
		{"prompt object rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","prompt":{"id":"pmpt_1"},"input":"continue"}`, gptKey, "prompt", 0},
		{"legacy prompt string rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","prompt":"legacy","input":"continue"}`, gptKey, "prompt", 0},
		{"item reference rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":[{"type":"item_reference","id":"msg_1"}]}`, gptKey, "item_reference", 0},
		{"duplicate context field still rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","previous_response_id":null,"previous_response_id":"resp_1","input":"continue"}`, gptKey, "previous_response_id", 0},
		{"item reference in duplicate input still rejected", http.MethodPost, "/v1/responses", `{"model":"gpt-test","input":"continue","input":[{"type":"item_reference","id":"msg_1"}]}`, gptKey, "item_reference", 0},
		{"model discovery passes", http.MethodGet, "/v1/models", "", gptKey, "", 0},
		{"other charity group passes", http.MethodPost, "/v1/chat/completions", chat, chatKey, "", 1},
		{"other charity group does not have this cap", http.MethodPost, "/v1/responses", overLimit, chatKey, "", 1},
		{"other charity group accepts stateful continuation", http.MethodPost, "/v1/responses", continued, chatKey, "", 1},
		{"regular key passes", http.MethodPost, "/v1/chat/completions", chat, regularKey, "", 0},
		{"regular key accepts stateful continuation", http.MethodPost, "/v1/responses", continued, regularKey, "", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := repo.quotaReads
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.key != regularKey {
				c.Request.Host = service.CharityDefaultHost
				c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxkey.CharityHost, true))
			}
			res, aborted := checkCharityAPIKeyAdmission(c, tc.key, nil, false, false)
			require.Equal(t, tc.quotaReads, repo.quotaReads-before)
			if tc.wantError != "" {
				require.True(t, aborted)
				require.Nil(t, res)
				require.Equal(t, http.StatusBadRequest, w.Code)
				require.Contains(t, w.Body.String(), tc.wantError)
				switch tc.wantError {
				case "previous_response_id", "conversation", "prompt", "item_reference":
					require.Contains(t, w.Body.String(), "请在 input 中直接发送相关消息或压缩结果")
				}
				if tc.body != overLimit {
					require.Contains(t, w.Body.String(), "POST /v1/responses")
					require.Contains(t, w.Body.String(), "docs?page=responses")
				}
				return
			}
			require.False(t, aborted)
			if tc.key != regularKey {
				require.True(t, res.IsCharity)
				defer res.Release()
			}
			body, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			require.Equal(t, tc.body, string(body))
		})
	}
}
