package service

import (
	"crypto/sha256"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// Preserve client-supplied Anthropic identifiers. The upstream request builder
// syncs an existing X-Claude-Code-Session-Id from metadata.user_id.
func withClaudeChatSessionFallback(c *gin.Context, body []byte) []byte {
	session := explicitOpenAIHeaderSessionID(c)
	if session == "" || c.GetHeader("X-Claude-Code-Session-Id") != "" {
		return body
	}
	keyID := getAPIKeyIDFromContext(c)
	if keyID <= 0 || gjson.GetBytes(body, "metadata.user_id").Exists() {
		return body
	}

	// Keep the device stable per API key and scope each conversation to that key.
	scope := fmt.Sprintf("claude-chat:%d", keyID)
	deviceID := fmt.Sprintf("%x", sha256.Sum256([]byte(scope)))
	sessionID := generateSessionUUID(scope + ":" + session)
	userID := FormatMetadataUserID(deviceID, "", sessionID, NewMetadataFormatMinVersion)
	out, err := sjson.SetBytes(body, "metadata.user_id", userID)
	if err != nil {
		return body
	}
	return out
}
