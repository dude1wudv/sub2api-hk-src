package service

import "github.com/gin-gonic/gin"

const probeOptionsKey = "scheduledProbeOptions"

type scheduledProbeOptions struct {
	effort string
	tokens int
}

func probeOptions(c *gin.Context) scheduledProbeOptions {
	v, _ := c.Get(probeOptionsKey)
	opts, _ := v.(scheduledProbeOptions)
	return opts
}

// Only the scheduled runner sets options. Zero values leave provider defaults intact.
func (o scheduledProbeOptions) apply(payload map[string]any, protocol string) map[string]any {
	var limit string
	switch protocol {
	case APIProtocolChatCompletions:
		limit = "max_completion_tokens"
		if o.effort != "" {
			payload["reasoning_effort"] = o.effort
		}
	case APIProtocolResponses:
		limit = "max_output_tokens"
		if o.effort != "" {
			payload["reasoning"] = map[string]any{"effort": o.effort}
		}
	case APIProtocolAnthropic:
		limit = "max_tokens"
		if o.effort != "" {
			payload["output_config"] = map[string]any{"effort": o.effort}
		}
	default:
		return payload
	}
	if o.tokens > 0 {
		payload[limit] = o.tokens
	}
	return payload
}
