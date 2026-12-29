package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openaivideo"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const (
	// OpenAIVideoBridgeTokensPerFrame is the conservative lower-bound input
	// token floor per <=768px extracted JPEG frame (85 base + 170 single-tile
	// vision cost = 255 tokens/frame). Prevents severe under-billing when
	// incomplete-usage and balance-preauth estimators fold base64 data URIs.
	OpenAIVideoBridgeTokensPerFrame = 255

	// OpenAIVideoBridgeAudioTokensPerSecond is the calibrated input token rate
	// for mono 16kHz 32kbps MP3 audio tracks (~32 tokens/sec, calibrated to
	// empirical gpt-6.3-astra audio input token measurements).
	OpenAIVideoBridgeAudioTokensPerSecond = 32

	// OpenAIVideoBridgeInflightBytesPerToken mirrors the byte-to-token divisor
	// used by billing_inflight_reservation.go so handlers can inject
	// MediaInputTokenFloor into tokenInflightEstimate without coupling structs.
	OpenAIVideoBridgeInflightBytesPerToken = inflightInputBytesPerTokenEstimate

	// DefaultOpenAIVideoBridgeMaxExpandedBodyBytes caps the rewritten JSON
	// request body size after base64 frame + audio expansion (20 MiB).
	DefaultOpenAIVideoBridgeMaxExpandedBodyBytes int64 = openaivideo.DefaultMaxExpandedBytes
)

// OpenAIVideoBridgeAudioPartRef identifies a single bridge-generated
// input_audio part (and its paired metadata header part) inside an expanded
// Responses payload so frames-only fallback removes ONLY bridge-generated audio
// and preserves any user-authored input_audio parts in mixed or merged messages.
type OpenAIVideoBridgeAudioPartRef struct {
	InputIndex        int
	ContentIndex      int
	MetadataPartIndex int
}

// OpenAIVideoLocalRouteOptions controls optional audio omission / fallback
// policy when expanding staged MP4 videos into single-pass or agentic routes.
type OpenAIVideoLocalRouteOptions struct {
	OmitAudio       bool
	AudioOmitNotice string
}

// ComputeVideoBridgeMediaInputTokenFloor computes the calibrated input-token
// lower bound for extracted video frames and optional MP3 audio duration.
func ComputeVideoBridgeMediaInputTokenFloor(frameCount int, hasAudio bool, audioDurationSec float64) int {
	tokens := 0
	if frameCount > 0 {
		tokens += frameCount * OpenAIVideoBridgeTokensPerFrame
	}
	if hasAudio && audioDurationSec > 0 && !math.IsNaN(audioDurationSec) && !math.IsInf(audioDurationSec, 0) {
		audioTokens := int(math.Ceil(audioDurationSec * OpenAIVideoBridgeAudioTokensPerSecond))
		if audioTokens < OpenAIVideoBridgeAudioTokensPerSecond {
			audioTokens = OpenAIVideoBridgeAudioTokensPerSecond
		}
		tokens += audioTokens
	}
	return tokens
}
func normalizeVideoBridgeJSONBody(body []byte) ([]byte, error) {
	if !gjson.ValidBytes(body) {
		return nil, errors.New("invalid JSON")
	}
	if !videoBodyHasEscape(body) {
		return body, nil
	}
	// Decode and re-encode top-level/nested JSON when identifier unicode escapes
	// are present so escaped keys like "to\u006fls" or "in\u0070ut" cannot evade
	// video_read tool stripping or input_video_reference expansion.
	var decoded any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}

func matchStagedServerVideoReference(obj gjson.Result, recordsByID map[string]*videoFileRecord) (*videoFileRecord, bool) {
	if !obj.IsObject() {
		return nil, false
	}
	typ := strings.ToLower(strings.TrimSpace(obj.Get("type").String()))
	if typ != "input_video_reference" {
		return nil, false
	}
	execution := strings.ToLower(strings.TrimSpace(obj.Get("execution").String()))
	if execution != "server" {
		return nil, false
	}
	fileID := strings.TrimSpace(obj.Get("file_id").String())
	if fileID == "" {
		return nil, false
	}
	rec, ok := recordsByID[fileID]
	return rec, ok
}

