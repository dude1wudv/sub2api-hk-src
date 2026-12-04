package service

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/util/urlvalidator"
)

var monitorSafeDialContext = urlvalidator.NewSafeDialContext(urlvalidator.OutboundPolicy{
	AllowPrivate:      false,
	AllowInsecureHTTP: false,
})

// isBlockedHostname 判断 hostname 是否命中黑名单。
func isBlockedHostname(hostname string) bool {
	if strings.TrimSpace(hostname) == "" {
		return true
	}
	return urlvalidator.IsBlockedHost(hostname)
}

// isPrivateIP 判断 IP 是否落在禁止段（loopback/RFC1918/link-local/ULA/benchmark/multicast 等）。
func isPrivateIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return !urlvalidator.IsPublicNetIP(ip)
}

// isPrivateOrLoopbackHost 解析 hostname 的所有 A/AAAA 记录，
// 任一 IP 落在私网/loopback/保留段即认为不安全。
func isPrivateOrLoopbackHost(ctx context.Context, hostname string) (bool, error) {
	if isBlockedHostname(hostname) {
		return true, nil
	}
	if ip := net.ParseIP(strings.TrimSpace(hostname)); ip != nil {
		return isPrivateIP(ip), nil
	}
	err := urlvalidator.ValidateOutboundHost(ctx, hostname, false)
	if err == nil {
		return false, nil
	}
	if errors.Is(err, urlvalidator.ErrOutboundDNSLookupFailed) {
		return false, err
	}
	return true, nil
}

// safeDialContext 在真实 dial 前再次校验目标 IP，防止 DNS rebinding。
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return monitorSafeDialContext(ctx, network, address)
}
