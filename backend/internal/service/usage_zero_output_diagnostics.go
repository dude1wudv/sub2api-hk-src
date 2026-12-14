package service

// Preserve only the forwarding signals that existing usage columns lose.
func zeroOutputEvidence(output int, disconnected, refused bool) string {
	switch {
	case output != 0:
		return ""
	case refused:
		return "grok_safety_refusal"
	case disconnected:
		return "client_disconnect"
	default:
		return ""
	}
}

// ZeroOutputSignals is shared by individual logs and grouped usage rows.
type ZeroOutputSignals struct {
	Media            bool
	RequestType      RequestType
	Stream           bool
	WS               bool
	Evidence         string
	EstimationReason string
}

func (s ZeroOutputSignals) Reason() string {
	stream, ws := ApplyLegacyRequestFields(s.RequestType, s.Stream, s.WS)
	switch {
	case s.Media:
		return "media"
	case s.RequestType == RequestTypeCyberBlocked || s.Evidence == "grok_safety_refusal":
		return "refusal"
	case s.EstimationReason == "client_cancelled":
		return "client_cancelled"
	case (stream || ws) && s.EstimationReason == "upstream_eof":
		return "upstream_truncated"
	case s.EstimationReason == "upstream_timeout", s.EstimationReason == "upstream_error":
		return s.EstimationReason
	case s.Evidence == "client_disconnect":
		return "client_cancelled"
	default:
		return "unknown"
	}
}

func (u *UsageLog) ZeroOutputReason() string {
	if u.OutputTokens != 0 {
		return ""
	}
	return ZeroOutputSignals{
		Media:            u.ImageCount > 0 || u.ImageOutputTokens > 0 || u.VideoCount > 0,
		RequestType:      u.RequestType,
		Stream:           u.Stream,
		WS:               u.OpenAIWSMode,
		Evidence:         u.ZeroOutputEvidence,
		EstimationReason: u.UsageEstimationReason,
	}.Reason()
}