func buildVideoBridgeContentPartsWithBudgetAndOptions(rec *videoFileRecord, artifacts *openaivideo.ExtractedVideoArtifacts, budgetBytes int64, opts OpenAIVideoLocalRouteOptions) ([]map[string]any, int64, bool, bool) {
	if budgetBytes <= 0 {
		return nil, 0, false, false
	}

	safeName := "video.mp4"
	if rec != nil {
		if cleaned := rec.Filename; cleaned != "" && cleaned != "file" {
			safeName = cleaned
		}
	}
	attachAudio := !opts.OmitAudio && artifacts.HasAudio && len(artifacts.AudioMP3) > 0
	audioDropped := opts.OmitAudio && (artifacts.Probe.HasAudio || artifacts.HasAudio)
	audioStatus := "none"
	switch {
	case attachAudio:
		audioStatus = fmt.Sprintf("present (%.1fs mono 16kHz MP3 attached)", artifacts.AudioDurationSec)
	case audioDropped:
		audioStatus = fmt.Sprintf("omitted (%s)", resolveVideoBridgeAudioNotice(opts.AudioOmitNotice))
	}
	metaText := fmt.Sprintf(
		"[Video metadata] filename=%s, duration=%.1fs, resolution=%dx%d, extracted_frames=%d, audio=%s. Sampled frames follow in chronological order with timestamps.",
		safeName,
		artifacts.Probe.DurationSec,
		artifacts.Probe.Width,
		artifacts.Probe.Height,
		len(artifacts.Frames),
		audioStatus,
	)

	// Pre-flight size check BEFORE allocating base64 strings (CWE-770).
	const (
		inputTextJSONOverhead  = int64(36)
		inputImageJSONOverhead = int64(68)
		inputAudioJSONOverhead = int64(68)
	)
	estimated := int64(len(metaText)) + inputTextJSONOverhead
	if estimated > budgetBytes {
		return nil, estimated, audioDropped, false
	}
	for _, frame := range artifacts.Frames {
		frameCost := int64(len(frame.Label)) + inputTextJSONOverhead + int64(base64.StdEncoding.EncodedLen(len(frame.JPEG))) + inputImageJSONOverhead
		if frameCost > budgetBytes-estimated {
			return nil, budgetBytes + 1, audioDropped, false
		}
		estimated += frameCost
	}
	if attachAudio {
		audioCost := int64(base64.StdEncoding.EncodedLen(len(artifacts.AudioMP3))) + inputAudioJSONOverhead
		if audioCost > budgetBytes-estimated {
			return nil, budgetBytes + 1, audioDropped, false
		}
		estimated += audioCost
	}

	partsCap := 1 + len(artifacts.Frames)*2
	if attachAudio {
		partsCap++
	}
	parts := make([]map[string]any, 0, partsCap)
	parts = append(parts, map[string]any{
		"type": "input_text",
		"text": metaText,
	})

	for _, frame := range artifacts.Frames {
		parts = append(parts, map[string]any{
			"type": "input_text",
			"text": frame.Label,
		})
		parts = append(parts, map[string]any{
			"type":      "input_image",
			"image_url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(frame.JPEG),
		})
	}

	if attachAudio {
		parts = append(parts, map[string]any{
			"type":      "input_audio",
			"audio_url": "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(artifacts.AudioMP3),
		})
	}

	return parts, estimated, audioDropped, true
}

type VideoRoutingError struct {
	Status            int
	Code              string
	Message           string
	Cause             error
	RetryAfterSeconds int
}

