package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	openAIVideoAgenticToolName       = "__sub2_video_read"
	openAIVideoAgenticMaxFrameBytes  = 16 << 20
	openAIVideoAgenticMaxToolCalls   = openaivideo.AgenticMaxToolCalls
	openAIVideoAgenticMaxTotalMedia  = openaivideo.AgenticMaxTotalMediaBytes
	openAIVideoAgenticDurationThresh = openaivideo.DefaultAgenticVideoDurationThresholdSec
)

var openAIVideoAgenticMaxBodyBytes int64 = 24 << 20

var agenticVideoToolDefinition = map[string]any{
	"type":        "function",
	"name":        openAIVideoAgenticToolName,
	"description": "Inspect a time segment [start_seconds, end_seconds) of the attached video using sandboxed frame and/or audio extraction. At most 12 frames per call, at most 4 calls total.",
	"parameters": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"start_seconds": map[string]any{
				"type":        "number",
				"description": "Segment start timestamp in seconds (>= 0)",
			},
			"end_seconds": map[string]any{
				"type":        "number",
				"description": "Segment end timestamp in seconds (> start_seconds and <= video duration)",
			},
			"fps": map[string]any{
				"type":        "number",
				"description": "Optional sampling rate in frames per second (clamped to <=12 frames per call)",
			},
			"modalities": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "string",
					"enum": []string{"frames", "audio"},
				},
				"description": "Modalities to extract: [\"frames\"] or [\"frames\", \"audio\"]",
			},
		},
		"required":             []string{"start_seconds", "end_seconds"},
		"additionalProperties": false,
	},
}

// OpenAIVideoAgenticSegmentExtractor abstracts segment extraction for a prepared
// video session so both real sandboxed FFmpeg jobs and unit-test stubs share
// identical multi-turn orchestration logic.
type OpenAIVideoAgenticSegmentExtractor interface {
	Probe() openaivideo.VideoProbeInfo
	Filename() string
	FileID() string
	ExtractSegment(ctx context.Context, startSec, endSec, fps float64, wantFrames, wantAudio bool) (*openaivideo.ExtractedVideoSegment, error)
	Close() error
}

// OpenAIVideoAgenticSession holds an already-validated staged video prepared for
// multi-turn Agentic FFmpeg inspection along with its rewritten Round-0 body.
type OpenAIVideoAgenticSession struct {
	Extractor       OpenAIVideoAgenticSegmentExtractor
	InitialBody     []byte
	OriginalRaw     []byte
	HasAudio        bool
	AudioDisabled   bool
	AudioOmitNotice string
}

// DowngradeToFramesOnly rewrites a prepared agentic video session to omit audio
// before Round 0 begins (used when all accounts in the group already reject
// audio_video before Round 0 executes).
func (s *OpenAIVideoAgenticSession) DowngradeToFramesOnly(notice string) error {
	if s == nil || s.Extractor == nil {
		return errors.New("invalid agentic video bridge session")
	}
	notice = resolveVideoBridgeAudioNotice(notice)
	s.AudioDisabled = true
	s.AudioOmitNotice = notice
	s.HasAudio = false
	if len(s.OriginalRaw) > 0 {
		rec := &videoFileRecord{
			FileID:   s.Extractor.FileID(),
			Filename: s.Extractor.Filename(),
		}
		rewritten, err := PrepareAgenticVideoInitialRequestWithOptions(
			s.OriginalRaw,
			rec,
			s.Extractor.Probe(),
			OpenAIVideoLocalRouteOptions{OmitAudio: true, AudioOmitNotice: notice},
		)
		if err != nil {
			return err
		}
		s.InitialBody = rewritten
	}
	return nil
}

// Close releases the underlying prepared job directory and temp-dir quota.
func (s *OpenAIVideoAgenticSession) Close() error {
	if s == nil || s.Extractor == nil {
		return nil
	}
	return s.Extractor.Close()
}

type preparedJobSegmentExtractor struct {
	job      *openaivideo.PreparedVideoJob
	fileID   string
	filename string
}

func (p *preparedJobSegmentExtractor) Probe() openaivideo.VideoProbeInfo {
	if p == nil || p.job == nil {
		return openaivideo.VideoProbeInfo{}
	}
	return p.job.Probe()
}

func (p *preparedJobSegmentExtractor) Filename() string {
	if p == nil {
		return ""
	}
	return p.filename
}

func (p *preparedJobSegmentExtractor) FileID() string {
	if p == nil {
		return ""
	}
	return p.fileID
}

// OpenAIVideoAgenticBudgetExtractor is an optional extension implemented by
// prepared FFmpeg jobs to enforce remaining raw-media budgets during disk reads.
type OpenAIVideoAgenticBudgetExtractor interface {
	ExtractSegmentWithBudget(ctx context.Context, startSec, endSec, fps float64, wantFrames, wantAudio bool, maxMediaBytes int64) (*openaivideo.ExtractedVideoSegment, error)
}

func (p *preparedJobSegmentExtractor) ExtractSegment(
	ctx context.Context,
	startSec, endSec, fps float64,
	wantFrames, wantAudio bool,
) (*openaivideo.ExtractedVideoSegment, error) {
	if p == nil || p.job == nil {
		return nil, openaivideo.ErrVideoBridgeUnavailable
	}
	return p.job.ExtractSegment(ctx, startSec, endSec, fps, wantFrames, wantAudio)
}

func (p *preparedJobSegmentExtractor) ExtractSegmentWithBudget(
	ctx context.Context,
	startSec, endSec, fps float64,
	wantFrames, wantAudio bool,
	maxMediaBytes int64,
) (*openaivideo.ExtractedVideoSegment, error) {
	if p == nil || p.job == nil {
		return nil, openaivideo.ErrVideoBridgeUnavailable
	}
	return p.job.ExtractSegmentWithBudget(ctx, startSec, endSec, fps, wantFrames, wantAudio, maxMediaBytes)
}

func (p *preparedJobSegmentExtractor) Close() error {
	if p == nil || p.job == nil {
		return nil
	}
	return p.job.Close()
}
func PrepareAgenticVideoInitialRequest(body []byte, rec *videoFileRecord, probe openaivideo.VideoProbeInfo) ([]byte, error) {
	return PrepareAgenticVideoInitialRequestWithOptions(body, rec, probe, OpenAIVideoLocalRouteOptions{})
}

// PrepareAgenticVideoInitialRequestWithOptions mirrors
// PrepareAgenticVideoInitialRequest while honoring audio omission options.
func PrepareAgenticVideoInitialRequestWithOptions(body []byte, rec *videoFileRecord, probe openaivideo.VideoProbeInfo, opts OpenAIVideoLocalRouteOptions) ([]byte, error) {
	if rec == nil || rec.FileID == "" {
		return nil, &VideoRoutingError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_request_error",
			Message: "Missing gateway-staged video record",
		}
	}
	normalizedBody, err := normalizeVideoBridgeJSONBody(body)
	if err != nil {
		return nil, &VideoRoutingError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_request_error",
			Message: "Invalid JSON request body",
			Cause:   err,
		}
	}
	root := gjson.ParseBytes(normalizedBody)
	if !root.IsObject() {
		return nil, &VideoRoutingError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_request_error",
			Message: "Request body must be a JSON object",
		}
	}
	inputRes := root.Get("input")
	if !inputRes.Exists() || !inputRes.IsArray() {
		return nil, &VideoRoutingError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_request_error",
			Message: `Staged video files require an input_video_reference item with execution "server"`,
			Cause:   openaivideo.ErrUnsupported,
		}
	}

	recordsByID := map[string]*videoFileRecord{rec.FileID: rec}
	metaPart := buildAgenticVideoMetadataPartWithOptions(rec, probe, opts)
	metaPartBytes, err := json.Marshal(metaPart)
	if err != nil {
		return nil, &VideoRoutingError{
			Status:  http.StatusInternalServerError,
			Code:    "server_error",
			Message: "Failed to serialize video metadata prompt",
			Cause:   err,
		}
	}

	var (
		newInputItems []json.RawMessage
		replacedRefs  int
		rewriteErr    error
	)

	inputRes.ForEach(func(_, item gjson.Result) bool {
		if rewriteErr != nil {
			return false
		}
		if !item.IsObject() {
			newInputItems = append(newInputItems, json.RawMessage(item.Raw))
			return true
		}
		if _, matched := matchStagedServerVideoReference(item, recordsByID); matched {
			msgBytes, marshalErr := json.Marshal(map[string]any{
				"type":    "message",
				"role":    "user",
				"content": []map[string]any{metaPart},
			})
			if marshalErr != nil {
				rewriteErr = &VideoRoutingError{
					Status:  http.StatusInternalServerError,
					Code:    "server_error",
					Message: "Failed to serialize video metadata message",
					Cause:   marshalErr,
				}
				return false
			}
			newInputItems = append(newInputItems, json.RawMessage(msgBytes))
			replacedRefs++
			return true
		}

		content := item.Get("content")
		if content.Exists() && content.IsArray() {
			var (
				newParts     []json.RawMessage
				itemModified bool
			)
			content.ForEach(func(_, part gjson.Result) bool {
				if _, matched := matchStagedServerVideoReference(part, recordsByID); matched {
					newParts = append(newParts, json.RawMessage(metaPartBytes))
					itemModified = true
					replacedRefs++
					return true
				}
				newParts = append(newParts, json.RawMessage(part.Raw))
				return true
			})
			if itemModified {
				contentJSON, marshalErr := json.Marshal(newParts)
				if marshalErr != nil {
					rewriteErr = &VideoRoutingError{
						Status:  http.StatusInternalServerError,
						Code:    "server_error",
						Message: "Failed to serialize rewritten message content",
						Cause:   marshalErr,
					}
					return false
				}
				updatedItem, setErr := sjson.SetRawBytes([]byte(item.Raw), "content", contentJSON)
				if setErr != nil {
					rewriteErr = &VideoRoutingError{
						Status:  http.StatusInternalServerError,
						Code:    "server_error",
						Message: "Failed to rewrite input item",
						Cause:   setErr,
					}
					return false
				}
				newInputItems = append(newInputItems, json.RawMessage(updatedItem))
				return true
			}
		}

		newInputItems = append(newInputItems, json.RawMessage(item.Raw))
		return true
	})

	if rewriteErr != nil {
		return nil, rewriteErr
	}
	if replacedRefs == 0 {
		return nil, &VideoRoutingError{
			Status:  http.StatusBadRequest,
			Code:    "invalid_request_error",
			Message: `Staged video files can only be referenced via input_video_reference with execution "server"`,
			Cause:   openaivideo.ErrUnsupported,
		}
	}

	inputJSON, err := json.Marshal(newInputItems)
	if err != nil {
		return nil, err
	}
	outBody, err := sjson.SetRawBytes(normalizedBody, "input", inputJSON)
	if err != nil {
		return nil, err
	}

	outBody, err = replaceServerVideoReadWithAgenticToolWithOptions(outBody, opts)
	if err != nil {
		return nil, err
	}

	outBody, err = ensureBodyIncludesEncryptedReasoning(outBody)
	if err != nil {
		return nil, err
	}

	// Enforce store=false on all internal agentic bridge turns (aligning with
	// openaivideo/turn_loop.go and encrypted_content history replay) so intermediate
	// planning rounds containing internal __sub2_video_read calls are never persisted
	// upstream and subsequent previous_response_id lookups cannot land on a partial turn.
	outBody, err = sjson.SetBytes(outBody, "store", false)
	if err != nil {
		return nil, err
	}

	return outBody, nil
}

