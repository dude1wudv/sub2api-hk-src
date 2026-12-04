package service

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const (
	// APIKeyHashHexLen is the fixed SHA-256 hex digest length for api_keys.key_hash / api_key_hashes.key_hash.
	APIKeyHashHexLen = 64
	// APIKeyDisplayPrefixLen is the persisted non-secret display prefix length (e.g. "sk-xxxxx").
	APIKeyDisplayPrefixLen = 8
	// apiKeyDisplayMinPlaintextLen avoids exposing most of a short key as its display prefix.
	apiKeyDisplayMinPlaintextLen = 13
	apiKeyMaskSuffix             = "****"
)

// HashAPIKey returns the lowercase SHA-256 hex digest of an API key plaintext.
func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// APIKeyPrefixFromPlaintext extracts the non-secret display prefix (first 8 chars for keys >= 13 chars).
func APIKeyPrefixFromPlaintext(key string) string {
	if len(key) < apiKeyDisplayMinPlaintextLen {
		return ""
	}
	return key[:APIKeyDisplayPrefixLen]
}

// MaskAPIKeyPrefix turns a stored prefix into a masked display string (never returns plaintext).
func MaskAPIKeyPrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return apiKeyMaskSuffix
	}
	return prefix + "..." + apiKeyMaskSuffix
}

// IsAPIKeyHash reports whether value looks like a 64-char hex SHA-256 digest.
func IsAPIKeyHash(value string) bool {
	if len(value) != APIKeyHashHexLen {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return true
}