func (e *VideoRoutingError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *VideoRoutingError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

type videoFileRecord struct{ FileID, Filename string }

func isStrippableServerVideoReadTool(tool gjson.Result) bool {
	if !tool.IsObject() {
		return false
	}
	typ := strings.ToLower(strings.TrimSpace(tool.Get("type").String()))
	if typ != "video_read" {
		return false
	}
	execMode := strings.ToLower(strings.TrimSpace(tool.Get("execution").String()))
	return execMode == "server" || execMode == ""
}

func videoBodyHasEscape(b []byte) bool { return bytes.Contains(b, []byte{92, 'u'}) }
func WithOpenAISIWCRequiredCapabilityMask(ctx context.Context, mask OpenAISIWCCapabilityMask) context.Context {
	r := siwcRequestFromContext(ctx)
	r.mask |= mask
	return context.WithValue(ctx, siwcRequestKey{}, r)
}
func WithoutOpenAISIWCCapabilityMask(ctx context.Context, mask OpenAISIWCCapabilityMask) context.Context {
	r := siwcRequestFromContext(ctx)
	r.mask &^= mask
	return context.WithValue(ctx, siwcRequestKey{}, r)
}

type videoMediaFloorKey struct{}

func WithReplacedMediaInputTokenFloor(ctx context.Context, floor int) context.Context {
	return context.WithValue(ctx, videoMediaFloorKey{}, floor)
}
func MediaInputTokenFloorFromContext(ctx context.Context) int {
	if ctx == nil {
		return 0
	}
	v, _ := ctx.Value(videoMediaFloorKey{}).(int)
	return v
}
func (s *OpenAIGatewayService) VideoBridgeDisableAudio() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.VideoBridgeDisableAudio
}
func (s *OpenAIGatewayService) VideoBridgeDropAudioOnUnsupported() bool {
	return s == nil || s.cfg == nil || s.cfg.Gateway.VideoBridgeDropAudioOnUnsupported
}
func (s *OpenAIGatewayService) rememberVideoAudioRejection(account *Account, status int, body []byte) {
	if s == nil || account == nil || account.ID <= 0 || account.Platform != PlatformOpenAI || !IsOpenAIVideoBridgeUnsupportedAudioError(status, body) {
		return
	}
	s.initOpenAISchedulerRuntime()
	s.openaiAccountStats.siwc.record(siwcRestriction{account.ID, OpenAISIWCCapabilityAudio}, time.Now())
}
func (s *OpenAIGatewayService) AccountHasAudioVideoUnsupported(ctx context.Context, account *Account) bool {
	if s == nil || account == nil || account.Platform != PlatformOpenAI {
		return false
	}
	s.initOpenAISchedulerRuntime()
	cache := &s.openaiAccountStats.siwc
	cache.mu.RLock()
	defer cache.mu.RUnlock()
	return time.Now().Before(cache.expiry[siwcRestriction{account.ID, OpenAISIWCCapabilityAudio}])
}

// VideoBridgeMode only controls the additional processing routes. Never make
// enabled local processing imply permission to send the raw file upstream.
func (s *OpenAIGatewayService) VideoBridgeMode() string {
	if s == nil || s.cfg == nil || !s.cfg.Gateway.VideoBridgeEnabled {
		return "off"
	}
	switch m := s.cfg.Gateway.VideoBridgeMode; m {
	case "":
		return "auto"
	case "disabled":
		return "off"
	default:
		return m
	}
}
func (s *OpenAIGatewayService) LocalVideoAllowed(ctx context.Context, key *APIKey) bool {
	switch s.VideoBridgeMode() {
	case "auto", "local", "local_ffmpeg", "agentic_ffmpeg":
	default:
		return false
	}
	if key == nil || ctx.Err() != nil || key.Group != nil && key.Group.Platform != PlatformOpenAI && key.Group.Platform != PlatformComposite {
		return false
	}
	if s.channelService != nil && key.GroupID != nil {
		ch, err := s.channelService.GetChannelForGroupStrict(ctx, *key.GroupID)
		if err != nil {
			return false
		}
		if override := ch.CodexVideoReadBridgeOverride(PlatformOpenAI); override != nil {
			return *override
		}
	}
	return true
}
func (s *OpenAIGatewayService) VideoStagingEnabled(ctx context.Context, key *APIKey) bool {
	return s.LocalVideoAllowed(ctx, key) || s.IsCodexVideoReadBridgeEnabledForAPIKey(ctx, key)
}
func (s *OpenAIGatewayService) VideoAccountAllowed(account *Account, upstream bool) bool {
	if account == nil || account.Platform != PlatformOpenAI {
		return false
	}
	if !upstream {
		override := account.CodexVideoReadBridgeOverride()
		return override == nil || *override
	}
	switch s.VideoBridgeMode() {
	case "upstream_relay":
		return account.Type == AccountTypeAPIKey
	case "oauth_mcp":
		return account.Type == AccountTypeOAuth
	}
	return true
}
func (s *OpenAIGatewayService) PreferLocalVideo(ctx context.Context, key *APIKey, model string, stream bool) bool {
	if !s.LocalVideoAllowed(ctx, key) {
		return false
	}
	if stream || s.VideoBridgeMode() != "auto" || s.VideoBridgeDisableAudio() {
		return true
	}
	accounts, err := s.listPersistentOpenAIVideoCandidates(ctx, key.GroupID)
	if err != nil {
		return true
	}
	for i := range accounts {
		a := &accounts[i]
		if a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityCodexVideoRead) && openAIVideoReadAccountBridgeVetoReason(ctx, s, key.GroupID, a) == "" && !isOpenAIVideoReadModelUnsupportedForAccount(ctx, s.channelService, key.GroupID, a, model) {
			return false
		}
	}
	return true
}