func buildAgenticVideoMetadataPartWithOptions(rec *videoFileRecord, probe openaivideo.VideoProbeInfo, opts OpenAIVideoLocalRouteOptions) map[string]any {
	safeName := "video.mp4"
	if rec != nil {
		if cleaned := rec.Filename; cleaned != "" && cleaned != "file" {
			safeName = cleaned
		}
	}
	audioStatus := "none"
	if probe.HasAudio {
		if opts.OmitAudio {
			audioStatus = fmt.Sprintf("omitted (%s)", resolveVideoBridgeAudioNotice(opts.AudioOmitNotice))
		} else {
			audioStatus = fmt.Sprintf("present (codec=%s, duration=%.1fs)", probe.AudioCodec, probe.AudioDurationSec)
		}
	}
	text := fmt.Sprintf(
		"[Attached video metadata] filename=%s, duration=%.2fs, resolution=%dx%d, fps=%.2f, video_codec=%s, audio=%s. "+
			"Use the `%s` function tool to inspect specific [start_seconds, end_seconds) segments (up to %d frames per call, at most %d calls total, 16 MiB cumulative media budget) before answering.",
		safeName,
		probe.DurationSec,
		probe.Width,
		probe.Height,
		probe.AvgFPS,
		probe.VideoCodec,
		audioStatus,
		openAIVideoAgenticToolName,
		openaivideo.AgenticMaxSegmentFrames,
		openAIVideoAgenticMaxToolCalls,
	)
	return map[string]any{
		"type": "input_text",
		"text": text,
	}
}

func replaceServerVideoReadWithAgenticToolWithOptions(body []byte, opts OpenAIVideoLocalRouteOptions) ([]byte, error) {
	out := body
	root := gjson.ParseBytes(out)

	toolDef := agenticVideoToolDefinition
	if opts.OmitAudio {
		notice := resolveVideoBridgeAudioNotice(opts.AudioOmitNotice)
		toolDef = map[string]any{
			"type":        "function",
			"name":        openAIVideoAgenticToolName,
			"description": fmt.Sprintf("Inspect a time segment [start_seconds, end_seconds) of the attached video using sandboxed frames-only extraction (%s). At most 12 frames per call, at most 4 calls total.", notice),
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"start_seconds": map[string]any{
						"type":        "number",
						"description": "Segment start timestamp in seconds (>= 0)",
					},
					"end_seconds": map[string]any{
						"type":        "number",
						"description": "Segment end timestamp in seconds (> start_seconds and <= video duration)",
					},
					"fps": map[string]any{
						"type":        "number",
						"description": "Optional sampling rate in frames per second (clamped to <=12 frames per call)",
					},
					"modalities": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "string",
							"enum": []string{"frames"},
						},
						"description": "Modalities to extract: [\"frames\"] (frames-only)",
					},
				},
				"required":             []string{"start_seconds", "end_seconds"},
				"additionalProperties": false,
			},
		}
	}
	toolBytes, err := json.Marshal(toolDef)
	if err != nil {
		return nil, err
	}

	kept := make([]json.RawMessage, 0)
	inserted := false
	toolsRes := root.Get("tools")
	if toolsRes.Exists() && toolsRes.IsArray() {
		toolsRes.ForEach(func(_, tool gjson.Result) bool {
			if isStrippableServerVideoReadTool(tool) {
				if !inserted {
					kept = append(kept, json.RawMessage(toolBytes))
					inserted = true
				}
				return true
			}
			// Avoid duplicating our internal tool name if somehow passed in.
			if tool.Get("type").String() == "function" && tool.Get("name").String() == openAIVideoAgenticToolName {
				if !inserted {
					kept = append(kept, json.RawMessage(toolBytes))
					inserted = true
				}
				return true
			}
			kept = append(kept, json.RawMessage(tool.Raw))
			return true
		})
	}
	if !inserted {
		kept = append(kept, json.RawMessage(toolBytes))
	}

	rawTools, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	out, err = sjson.SetRawBytes(out, "tools", rawTools)
	if err != nil {
		return nil, err
	}

	toolChoice := gjson.GetBytes(out, "tool_choice")
	if toolChoice.IsObject() {
		choiceType := strings.ToLower(strings.TrimSpace(toolChoice.Get("type").String()))
		switch choiceType {
		case "video_read":
			out, err = sjson.SetBytes(out, "tool_choice", map[string]string{
				"type": "function",
				"name": openAIVideoAgenticToolName,
			})
			if err != nil {
				return nil, err
			}
		case "allowed_tools":
			allowed := toolChoice.Get("tools")
			if allowed.Exists() && allowed.IsArray() {
				rewritten := make([]json.RawMessage, 0)
				replacedAllowed := false
				allowed.ForEach(func(_, item gjson.Result) bool {
					if strings.ToLower(strings.TrimSpace(item.Get("type").String())) == "video_read" {
						if !replacedAllowed {
							fnRef, _ := json.Marshal(map[string]string{"type": "function", "name": openAIVideoAgenticToolName})
							rewritten = append(rewritten, json.RawMessage(fnRef))
							replacedAllowed = true
						}
						return true
					}
					rewritten = append(rewritten, json.RawMessage(item.Raw))
					return true
				})
				if replacedAllowed {
					rawAllowed, mErr := json.Marshal(rewritten)
					if mErr != nil {
						return nil, mErr
					}
					out, err = sjson.SetRawBytes(out, "tool_choice.tools", rawAllowed)
					if err != nil {
						return nil, err
					}
				}
			}
		}
	}

	return out, nil
}

func removeAgenticVideoTool(body []byte) ([]byte, error) {
	out := body
	root := gjson.ParseBytes(out)

	remaining := make([]json.RawMessage, 0)
	if toolsRes := root.Get("tools"); toolsRes.Exists() && toolsRes.IsArray() {
		toolsRes.ForEach(func(_, tool gjson.Result) bool {
			if tool.Get("type").String() == "function" && tool.Get("name").String() == openAIVideoAgenticToolName {
				return true
			}
			remaining = append(remaining, json.RawMessage(tool.Raw))
			return true
		})
	}

	var err error
	if len(remaining) == 0 {
		out, err = sjson.DeleteBytes(out, "tools")
		if err != nil {
			return nil, err
		}
		out, err = sjson.DeleteBytes(out, "parallel_tool_calls")
		if err != nil {
			return nil, err
		}
	} else {
		rawTools, mErr := json.Marshal(remaining)
		if mErr != nil {
			return nil, mErr
		}
		out, err = sjson.SetRawBytes(out, "tools", rawTools)
		if err != nil {
			return nil, err
		}
	}

	choice := gjson.GetBytes(out, "tool_choice")
	if choice.Exists() && choice.Type != gjson.Null {
		switch {
		case choice.Type == gjson.String:
			cStr := strings.ToLower(strings.TrimSpace(choice.String()))
			if len(remaining) == 0 && (cStr == "required" || cStr == "auto" || cStr == "none") {
				out, err = sjson.DeleteBytes(out, "tool_choice")
			} else if cStr == "required" {
				out, err = sjson.SetBytes(out, "tool_choice", "auto")
			}
		case choice.IsObject():
			choiceType := strings.ToLower(strings.TrimSpace(choice.Get("type").String()))
			if choice.Get("name").String() == openAIVideoAgenticToolName {
				if len(remaining) == 0 {
					out, err = sjson.DeleteBytes(out, "tool_choice")
				} else {
					out, err = sjson.SetBytes(out, "tool_choice", "auto")
				}
			} else if choiceType == "allowed_tools" {
				if allowed := choice.Get("tools"); allowed.Exists() && allowed.IsArray() {
					filtered := make([]json.RawMessage, 0)
					removed := false
					allowed.ForEach(func(_, item gjson.Result) bool {
						if item.Get("type").String() == "function" && item.Get("name").String() == openAIVideoAgenticToolName {
							removed = true
							return true
						}
						filtered = append(filtered, json.RawMessage(item.Raw))
						return true
					})
					if removed {
						if len(filtered) == 0 {
							if len(remaining) == 0 {
								out, err = sjson.DeleteBytes(out, "tool_choice")
							} else {
								out, err = sjson.SetBytes(out, "tool_choice", "auto")
							}
						} else {
							rawAllowed, mErr := json.Marshal(filtered)
							if mErr != nil {
								return nil, mErr
							}
							out, err = sjson.SetRawBytes(out, "tool_choice.tools", rawAllowed)
						}
					}
				}
			}
		}
		if err != nil {
			return nil, err
		}
	}

	return out, nil
}

