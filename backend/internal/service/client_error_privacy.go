package service

import (
	"github.com/Wei-Shaw/sub2api/internal/util/clientprivacy"
)

// ClientUpstreamErrorMessage removes relay correlation suffixes and private diagnostics
// only at client write boundaries while preserving official vendor documentation URLs.
func ClientUpstreamErrorMessage(message string) string {
	if !IsUpstreamErrorPrivacyEnabled() {
		return message
	}
	return clientprivacy.Text(clientprivacy.ErrorMessage(message))
}