// VideoPlan lives for one logical request across HK account selection attempts.
type VideoPlan struct {
	Body         []byte
	Agentic      *OpenAIVideoAgenticSession
	Client       *ClientVideoBridgeInboundResult
	Original     []byte
	MediaFloor   int
	AudioParts   []OpenAIVideoBridgeAudioPartRef
	FrameCount   int
	AudioRetried bool
}

func (p *VideoPlan) Close() {
	if p != nil && p.Agentic != nil {
		_ = p.Agentic.Close()
	}
}
func (p *VideoPlan) HasAudio() bool {
	return len(p.AudioParts) > 0 || p.Client != nil && p.Client.HasAudio
}
func (s *OpenAIGatewayService) PrepareVideoPlan(ctx context.Context, body []byte, client bool) (*VideoPlan, error) {
	omit := s.VideoBridgeDisableAudio()
	opts := OpenAIVideoLocalRouteOptions{OmitAudio: omit, AudioOmitNotice: VideoBridgeAudioDisabledNotice}
	if client {
		if s.VideoBridgeMode() == "off" || int64(len(body)) > MaxClientVideoBridgeBodyBytes {
			return nil, openaivideo.ErrUnsupported
		}
		// The client never gets to resolve or relay a gateway-staged file.
		if ExtractOpenAISIWCRequiredCapabilities(body)&OpenAISIWCCapabilityServerVideoRead != 0 {
			return nil, openaivideo.ErrUnsupported
		}
		translated, err := TranslateInboundClientVideoReadRequestWithOptions(body, ClientVideoBridgeTranslateOptions(opts))
		if err != nil {
			return nil, err
		}
		if err := moderateVideoBody(ctx, translated.TranslatedBody); err != nil {
			return nil, err
		}
		return &VideoPlan{Body: translated.TranslatedBody, Client: translated, Original: body, MediaFloor: translated.MediaInputTokenFloor}, nil
	}
	data := openaivideo.File(ctx)
	rec := &videoFileRecord{FileID: openaivideo.FileID(ctx), Filename: openaivideo.FileName(ctx)}
	if len(data) == 0 || s.VideoBridgeMode() == "off" {
		return nil, openaivideo.ErrUnsupported
	}
	id, matched, err := openaivideo.LocalReference(body)
	if !matched || err != nil || id != rec.FileID {
		return nil, openaivideo.ErrUnsupported
	}
	cfg := s.cfg.Gateway
	bridge := s.VideoStore().LocalBridge(openaivideo.FFmpegBridgeConfig{FFmpegPath: cfg.VideoBridgeFFmpegPath, FFprobePath: cfg.VideoBridgeFFprobePath, BwrapPath: cfg.VideoBridgeBwrapPath, TempDir: cfg.VideoBridgeTempDir, MaxConcurrency: cfg.VideoBridgeMaxConcurrency, MaxInputBytes: openaivideo.DefaultMaxFileBytes})
	if bridge == nil || !bridge.Available() {
		return nil, openaivideo.ErrVideoBridgeUnavailable
	}
	job, err := bridge.PrepareJobFromStream(ctx, int64(len(data)), func(ctx context.Context, w io.Writer) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := w.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	probe := job.Probe()
	if cfg.VideoBridgeMode == "agentic_ffmpeg" || s.VideoBridgeMode() == "auto" && probe.DurationSec > openAIVideoAgenticDurationThresh {
		initial, err := PrepareAgenticVideoInitialRequestWithOptions(body, rec, probe, opts)
		if err != nil {
			_ = job.Close()
			return nil, err
		}
		return &VideoPlan{Body: initial, Agentic: &OpenAIVideoAgenticSession{Extractor: &preparedJobSegmentExtractor{job: job, fileID: id, filename: rec.Filename}, InitialBody: initial, OriginalRaw: body, HasAudio: probe.HasAudio && !omit, AudioDisabled: omit, AudioOmitNotice: opts.AudioOmitNotice}}, nil
	}
	art, err := job.ExtractSinglePassWithOptions(ctx, "", !omit)
	if err != nil {
		return nil, err
	}
	return expandVideo(ctx, body, rec, art, opts)
}
func expandVideo(ctx context.Context, body []byte, rec *videoFileRecord, art *openaivideo.ExtractedVideoArtifacts, opts OpenAIVideoLocalRouteOptions) (*VideoPlan, error) {
	body, err := normalizeVideoBridgeJSONBody(body)
	if err != nil {
		return nil, err
	}
	parts, _, _, ok := buildVideoBridgeContentPartsWithBudgetAndOptions(rec, art, DefaultOpenAIVideoBridgeMaxExpandedBodyBytes-int64(len(body)), opts)
	if !ok {
		return nil, openaivideo.ErrVideoExpandedBodyTooLarge
	}
	if err := moderateVideoParts(ctx, parts); err != nil {
		return nil, err
	}
	hasAudio := !opts.OmitAudio && art.HasAudio && len(art.AudioMP3) > 0
	for i, m := range gjson.GetBytes(body, "input").Array() {
		content := m.Get("content").Array()
		for j, part := range content {
			if part.Get("type").String() != "input_video_reference" || part.Get("file_id").String() != rec.FileID {
				continue
			}
			expanded := make([]any, 0, len(content)+len(parts))
			for k, c := range content {
				if k == j {
					for _, p := range parts {
						expanded = append(expanded, p)
					}
				} else {
					expanded = append(expanded, json.RawMessage(c.Raw))
				}
			}
			out, err := sjson.SetBytes(body, fmt.Sprintf("input.%d.content", i), expanded)
			if err != nil {
				return nil, err
			}
			out, err = sjson.DeleteBytes(out, "tools")
			if err != nil {
				return nil, err
			}
			if int64(len(out)) > DefaultOpenAIVideoBridgeMaxExpandedBodyBytes {
				return nil, openaivideo.ErrVideoExpandedBodyTooLarge
			}
			plan := &VideoPlan{Body: out, FrameCount: len(art.Frames), MediaFloor: ComputeVideoBridgeMediaInputTokenFloor(len(art.Frames), hasAudio, art.AudioDurationSec)}
			if hasAudio {
				plan.AudioParts = []OpenAIVideoBridgeAudioPartRef{{InputIndex: i, ContentIndex: j + len(parts) - 1, MetadataPartIndex: j}}
			}
			return plan, nil
		}
	}
	return nil, openaivideo.ErrUnsupported
}
func moderateVideoParts(ctx context.Context, parts []map[string]any) error {
	var frames []string
	for _, p := range parts {
		if url, ok := p["image_url"].(string); ok {
			frames = append(frames, url)
		}
	}
	return openaivideo.ModerateFrames(ctx, frames)
}
func moderateVideoBody(ctx context.Context, body []byte) error {
	var frames []string
	for _, m := range gjson.GetBytes(body, "input").Array() {
		for _, part := range m.Get("content").Array() {
			if part.Get("type").String() == "input_image" {
				frames = append(frames, part.Get("image_url").String())
			}
		}
	}
	return openaivideo.ModerateFrames(ctx, frames)
}