func ensureBodyIncludesEncryptedReasoning(body []byte) ([]byte, error) {
	const encrypted = "reasoning.encrypted_content"
	inc := gjson.GetBytes(body, "include")
	if inc.Exists() && inc.IsArray() {
		found := false
		inc.ForEach(func(_, v gjson.Result) bool {
			if v.Type == gjson.String && v.String() == encrypted {
				found = true
				return false
			}
			return true
		})
		if found {
			return body, nil
		}
		return sjson.SetBytes(body, "include.-1", encrypted)
	}
	return sjson.SetBytes(body, "include", []string{encrypted})
}

type agenticVideoToolCall struct {
	itemID       string
	callID       string
	vrcID        string
	arguments    string
	index        int
	status       string
	startSec     float64
	endSec       float64
	fps          float64
	modalities   []string
	hasParsedArg bool
}

type agenticVideoLoopState struct {
	c                      *gin.Context
	stream                 bool
	started                time.Time
	responseID             string
	model                  string
	originalToolsRaw       string
	sequence               int
	outputs                []json.RawMessage
	usageMap               map[string]any
	header                 http.Header
	result                 *OpenAIForwardResult
	turnUsages             []OpenAIUsage
	aggregateUsage         OpenAIUsage
	firstTokenMs           *int
	callIDs                map[string]struct{}
	toolCallsExecuted      int
	totalMediaBytes        int64
	totalAudioMediaBytes   int64
	totalMediaFloor        int
	totalAudioMediaFloor   int
	currentRoundMediaFloor int
	currentTurnInputTokens int
	audioDropped           bool
	audioNotice            string
	audioFallbackRetried   bool
	anyAudioDelivered      bool
	createdEmitted         bool
	inProgressEmitted      bool
	clientDisconnected     bool
}

type agenticVideoRoundWriter struct {
	gin.ResponseWriter
	state           *agenticVideoLoopState
	header          http.Header
	status          int
	size            int
	buffer          []byte
	err             error
	response        []byte
	terminal        string
	lastSSEErrorRaw []byte
	indices         map[int]int
	calls           []*agenticVideoToolCall
	owned           map[string]*agenticVideoToolCall
	ownedIndices    map[int]*agenticVideoToolCall
	canonicalIDs    map[int]string
	done            bool
}

// ForwardAgenticFFmpegVideoBridge executes the multi-turn Agentic FFmpeg video
// bridge on the selected OpenAI account (supporting both streaming SSE and
// non-streaming JSON responses):
//   - Preserves Round-0 account failover while no semantic output has been sent
//   - Intercepts internal __sub2_video_read tool calls, executes sandboxed
//     ExtractSegment (<=12 frames <=768px JPEG, <=4 MiB 16kHz 32kbps MP3)
//   - Enforces <=4 tool calls (<=5 inference turns) and <=16 MiB cumulative media
//   - Replays short JSON function_call_output + adjacent role:"user" media parts
//     plus reasoning items carrying encrypted_content
//   - Remaps output_index & sequence_number seamlessly across turns
//   - Records every turn in OpenAIForwardResult.TurnUsages for accurate per-turn
//     tiered billing. On interruption HK retains
//     completed turns + MediaInputTokenFloor on client disconnects.
func (s *OpenAIGatewayService) ForwardAgenticFFmpegVideoBridge(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	session *OpenAIVideoAgenticSession,
	initialBody []byte,
) (*OpenAIForwardResult, error) {
	return s.runAgenticFFmpegVideoBridgeForAccount(ctx, c, account, session, initialBody, func(roundCtx context.Context, roundC *gin.Context, roundBody []byte) (*OpenAIForwardResult, error) {
		return s.Forward(roundCtx, roundC, account, roundBody)
	})
}

func (s *OpenAIGatewayService) runAgenticFFmpegVideoBridge(
	ctx context.Context,
	c *gin.Context,
	session *OpenAIVideoAgenticSession,
	initialBody []byte,
	roundForward func(ctx context.Context, roundC *gin.Context, roundBody []byte) (*OpenAIForwardResult, error),
) (*OpenAIForwardResult, error) {
	return s.runAgenticFFmpegVideoBridgeForAccount(ctx, c, nil, session, initialBody, roundForward)
}

func (s *OpenAIGatewayService) runAgenticFFmpegVideoBridgeForAccount(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	session *OpenAIVideoAgenticSession,
	initialBody []byte,
	roundForward func(ctx context.Context, roundC *gin.Context, roundBody []byte) (*OpenAIForwardResult, error),
) (*OpenAIForwardResult, error) {
	if session == nil || session.Extractor == nil || len(initialBody) == 0 || roundForward == nil {
		return nil, errors.New("invalid agentic video bridge session")
	}

	origToolsRaw := ""
	if len(session.OriginalRaw) > 0 {
		if t := gjson.GetBytes(session.OriginalRaw, "tools"); t.Exists() && t.IsArray() {
			origToolsRaw = t.Raw
		}
	}

	state := &agenticVideoLoopState{
		c:                c,
		stream:           gjson.GetBytes(initialBody, "stream").Bool(),
		model:            strings.TrimSpace(gjson.GetBytes(initialBody, "model").String()),
		originalToolsRaw: origToolsRaw,
		started:          time.Now(),
		header:           make(http.Header),
		callIDs:          make(map[string]struct{}),
	}

	initialHasDirectAudio := ExtractOpenAISIWCRequiredCapabilities(initialBody)&OpenAISIWCCapabilityAudio != 0
	stripAudioCapabilityFromGin := func() {
		if initialHasDirectAudio {
			return
		}
		if c != nil && c.Request != nil {
			c.Request = c.Request.WithContext(WithoutOpenAISIWCCapabilityMask(c.Request.Context(), OpenAISIWCCapabilityAudio))
		}
	}
	switch {
	case session.AudioDisabled:
		state.audioDropped = true
		state.audioNotice = resolveVideoBridgeAudioNotice(session.AudioOmitNotice)
		stripAudioCapabilityFromGin()
	case s.VideoBridgeDisableAudio():
		state.audioDropped = true
		state.audioNotice = VideoBridgeAudioDisabledNotice
		stripAudioCapabilityFromGin()
	case s.VideoBridgeDropAudioOnUnsupported() && s.AccountHasAudioVideoUnsupported(ctx, account):
		state.audioDropped = true
		state.audioNotice = VideoBridgeAudioFallbackNotice
		stripAudioCapabilityFromGin()
	}

	writtenAtEntry := OpenAICompactKeepaliveAdjustedWrittenSize(c)
	clientContextErr := func() error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		return c.Request.Context().Err()
	}

	fail := func(cause error) (*OpenAIForwardResult, error) {
		balanceAbort := errors.Is(cause, ErrBalanceWithholdingFailed)
		if c.Request.Context().Err() != nil {
			state.clientDisconnected = true
		}

		// Preserve Round-0 account failover before any tool ran or any semantic bytes left.
		if cause != nil && !state.clientDisconnected && !balanceAbort && state.toolCallsExecuted == 0 && state.sequence == 0 &&
			OpenAICompactKeepaliveAdjustedWrittenSize(c) == writtenAtEntry {
			var failover *UpstreamFailoverError
			if errors.As(cause, &failover) {
				return nil, cause
			}
		}
		// Balance-hold abort must NEVER waive completed turns or delivered output,
		// and must let the handler surface 429 insufficient_quota cleanly.
		if balanceAbort {
			state.ensureCurrentTurnMediaFloor()
			return state.finishResult(), cause
		}

		if cause != nil && !state.clientDisconnected {
			status := c.GetInt(OpsUpstreamStatusCodeKey)
			if status <= 0 {
				status = http.StatusBadGateway
			}
			setOpsUpstreamError(c, status, "Agentic video bridge failed", truncateString(sanitizeUpstreamErrorMessage(cause.Error()), 512))
		}
		if state.stream && c != nil && c.Writer != nil && c.Writer.Written() && !IsResponseCommitted(c) &&
			strings.Contains(c.Writer.Header().Get("Content-Type"), "text/event-stream") &&
			!state.clientDisconnected && (state.result == nil || !state.result.ClientDisconnect) {
			_ = state.writeFailure()
		}
		if state.clientDisconnected {
			state.ensureCurrentTurnMediaFloor()
		}
		return state.finishResult(), cause
	}

	probe := session.Extractor.Probe()
	request := append([]byte(nil), initialBody...)
	roundHasBridgedAudio := false

	for round := 0; round <= openAIVideoAgenticMaxToolCalls; round++ {
		if err := clientContextErr(); err != nil {
			return fail(err)
		}
		state.currentTurnInputTokens = 0
		state.currentRoundMediaFloor = 0
		seqBefore := state.sequence
		outputsBefore := len(state.outputs)

		shadow := c.Copy()
		writer := &agenticVideoRoundWriter{
			ResponseWriter: c.Writer,
			state:          state,
			header:         make(http.Header),
			status:         http.StatusOK,
			size:           -1,
			indices:        make(map[int]int),
			owned:          make(map[string]*agenticVideoToolCall),
		}
		roundCtx := ctx
		if roundHasBridgedAudio || ExtractOpenAISIWCRequiredCapabilities(request)&OpenAISIWCCapabilityAudio != 0 {
			roundCtx = WithOpenAISIWCRequiredCapabilityMask(roundCtx, OpenAISIWCCapabilityAudio)
		} else {
			roundCtx = WithoutOpenAISIWCCapabilityMask(roundCtx, OpenAISIWCCapabilityAudio)
		}
		if state.totalMediaFloor > 0 {
			roundCtx = WithReplacedMediaInputTokenFloor(roundCtx, state.totalMediaFloor)
			state.currentRoundMediaFloor = state.totalMediaFloor
		} else {
			roundCtx = WithReplacedMediaInputTokenFloor(roundCtx, 0)
		}
		shadow.Request = c.Request.Clone(roundCtx)
		shadow.Writer = writer

		roundRes, forwardErr := roundForward(roundCtx, shadow, request)
		writer.finish()

		for key, value := range shadow.Keys {
			if strings.HasPrefix(key, "ops_") {
				c.Set(key, value)
			}
		}

		// Distinguish genuine client disconnect from local writer protocol errors
		// (e.g. malformed upstream SSE causing Forward to tag ClientDisconnect=true).
		confirmedClientDisconnect := state.clientDisconnected || c.Request.Context().Err() != nil
		if confirmedClientDisconnect {
			state.clientDisconnected = true
		} else if roundRes != nil && roundRes.ClientDisconnect {
			partial := *roundRes
			partial.ClientDisconnect = false
			roundRes = &partial
		}

		// Mid-loop automatic frames-only fallback (at most once per session):
		// if this round carried bridged input_audio, zero new downstream events
		// were emitted during this round, and upstream explicitly rejected audio
		// input as unsupported, remember AudioVideo unsupported on account,
		// strip bridged input_audio + refund audio media floor, and retry this
		// round once with frames only.
		if roundHasBridgedAudio && (roundRes == nil || !openAIUsageHasBillableTokens(roundRes.Usage)) &&
			!state.audioFallbackRetried &&
			s.VideoBridgeDropAudioOnUnsupported() &&
			!confirmedClientDisconnect &&
			!errors.Is(forwardErr, ErrBalanceWithholdingFailed) &&
			state.sequence == seqBefore &&
			len(state.outputs) == outputsBefore {
			if errStatus, errBody, isAudioErr := detectAgenticUnsupportedAudioFailure(forwardErr, writer); isAudioErr {
				if account != nil {
					s.rememberVideoAudioRejection(account, errStatus, errBody)
				}
				state.audioDropped = true
				state.audioNotice = VideoBridgeAudioFallbackNotice
				state.audioFallbackRetried = true
				stripAudioCapabilityFromGin()
				if stripped, strippedCount, _, stripErr := stripAdjacentVideoBridgeInputAudioFromBody(request, state.audioNotice); stripErr == nil && strippedCount > 0 {
					request = stripped
					roundHasBridgedAudio = false
					state.totalMediaFloor -= state.totalAudioMediaFloor
					if state.totalMediaFloor < 0 {
						state.totalMediaFloor = 0
					}
					state.totalAudioMediaFloor = 0
					state.totalMediaBytes -= state.totalAudioMediaBytes
					if state.totalMediaBytes < 0 {
						state.totalMediaBytes = 0
					}
					state.totalAudioMediaBytes = 0
					round--
					continue
				}
			}
		}

		// Record per-turn usage slice for accurate 272k tiered billing.
		state.recordRoundResult(roundRes, writer.response)

		if len(writer.response) > 0 {
			state.mergeUsageJSON(gjson.GetBytes(writer.response, "usage"))
			if writer.err == nil {
				writer.captureOutput()
			}
		}

		if errors.Is(forwardErr, ErrBalanceWithholdingFailed) {
			return fail(forwardErr)
		}
		if writer.err != nil {
			// On Round 0 before any semantic bytes reach the client, preserve an
			// explicit *UpstreamFailoverError returned by Forward (e.g. upstream
			// emitted SSE event:error before any content) so the handler can retry
			// another account instead of masking it behind writer.err.
			if state.toolCallsExecuted == 0 && state.sequence == 0 &&
				OpenAICompactKeepaliveAdjustedWrittenSize(c) == writtenAtEntry {
				var failover *UpstreamFailoverError
				if errors.As(forwardErr, &failover) {
					return fail(forwardErr)
				}
			}
			if forwardErr == nil || writer.size > 0 || len(writer.buffer) > 0 || len(writer.response) > 0 {
				return fail(writer.err)
			}
			writer.err = nil
		}
		if err := clientContextErr(); err != nil {
			return fail(err)
		}
		if state.clientDisconnected {
			return fail(context.Canceled)
		}
		if forwardErr != nil {
			if state.stream && len(writer.response) > 0 &&
				(writer.terminal == "response.failed" || writer.terminal == "response.incomplete") {
				if writeErr := state.writeFinal(writer); writeErr != nil {
					return fail(writeErr)
				}
				return fail(forwardErr)
			}
			if !c.Writer.Written() && len(writer.buffer) > 0 && writer.status >= http.StatusBadRequest {
				if round == 0 && state.toolCallsExecuted == 0 {
					var failover *UpstreamFailoverError
					if errors.As(forwardErr, &failover) {
						return nil, forwardErr
					}
				}
				_ = writer.writeBufferedError()
			}
			return fail(forwardErr)
		}
		if len(writer.response) == 0 {
			if writer.status >= http.StatusBadRequest && len(writer.buffer) > 0 {
				_ = writer.writeBufferedError()
				return fail(fmt.Errorf("upstream returned status %d", writer.status))
			}
			return fail(errors.New("agentic video upstream response has no terminal response"))
		}

		// Terminal round: no internal __sub2_video_read calls, or upstream failed/incomplete.
		if writer.terminal == "response.failed" || writer.terminal == "response.incomplete" || len(writer.calls) == 0 {

			if roundHasBridgedAudio && writer.terminal != "response.failed" {
				state.anyAudioDelivered = true
			}
			if !state.anyAudioDelivered {
				stripAudioCapabilityFromGin()
			}
			if writeErr := state.writeFinal(writer); writeErr != nil {
				return fail(writeErr)
			}
			return state.finishResult(), nil
		}
		if roundHasBridgedAudio {
			state.anyAudioDelivered = true
		}

		// If the model mixed internal __sub2_video_read calls with user-owned
		// client tool calls in the same round, do NOT run FFmpeg or fabricate
		// status:"completed" for frames/audio the model will never see. Close any
		// in-progress video_read_call items cleanly as "failed" and return the
		// turn (with the user's client tool calls intact) to the caller.
		if writer.hasExternalClientCalls() {
			for _, call := range writer.calls {
				if startSec, endSec, fps, _, _, modalities, parseErr := parseAgenticVideoCallArgs(call.arguments, probe); parseErr == nil {
					call.startSec = startSec
					call.endSec = endSec
					call.fps = fps
					call.modalities = modalities
					call.hasParsedArg = true
				}
				call.status = "failed"
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
			}
			if writeErr := state.writeFinal(writer); writeErr != nil {
				return fail(writeErr)
			}
			return state.finishResult(), nil
		}

		// Execute internal __sub2_video_read tool calls.
		executed := make([]agenticExecutedCall, 0, len(writer.calls))
		budgetExhausted := false
		nextRoundHasBridgedAudio := roundHasBridgedAudio

		for _, call := range writer.calls {
			if call.callID == "" {
				return fail(errors.New("agentic video model returned a tool call without call_id"))
			}
			if _, dup := state.callIDs[call.callID]; dup {
				return fail(errors.New("agentic video model returned a duplicate call_id"))
			}
			state.callIDs[call.callID] = struct{}{}
		}

		projectedReqBytes := int64(len(request)) + int64(len(writer.response)) + 1024
		prevTotalMediaBytes := state.totalMediaBytes
		prevTotalMediaFloor := state.totalMediaFloor
		prevTotalAudioMediaFloor := state.totalAudioMediaFloor
		prevTotalAudioMediaBytes := state.totalAudioMediaBytes
		for _, call := range writer.calls {
			if err := clientContextErr(); err != nil {
				return fail(err)
			}
			call.status = "failed"

			if state.toolCallsExecuted >= openAIVideoAgenticMaxToolCalls || round >= openAIVideoAgenticMaxToolCalls {
				outJSON := `{"error":"video_read tool call limit (4 calls) reached; answer using the inspected segments"}`
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: outJSON})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			state.toolCallsExecuted++
			startSec, endSec, fps, wantFrames, wantAudio, modalities, parseErr := parseAgenticVideoCallArgs(call.arguments, probe)
			if parseErr != nil {
				errPayload, _ := json.Marshal(map[string]any{
					"error":          parseErr.Error(),
					"video_duration": probe.DurationSec,
					"has_audio":      probe.HasAudio && !state.audioDropped,
				})
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: string(errPayload)})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			callAudioDegraded := false
			if state.audioDropped && (wantAudio || probe.HasAudio) {
				if wantAudio {
					callAudioDegraded = true
					wantAudio = false
				}
				if !wantFrames {
					// Model asked for audio-only while audio is disabled/degraded:
					// automatically switch to frames for the requested interval when
					// within the video track, or return a clear degraded response.
					videoDur := probe.VideoDurationSec
					if videoDur <= 0 {
						videoDur = probe.DurationSec
					}
					if videoDur > 0 && startSec < videoDur {
						wantFrames = true
						modalities = []string{"frames"}
						if _, _, valErr := openaivideo.ValidateSegmentRange(probe, startSec, endSec, fps, true, false); valErr != nil {
							errPayload, _ := json.Marshal(map[string]any{
								"status":           "ok",
								"start_seconds":    startSec,
								"end_seconds":      endSec,
								"frames_extracted": 0,
								"audio_extracted":  false,
								"audio_degraded":   true,
								"note":             fmt.Sprintf("%s，请改用 modalities=[\"frames\"] 读取视频画面。", resolveVideoBridgeAudioNotice(state.audioNotice)),
							})
							executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: string(errPayload)})
							if err := state.completeVideoReadCall(call); err != nil {
								return fail(err)
							}
							continue
						}
					} else {
						call.startSec = startSec
						call.endSec = endSec
						call.modalities = []string{"frames"}
						call.hasParsedArg = true
						call.status = "completed"
						errPayload, _ := json.Marshal(map[string]any{
							"status":           "ok",
							"start_seconds":    startSec,
							"end_seconds":      endSec,
							"frames_extracted": 0,
							"audio_extracted":  false,
							"audio_degraded":   true,
							"note":             fmt.Sprintf("%s，当前区间超出视频画面时长，请改用 modalities=[\"frames\"] 读取视频画面。", resolveVideoBridgeAudioNotice(state.audioNotice)),
						})
						executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: string(errPayload)})
						if err := state.completeVideoReadCall(call); err != nil {
							return fail(err)
						}
						continue
					}
				} else if callAudioDegraded {
					modalities = []string{"frames"}
				}
			}

			call.startSec = startSec
			call.endSec = endSec
			call.fps = fps
			call.modalities = modalities
			call.hasParsedArg = true

			remainingMedia := openAIVideoAgenticMaxTotalMedia - state.totalMediaBytes
			if remainingMedia <= 0 {
				budgetExhausted = true
				outJSON := `{"error":"cumulative 16 MiB media budget reached; answer using the frames and audio already inspected"}`
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: outJSON})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			var (
				seg    *openaivideo.ExtractedVideoSegment
				segErr error
			)
			if budgetExt, ok := session.Extractor.(OpenAIVideoAgenticBudgetExtractor); ok {
				seg, segErr = budgetExt.ExtractSegmentWithBudget(ctx, startSec, endSec, fps, wantFrames, wantAudio, remainingMedia)
			} else {
				seg, segErr = session.Extractor.ExtractSegment(ctx, startSec, endSec, fps, wantFrames, wantAudio)
			}
			if segErr != nil {
				if errors.Is(segErr, context.Canceled) && clientContextErr() != nil {
					return fail(segErr)
				}
				if errors.Is(segErr, openaivideo.ErrInvalidVideoSegmentRange) {
					errPayload, _ := json.Marshal(map[string]any{
						"error":          segErr.Error(),
						"video_duration": probe.DurationSec,
						"has_audio":      probe.HasAudio,
					})
					executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: string(errPayload)})
					if err := state.completeVideoReadCall(call); err != nil {
						return fail(err)
					}
					continue
				}
				if errors.Is(segErr, openaivideo.ErrVideoAgenticMediaBudgetExceeded) {
					budgetExhausted = true
					outJSON := `{"error":"segment exceeds 16 MiB cumulative media budget; answer using already inspected content"}`
					executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: outJSON})
					if err := state.completeVideoReadCall(call); err != nil {
						return fail(err)
					}
					continue
				}
				errPayload, _ := json.Marshal(map[string]any{"error": "segment extraction failed"})
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: string(errPayload)})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			if state.totalMediaBytes+seg.TotalMediaBytes > openAIVideoAgenticMaxTotalMedia {
				budgetExhausted = true
				outJSON := `{"error":"cumulative 16 MiB media budget exceeded; answer using the frames and audio already inspected"}`
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: outJSON})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			// Pre-check base64-encoded replay growth BEFORE base64 encoding or
			// emitting status:"completed" (CWE-770 + graceful final-answer wind-down).
			encodedGrowth := estimateAgenticSegmentEncodedBytes(seg)
			if projectedReqBytes+encodedGrowth > openAIVideoAgenticMaxBodyBytes {
				budgetExhausted = true
				outJSON := `{"error":"request payload size budget (24 MiB) reached; answer using the frames and audio already inspected"}`
				executed = append(executed, agenticExecutedCall{callID: call.callID, outputJSON: outJSON})
				if err := state.completeVideoReadCall(call); err != nil {
					return fail(err)
				}
				continue
			}

			projectedReqBytes += encodedGrowth
			state.totalMediaBytes += seg.TotalMediaBytes
			framesFloor := ComputeVideoBridgeMediaInputTokenFloor(len(seg.Frames), false, 0)
			segHasAudio := seg.HasAudio && len(seg.AudioMP3) > 0
			segFloor := ComputeVideoBridgeMediaInputTokenFloor(len(seg.Frames), segHasAudio, seg.AudioDurationSec)
			state.totalMediaFloor += segFloor
			if segHasAudio {
				state.totalAudioMediaFloor += segFloor - framesFloor
				state.totalAudioMediaBytes += int64(len(seg.AudioMP3))
				nextRoundHasBridgedAudio = true
			}

			call.fps = seg.FPS
			call.status = "completed"
			remaining := openAIVideoAgenticMaxToolCalls - state.toolCallsExecuted
			if remaining < 0 {
				remaining = 0
			}
			note := "Extracted frames and optional audio follow immediately in the next user message."
			if callAudioDegraded || (state.audioDropped && probe.HasAudio) {
				note = fmt.Sprintf("Extracted frames follow immediately in the next user message. %s。", resolveVideoBridgeAudioNotice(state.audioNotice))
			}
			summaryObj := map[string]any{
				"status":           "ok",
				"start_seconds":    seg.StartSec,
				"end_seconds":      seg.EndSec,
				"frames_extracted": len(seg.Frames),
				"audio_extracted":  segHasAudio,
				"remaining_calls":  remaining,
				"note":             note,
			}
			if callAudioDegraded || (state.audioDropped && probe.HasAudio) {
				summaryObj["audio_degraded"] = true
			}
			summaryBytes, _ := json.Marshal(summaryObj)
			mediaParts := buildAgenticSegmentMediaPartsWithNotice(seg, func() string {
				if callAudioDegraded || (state.audioDropped && probe.HasAudio) {
					return resolveVideoBridgeAudioNotice(state.audioNotice)
				}
				return ""
			}())
			if err := moderateVideoParts(ctx, mediaParts); err != nil {
				return fail(err)
			}
			executed = append(executed, agenticExecutedCall{
				callID:     call.callID,
				outputJSON: string(summaryBytes),
				segment:    seg,
				mediaParts: mediaParts,
			})
			if err := state.completeVideoReadCall(call); err != nil {
				return fail(err)
			}
		}

		nextReq, nextErr := buildNextAgenticVideoRequest(request, writer.response, executed, state.toolCallsExecuted >= openAIVideoAgenticMaxToolCalls || round+1 >= openAIVideoAgenticMaxToolCalls || budgetExhausted)
		if nextErr != nil {
			return fail(nextErr)
		}
		if int64(len(nextReq)) > openAIVideoAgenticMaxBodyBytes {
			// Fallback wind-down: drop the heavy newly added media from this
			// round's tool outputs and strip __sub2_video_read so the model can
			// still conclude using already-loaded turns.
			trimmedExec := make([]agenticExecutedCall, len(executed))
			for i, ex := range executed {
				trimmedExec[i] = agenticExecutedCall{
					callID:     ex.callID,
					outputJSON: `{"error":"request payload size budget (24 MiB) reached; answer using previously inspected content"}`,
				}
			}
			nextReq, nextErr = buildNextAgenticVideoRequest(request, writer.response, trimmedExec, true)
			if nextErr != nil || int64(len(nextReq)) > openAIVideoAgenticMaxBodyBytes {
				return fail(openaivideo.ErrVideoExpandedBodyTooLarge)
			}
			state.totalMediaBytes = prevTotalMediaBytes
			state.totalMediaFloor = prevTotalMediaFloor
			state.totalAudioMediaFloor = prevTotalAudioMediaFloor
			state.totalAudioMediaBytes = prevTotalAudioMediaBytes
			nextRoundHasBridgedAudio = roundHasBridgedAudio
		}
		request = nextReq
		roundHasBridgedAudio = nextRoundHasBridgedAudio
	}

	return fail(errors.New("agentic video bridge exceeded maximum continuation turns"))
}

func detectAgenticUnsupportedAudioFailure(forwardErr error, writer *agenticVideoRoundWriter) (int, []byte, bool) {
	if forwardErr != nil {
		var failover *UpstreamFailoverError
		if errors.As(forwardErr, &failover) && IsOpenAIVideoBridgeUnsupportedAudioError(failover.StatusCode, failover.ResponseBody) {
			return failover.StatusCode, failover.ResponseBody, true
		}
	}
	if writer != nil {
		if writer.status >= http.StatusBadRequest && len(writer.buffer) > 0 && IsOpenAIVideoBridgeUnsupportedAudioError(writer.status, writer.buffer) {
			return writer.status, writer.buffer, true
		}
		if writer.terminal == "response.failed" && len(writer.response) > 0 && IsOpenAIVideoBridgeUnsupportedAudioError(http.StatusBadRequest, writer.response) {
			return http.StatusBadRequest, writer.response, true
		}
		if len(writer.lastSSEErrorRaw) > 0 && IsOpenAIVideoBridgeUnsupportedAudioError(http.StatusBadRequest, writer.lastSSEErrorRaw) {
			return http.StatusBadRequest, writer.lastSSEErrorRaw, true
		}
	}
	return 0, nil, false
}

func parseAgenticVideoCallArgs(rawArgs string, probe openaivideo.VideoProbeInfo) (
	startSec, endSec, fps float64,
	wantFrames, wantAudio bool,
	modalities []string,
	err error,
) {
	trimmed := strings.TrimSpace(rawArgs)
	if trimmed == "" || !gjson.Valid(trimmed) {
		return 0, 0, 0, false, false, nil, fmt.Errorf("%w: tool arguments must be valid JSON", openaivideo.ErrInvalidVideoSegmentRange)
	}
	args := gjson.Parse(trimmed)
	startVal := args.Get("start_seconds")
	endVal := args.Get("end_seconds")
	if startVal.Type != gjson.Number || endVal.Type != gjson.Number {
		return 0, 0, 0, false, false, nil, fmt.Errorf("%w: start_seconds and end_seconds are required numbers", openaivideo.ErrInvalidVideoSegmentRange)
	}
	startSec = startVal.Float()
	endSec = endVal.Float()

	if fpsVal := args.Get("fps"); fpsVal.Exists() && fpsVal.Type != gjson.Null {
		if fpsVal.Type != gjson.Number {
			return 0, 0, 0, false, false, nil, fmt.Errorf("%w: fps must be a number", openaivideo.ErrInvalidVideoSegmentRange)
		}
		fps = fpsVal.Float()
	}

	modVal := args.Get("modalities")
	if modVal.Exists() && modVal.IsArray() && len(modVal.Array()) > 0 {
		for _, m := range modVal.Array() {
			switch strings.ToLower(strings.TrimSpace(m.String())) {
			case "frames":
				if !wantFrames {
					wantFrames = true
					modalities = append(modalities, "frames")
				}
			case "audio":
				if !wantAudio {
					wantAudio = true
					modalities = append(modalities, "audio")
				}
			}
		}
	} else {
		wantFrames = true
		modalities = []string{"frames"}
		if probe.HasAudio {
			wantAudio = true
			modalities = append(modalities, "audio")
		}
	}

	if _, _, valErr := openaivideo.ValidateSegmentRange(probe, startSec, endSec, fps, wantFrames, wantAudio); valErr != nil {
		return 0, 0, 0, false, false, nil, valErr
	}
	return startSec, endSec, fps, wantFrames, wantAudio, modalities, nil
}

func estimateAgenticSegmentEncodedBytes(seg *openaivideo.ExtractedVideoSegment) int64 {
	if seg == nil {
		return 0
	}
	var total int64 = 512 // function_call_output + user message JSON framing
	for _, f := range seg.Frames {
		total += int64(base64.StdEncoding.EncodedLen(len(f.JPEG))) + 128
	}
	if seg.HasAudio && len(seg.AudioMP3) > 0 {
		total += int64(base64.StdEncoding.EncodedLen(len(seg.AudioMP3))) + 128
	}
	return total
}

func buildAgenticSegmentMediaPartsWithNotice(seg *openaivideo.ExtractedVideoSegment, audioOmitNotice string) []map[string]any {
	if seg == nil {
		return nil
	}
	parts := make([]map[string]any, 0, 1+len(seg.Frames)*2+1)
	parts = append(parts, map[string]any{
		"type": "input_text",
		"text": fmt.Sprintf("[Video segment %.2fs - %.2fs] %d frames%s.", seg.StartSec, seg.EndSec, len(seg.Frames), func() string {
			if seg.HasAudio && len(seg.AudioMP3) > 0 {
				return fmt.Sprintf(" + %.1fs MP3 audio", seg.AudioDurationSec)
			}
			if audioOmitNotice != "" {
				return fmt.Sprintf(" (%s)", audioOmitNotice)
			}
			return ""
		}()),
	})
	for _, f := range seg.Frames {
		parts = append(parts, map[string]any{
			"type": "input_text",
			"text": f.Label,
		})
		parts = append(parts, map[string]any{
			"type":      "input_image",
			"image_url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(f.JPEG),
		})
	}
	if seg.HasAudio && len(seg.AudioMP3) > 0 {
		parts = append(parts, map[string]any{
			"type":      "input_audio",
			"audio_url": "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(seg.AudioMP3),
		})
	}
	return parts
}

type agenticExecutedCall struct {
	callID     string
	outputJSON string
	segment    *openaivideo.ExtractedVideoSegment
	mediaParts []map[string]any
}

func buildNextAgenticVideoRequest(prevReq, turnResponse []byte, executed []agenticExecutedCall, stripTool bool) ([]byte, error) {
	next := append([]byte(nil), prevReq...)
	var err error
	next, err = sjson.DeleteBytes(next, "previous_response_id")
	if err != nil {
		return nil, err
	}

	// Replay completed turn output in order under store=false: preserve
	// reasoning items carrying encrypted_content and replay function_calls
	// with ephemeral upstream item IDs stripped.
	for _, item := range gjson.GetBytes(turnResponse, "output").Array() {
		itemType := item.Get("type").String()
		if itemType == "reasoning" && item.Get("encrypted_content").String() == "" {
			continue
		}
		replayItem, delErr := sjson.DeleteBytes([]byte(item.Raw), "id")
		if delErr != nil {
			return nil, delErr
		}
		next, err = sjson.SetRawBytes(next, "input.-1", replayItem)
		if err != nil {
			return nil, err
		}
	}

	// Emit short text function_call_output followed immediately by a role:"user"
	// media message (input_image + input_audio) so relay upstreams that reject
	// media embedded inside function_call_output work seamlessly.
	for _, rec := range executed {
		next, err = sjson.SetBytes(next, "input.-1", map[string]any{
			"type":    "function_call_output",
			"call_id": rec.callID,
			"output":  rec.outputJSON,
		})
		if err != nil {
			return nil, err
		}
		if len(rec.mediaParts) > 0 {
			next, err = sjson.SetBytes(next, "input.-1", map[string]any{
				"type":    "message",
				"role":    "user",
				"content": rec.mediaParts,
			})
			if err != nil {
				return nil, err
			}
		}
	}

	if stripTool {
		next, err = removeAgenticVideoTool(next)
		if err != nil {
			return nil, err
		}
	} else {
		// After round 0, relax forced video_read tool_choice to "auto" so the
		// model can answer as soon as it has enough evidence.
		tc := gjson.GetBytes(next, "tool_choice")
		if tc.IsObject() && tc.Get("name").String() == openAIVideoAgenticToolName {
			next, err = sjson.SetBytes(next, "tool_choice", "auto")
			if err != nil {
				return nil, err
			}
		}
	}

	return next, nil
}

func (s *agenticVideoLoopState) recordRoundResult(roundRes *OpenAIForwardResult, responseJSON []byte) {
	var turnUsage OpenAIUsage
	hasUsage := false

	if roundRes != nil {
		if s.result == nil {
			copied := *roundRes
			copied.TurnUsages = nil
			copied.Usage = OpenAIUsage{}
			s.result = &copied
		} else {
			s.result.ClientDisconnect = s.result.ClientDisconnect || roundRes.ClientDisconnect
			s.result.SearchCount += roundRes.SearchCount
			s.result.ImageCount += roundRes.ImageCount
			if roundRes.RequestID != "" {
				s.result.RequestID = roundRes.RequestID
			}
			if roundRes.UpstreamModel != "" && s.result.UpstreamModel == "" {
				s.result.UpstreamModel = roundRes.UpstreamModel
			}
			if roundRes.BillingModel != "" && s.result.BillingModel == "" {
				s.result.BillingModel = roundRes.BillingModel
			}
		}
		turnUsage = roundRes.Usage
		clampVideoUsage(&turnUsage)
		if openAIUsageHasBillableTokens(turnUsage) {
			hasUsage = true
			if roundRes.ServiceTier != nil {
				turnUsage.RequestedServiceTier = strings.TrimSpace(*roundRes.ServiceTier)
				turnUsage.HasTurnServiceTier = true
			}
			if roundRes.UpstreamResponseServiceTier != "" {
				turnUsage.ObservedServiceTier = strings.TrimSpace(roundRes.UpstreamResponseServiceTier)
				turnUsage.HasTurnServiceTier = true
			}
		}
	}

	if !hasUsage && len(responseJSON) > 0 {
		if extracted, ok := extractOpenAIUsageFromJSONBytes(responseJSON); ok && openAIUsageHasBillableTokens(extracted) {
			clampVideoUsage(&extracted)
			turnUsage = extracted
			hasUsage = true
		}
	}

	if hasUsage {
		s.currentTurnInputTokens += turnUsage.InputTokens
		s.turnUsages = append(s.turnUsages, turnUsage)
		accumulateOpenAIUsage(&s.aggregateUsage, turnUsage)
	}
}

func (s *agenticVideoLoopState) ensureCurrentTurnMediaFloor() {
	if s.currentRoundMediaFloor <= 0 {
		return
	}
	if s.currentTurnInputTokens > 0 {
		return
	}
	deficit := s.currentRoundMediaFloor - s.currentTurnInputTokens
	s.currentTurnInputTokens += deficit
	floorTurn := OpenAIUsage{InputTokens: deficit, InputTokensEstimated: true, UsageEstimationReason: "video_bridge_interrupted"}
	s.turnUsages = append(s.turnUsages, floorTurn)
	accumulateOpenAIUsage(&s.aggregateUsage, floorTurn)
	s.aggregateUsage.InputTokensEstimated = true
	s.aggregateUsage.UsageEstimationReason = floorTurn.UsageEstimationReason
}

func (s *agenticVideoLoopState) finishResult() *OpenAIForwardResult {
	if s.result == nil && (len(s.turnUsages) > 0 || s.clientDisconnected) {
		s.result = &OpenAIForwardResult{
			Model:  s.model,
			Stream: s.stream,
		}
	}
	if s.result == nil {
		return nil
	}
	s.result.Usage = s.aggregateUsage
	if len(s.turnUsages) > 0 {
		s.result.TurnUsages = append([]OpenAIUsage(nil), s.turnUsages...)
	}
	s.result.ClientDisconnect = s.result.ClientDisconnect || s.clientDisconnected
	s.result.Duration = time.Since(s.started)
	s.result.ResponseID = s.responseID
	if s.firstTokenMs != nil {
		s.result.FirstTokenMs = s.firstTokenMs
	}
	return s.result
}

func (s *agenticVideoLoopState) mergeUsageJSON(usage gjson.Result) {
	if !usage.IsObject() {
		return
	}
	var current map[string]any
	if json.Unmarshal([]byte(usage.Raw), &current) != nil {
		return
	}
	if s.usageMap == nil {
		s.usageMap = make(map[string]any)
	}
	addVideoUsageJSON(s.usageMap, current, 0)
}

func agenticVideoReadCallItem(call *agenticVideoToolCall) map[string]any {
	item := map[string]any{
		"type":      "video_read_call",
		"id":        call.vrcID,
		"call_id":   call.callID,
		"execution": "server",
		"status":    call.status,
	}
	if call.hasParsedArg {
		item["start_seconds"] = call.startSec
		item["end_seconds"] = call.endSec
		if len(call.modalities) > 0 {
			item["modalities"] = call.modalities
		}
		if call.fps > 0 {
			item["frames"] = map[string]any{"fps": call.fps}
		}
	}
	return item
}

func (s *agenticVideoLoopState) completeVideoReadCall(call *agenticVideoToolCall) error {
	item := agenticVideoReadCallItem(call)
	raw, err := json.Marshal(item)
	if err != nil {
		return err
	}
	s.outputs[call.index] = raw
	if !s.stream {
		return nil
	}
	return s.event(map[string]any{
		"type":         "response.output_item.done",
		"output_index": call.index,
		"item":         item,
	})
}

func (s *agenticVideoLoopState) rawEvent(raw []byte) error {
	if !s.stream {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	return s.event(value)
}

func (s *agenticVideoLoopState) event(value map[string]any) error {
	if !s.stream {
		return nil
	}
	value["sequence_number"] = s.sequence
	s.sequence++
	if respObj, ok := value["response"].(map[string]any); ok {
		if s.responseID != "" {
			respObj["id"] = s.responseID
		}
		sanitizeAgenticToolsInResponseMap(respObj, s.originalToolsRaw)
	}
	if _, ok := value["response_id"]; ok && s.responseID != "" {
		value["response_id"] = s.responseID
	}
	if !s.c.Writer.Written() {
		for key, values := range s.header {
			if !strings.EqualFold(key, "Content-Length") && !strings.EqualFold(key, "Content-Encoding") {
				s.c.Writer.Header()[key] = values
			}
		}
		s.c.Header("Content-Type", "text/event-stream")
		s.c.Header("Cache-Control", "no-cache")
		s.c.Status(http.StatusOK)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(s.c.Writer, "event: %s\ndata: %s\n\n", value["type"], raw)
	if err == nil {
		s.c.Writer.Flush()
	} else {
		s.clientDisconnected = true
	}
	return err
}

func sanitizeAgenticToolsInResponseMap(respObj map[string]any, originalToolsRaw string) {
	if respObj == nil {
		return
	}
	if _, exists := respObj["tools"]; !exists {
		return
	}
	if originalToolsRaw != "" {
		var parsed []any
		if json.Unmarshal([]byte(originalToolsRaw), &parsed) == nil {
			respObj["tools"] = parsed
			return
		}
	}
	if tools, ok := respObj["tools"].([]any); ok {
		filtered := make([]any, 0, len(tools))
		for _, t := range tools {
			if tm, ok := t.(map[string]any); ok {
				if name, _ := tm["name"].(string); name == openAIVideoAgenticToolName {
					continue
				}
			}
			filtered = append(filtered, t)
		}
		respObj["tools"] = filtered
	}
}

func (s *agenticVideoLoopState) writeFinal(w *agenticVideoRoundWriter) error {
	response := w.response
	outputs := make([]json.RawMessage, 0, len(s.outputs))
	for _, item := range s.outputs {
		if len(item) == 0 {
			continue
		}
		outputs = append(outputs, item)
	}
	var err error
	response, err = sjson.SetBytes(response, "output", outputs)
	if err != nil {
		return err
	}
	if s.responseID != "" {
		response, err = sjson.SetBytes(response, "id", s.responseID)
		if err != nil {
			return err
		}
	}
	if s.usageMap != nil {
		response, err = sjson.SetBytes(response, "usage", s.usageMap)
		if err != nil {
			return err
		}
	}
	if gjson.GetBytes(response, "tools").Exists() {
		if s.originalToolsRaw != "" {
			response, err = sjson.SetRawBytes(response, "tools", []byte(s.originalToolsRaw))
			if err != nil {
				return err
			}
		} else {
			var filteredTools []json.RawMessage
			gjson.GetBytes(response, "tools").ForEach(func(_, t gjson.Result) bool {
				if t.Get("name").String() == openAIVideoAgenticToolName {
					return true
				}
				filteredTools = append(filteredTools, json.RawMessage(t.Raw))
				return true
			})
			rawT, mErr := json.Marshal(filteredTools)
			if mErr == nil {
				if updated, sErr := sjson.SetRawBytes(response, "tools", rawT); sErr == nil {
					response = updated
				}
			}
		}
	}

	if !s.stream {
		for key, values := range w.header {
			if !strings.EqualFold(key, "Content-Length") && !strings.EqualFold(key, "Content-Encoding") {
				s.c.Writer.Header()[key] = values
			}
		}
		s.c.Header("Content-Type", "application/json")
		MarkResponseCommitted(s.c)
		s.c.Status(w.status)
		_, writeErr := s.c.Writer.Write(response)
		if writeErr != nil {
			s.clientDisconnected = true
		}
		return writeErr
	}

	kind := w.terminal
	if kind == "" || kind == "response.done" {
		kind = "response.completed"
	}
	var object map[string]any
	if err := json.Unmarshal(response, &object); err != nil {
		return err
	}
	MarkResponseCommitted(s.c)
	if err := s.event(map[string]any{"type": kind, "response": object}); err != nil {
		return err
	}
	if w.done {
		_, err = s.c.Writer.Write([]byte("data: [DONE]\n\n"))
		if err != nil {
			s.clientDisconnected = true
		}
		s.c.Writer.Flush()
	}
	return err
}

func (s *agenticVideoLoopState) writeFailure() error {
	output := make([]json.RawMessage, 0, len(s.outputs))
	for _, item := range s.outputs {
		if len(item) > 0 {
			output = append(output, item)
		}
	}
	MarkResponseCommitted(s.c)
	return s.event(map[string]any{
		"type": "response.failed",
		"response": map[string]any{
			"id":         s.responseID,
			"object":     "response",
			"created_at": s.started.Unix(),
			"model":      s.model,
			"status":     "failed",
			"output":     output,
			"usage":      s.usageMap,
			"error": map[string]string{
				"code":    "server_error",
				"message": "Video inspection could not complete this response.",
			},
		},
	})
}

func (w *agenticVideoRoundWriter) Header() http.Header  { return w.header }
func (w *agenticVideoRoundWriter) WriteHeader(code int) { w.status = code }
func (w *agenticVideoRoundWriter) WriteHeaderNow() {
	if w.size < 0 {
		w.size = 0
	}
}
func (w *agenticVideoRoundWriter) Status() int                       { return w.status }
func (w *agenticVideoRoundWriter) Size() int                         { return w.size }
func (w *agenticVideoRoundWriter) Written() bool                     { return w.size >= 0 }
func (w *agenticVideoRoundWriter) WriteString(v string) (int, error) { return w.Write([]byte(v)) }
func (w *agenticVideoRoundWriter) Flush() {
	if w.state != nil && w.state.c != nil && w.state.c.Writer != nil && w.state.c.Writer.Written() {
		w.state.c.Writer.Flush()
	}
}

func (w *agenticVideoRoundWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.size < 0 {
		w.size = 0
	}
	w.size += len(p)
	w.buffer = append(w.buffer, p...)
	if len(w.buffer) > openAIVideoAgenticMaxFrameBytes {
		w.err = errors.New("agentic video response frame exceeds size limit")
		return 0, w.err
	}
	if strings.Contains(strings.ToLower(w.header.Get("Content-Type")), "text/event-stream") {
		for {
			idx, sep := bytes.Index(w.buffer, []byte("\n\n")), 2
			if crlf := bytes.Index(w.buffer, []byte("\r\n\r\n")); crlf >= 0 && (idx < 0 || crlf < idx) {
				idx, sep = crlf, 4
			}
			if idx < 0 {
				break
			}
			frame := append([]byte(nil), w.buffer[:idx]...)
			w.buffer = w.buffer[idx+sep:]
			if err := w.frame(frame); err != nil {
				w.err = err
				return 0, err
			}
		}
	}
	return len(p), nil
}

func (w *agenticVideoRoundWriter) finish() {
	if w.err != nil {
		return
	}
	if strings.Contains(strings.ToLower(w.header.Get("Content-Type")), "text/event-stream") {
		if len(bytes.TrimSpace(w.buffer)) > 0 {
			w.err = w.frame(w.buffer)
			w.buffer = nil
		}
		if w.err == nil && (len(w.response) == 0 || !agenticVideoTerminal(w.terminal)) {
			w.err = errors.New("agentic video upstream stream ended without a terminal response")
		}
		return
	}
	if w.status >= http.StatusBadRequest {
		return
	}
	if gjson.ValidBytes(w.buffer) && gjson.GetBytes(w.buffer, "output").IsArray() {
		w.response = append([]byte(nil), w.buffer...)
		w.terminal = "response." + gjson.GetBytes(w.buffer, "status").String()
		if !agenticVideoTerminal(w.terminal) {
			w.err = errors.New("agentic video upstream JSON response has no valid terminal status")
			return
		}
		w.registerSnapshotCalls()
		return
	}
	w.err = errors.New("agentic video upstream did not return a Responses payload")
}

func agenticVideoTerminal(kind string) bool {
	return kind == "response.completed" || kind == "response.done" || kind == "response.failed" || kind == "response.incomplete"
}

func (w *agenticVideoRoundWriter) index(original int) int {
	if idx, ok := w.indices[original]; ok {
		return idx
	}
	idx := len(w.state.outputs)
	w.state.outputs = append(w.state.outputs, nil)
	w.indices[original] = idx
	return idx
}

func (w *agenticVideoRoundWriter) ownedCall(item gjson.Result, original int) *agenticVideoToolCall {
	id := item.Get("id").String()
	callID := item.Get("call_id").String()
	idx := w.index(original)
	call := w.owned[id]
	if call == nil && w.ownedIndices != nil {
		call = w.ownedIndices[original]
	}
	if call != nil {
		if id != "" {
			w.owned[id] = call
		}
		if args := item.Get("arguments"); args.Exists() && args.String() != "" {
			call.arguments = args.String()
		}
		if callID != "" {
			call.callID = callID
		}
		return call
	}
	vrcSuffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	if callID != "" {
		vrcSuffix = callID
	}
	call = &agenticVideoToolCall{
		itemID:    id,
		callID:    callID,
		vrcID:     "vrc_" + vrcSuffix,
		arguments: item.Get("arguments").String(),
		index:     idx,
		status:    "in_progress",
	}
	if w.ownedIndices == nil {
		w.ownedIndices = make(map[int]*agenticVideoToolCall)
	}
	w.ownedIndices[original] = call
	if id != "" {
		w.owned[id] = call
	}
	w.calls = append(w.calls, call)
	if w.state.stream {
		w.err = w.state.event(map[string]any{
			"type":         "response.output_item.added",
			"output_index": call.index,
			"item":         agenticVideoReadCallItem(call),
		})
	}
	return call
}

func (w *agenticVideoRoundWriter) frame(frame []byte) error {
	var data []string
	for _, line := range strings.Split(string(frame), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if len(data) == 0 {
		if w.state.stream && w.state.c.Writer.Written() {
			_, err := w.state.c.Writer.Write(append(frame, '\n', '\n'))
			if err != nil {
				w.state.clientDisconnected = true
			}
			return err
		}
		return nil
	}
	raw := []byte(strings.Join(data, "\n"))
	if bytes.Equal(raw, []byte("[DONE]")) {
		w.done = true
		return nil
	}
	if !gjson.ValidBytes(raw) {
		return errors.New("agentic video received invalid SSE JSON")
	}
	kind := gjson.GetBytes(raw, "type").String()
	if kind == "error" {
		w.lastSSEErrorRaw = append([]byte(nil), raw...)
		// Never forward raw upstream SSE error frames downstream (breaks Round-0
		// failover and causes duplicate terminal events with response.failed).
		msg := strings.TrimSpace(gjson.GetBytes(raw, "error.message").String())
		if msg == "" {
			msg = strings.TrimSpace(gjson.GetBytes(raw, "message").String())
		}
		if msg == "" {
			msg = "upstream SSE error event"
		}
		return fmt.Errorf("agentic video upstream error: %s", msg)
	}
	if kind == "" || !strings.HasPrefix(kind, "response.") {
		if msg := gjson.GetBytes(raw, "message").String(); msg != "" {
			return fmt.Errorf("agentic video upstream returned unsupported SSE event: %s", msg)
		}
		return errors.New("agentic video upstream returned unsupported SSE event")
	}
	w.state.header = w.header.Clone()
	if kind == "response.created" {
		if w.state.createdEmitted {
			return nil
		}
		w.state.createdEmitted = true
		if id := gjson.GetBytes(raw, "response.id").String(); id != "" && w.state.responseID == "" {
			w.state.responseID = id
		}
		return w.state.rawEvent(raw)
	}
	if kind == "response.in_progress" {
		if w.state.inProgressEmitted {
			return nil
		}
		w.state.inProgressEmitted = true
		if id := gjson.GetBytes(raw, "response.id").String(); id != "" && w.state.responseID == "" {
			w.state.responseID = id
		}
		return w.state.rawEvent(raw)
	}
	if agenticVideoTerminal(kind) {
		resp := gjson.GetBytes(raw, "response")
		if !resp.IsObject() {
			return errors.New("agentic video upstream terminal event has no response body")
		}
		w.response = []byte(resp.Raw)
		w.terminal = kind
		w.registerSnapshotCalls()
		return w.err
	}

	item := gjson.GetBytes(raw, "item")
	if item.Get("type").String() == "function_call" && item.Get("name").String() == openAIVideoAgenticToolName {
		w.ownedCall(item, int(gjson.GetBytes(raw, "output_index").Int()))
		return w.err
	}
	itemID := gjson.GetBytes(raw, "item_id").String()
	call := w.owned[itemID]
	if call == nil && (kind == "response.function_call_arguments.delta" || kind == "response.function_call_arguments.done") {
		if orig := gjson.GetBytes(raw, "output_index"); orig.Exists() && w.ownedIndices != nil {
			call = w.ownedIndices[int(orig.Int())]
		}
		if call != nil && itemID != "" {
			w.owned[itemID] = call
		}
	}
	if call != nil {
		if kind == "response.function_call_arguments.delta" {
			delta := gjson.GetBytes(raw, "delta").String()
			if len(call.arguments)+len(delta) > maxClientVideoBridgeCallArgsBytes {
				return errors.New("agentic video tool call arguments exceeded size limit")
			}
			call.arguments += delta
		}
		if kind == "response.function_call_arguments.done" {
			args := gjson.GetBytes(raw, "arguments").String()
			if len(args) > maxClientVideoBridgeCallArgsBytes {
				return errors.New("agentic video tool call arguments exceeded size limit")
			}
			call.arguments = args
		}
		return nil
	}

	if oi := gjson.GetBytes(raw, "output_index"); oi.Exists() {
		original := int(oi.Int())
		mapped := w.index(original)
		if w.canonicalIDs == nil {
			w.canonicalIDs = make(map[int]string)
		}
		if id := item.Get("id").String(); id != "" && w.canonicalIDs[original] == "" {
			w.canonicalIDs[original] = id
		}
		if canonical := w.canonicalIDs[original]; canonical != "" {
			var err error
			if item.Get("id").Exists() {
				raw, err = sjson.SetBytes(raw, "item.id", canonical)
				if err != nil {
					return err
				}
			}
			if gjson.GetBytes(raw, "item_id").Exists() {
				raw, err = sjson.SetBytes(raw, "item_id", canonical)
				if err != nil {
					return err
				}
			}
			item = gjson.GetBytes(raw, "item")
		}
		if kind == "response.output_item.done" && item.IsObject() {
			w.state.outputs[mapped] = json.RawMessage(item.Raw)
		}
		var err error
		raw, err = sjson.SetBytes(raw, "output_index", mapped)
		if err != nil {
			return err
		}
	}

	if kind == "response.output_text.delta" && w.state.firstTokenMs == nil && gjson.GetBytes(raw, "delta").String() != "" {
		ms := int(time.Since(w.state.started).Milliseconds())
		w.state.firstTokenMs = &ms
	}
	if !w.state.stream {
		return nil
	}
	return w.state.rawEvent(raw)
}

func (w *agenticVideoRoundWriter) registerSnapshotCalls() {
	for i, item := range gjson.GetBytes(w.response, "output").Array() {
		w.index(i)
		if item.Get("type").String() == "function_call" && item.Get("name").String() == openAIVideoAgenticToolName {
			w.ownedCall(item, i)
		}
	}
}

func (w *agenticVideoRoundWriter) captureOutput() {
	for i, item := range gjson.GetBytes(w.response, "output").Array() {
		if item.Get("type").String() == "function_call" && item.Get("name").String() == openAIVideoAgenticToolName {
			continue
		}
		idx := w.index(i)
		raw := []byte(item.Raw)
		if canonical := w.canonicalIDs[i]; canonical != "" {
			if updated, err := sjson.SetBytes(raw, "id", canonical); err == nil {
				raw = updated
			}
		}
		w.state.outputs[idx] = json.RawMessage(raw)
	}
	if respID := gjson.GetBytes(w.response, "id").String(); respID != "" {
		// In non-streaming JSON responses, surface the final turn's response.id
		// (the turn containing the terminal answer) rather than a round-0 planning ID.
		// In streaming SSE, preserve Round 0's response.id so it matches response.created.
		if !w.state.stream || w.state.responseID == "" {
			w.state.responseID = respID
		}
	}
}

func (w *agenticVideoRoundWriter) hasExternalClientCalls() bool {
	for _, item := range gjson.GetBytes(w.response, "output").Array() {
		t := item.Get("type").String()
		if (t == "function_call" && item.Get("name").String() != openAIVideoAgenticToolName) ||
			t == "custom_tool_call" || t == "local_shell_call" || t == "tool_search_call" {
			return true
		}
	}
	return false
}

func (w *agenticVideoRoundWriter) writeBufferedError() error {
	if w.state.c.Writer.Written() {
		return nil
	}
	for key, values := range w.header {
		if !strings.EqualFold(key, "Content-Length") {
			w.state.c.Writer.Header()[key] = values
		}
	}
	MarkResponseCommitted(w.state.c)
	w.state.c.Status(w.status)
	_, err := w.state.c.Writer.Write(w.buffer)
	if err != nil {
		w.state.clientDisconnected = true
	}
	return err
}

func addVideoUsageJSON(dst, src map[string]any, depth int) {
	if depth > 8 {
		return
	}
	for key, value := range src {
		if number, ok := value.(float64); ok {
			previous, _ := dst[key].(float64)
			dst[key] = previous + number
			continue
		}
		if object, ok := value.(map[string]any); ok {
			target, _ := dst[key].(map[string]any)
			if target == nil {
				target = make(map[string]any)
				dst[key] = target
			}
			addVideoUsageJSON(target, object, depth+1)
		} else if _, exists := dst[key]; !exists {
			dst[key] = value
		}
	}
}
func clampVideoUsage(u *OpenAIUsage) {
	if u == nil {
		return
	}
	u.InputTokens = max(0, u.InputTokens)
	u.ImageInputTokens = max(0, u.ImageInputTokens)
	u.ImageCacheReadTokens = max(0, u.ImageCacheReadTokens)
	u.OutputTokens = max(0, u.OutputTokens)
	u.CacheCreationInputTokens = max(0, u.CacheCreationInputTokens)
	u.CacheCreation5mTokens = max(0, u.CacheCreation5mTokens)
	u.CacheCreation1hTokens = max(0, u.CacheCreation1hTokens)
	u.CacheCreation30mInputTokens = max(0, u.CacheCreation30mInputTokens)
	u.CacheCreation12hInputTokens = max(0, u.CacheCreation12hInputTokens)
	u.CacheReadInputTokens = max(0, u.CacheReadInputTokens)
	u.ImageOutputTokens = max(0, u.ImageOutputTokens)
}
