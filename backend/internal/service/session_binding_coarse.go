package service

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"strings"
)

const (
	SessionBindingModeStrict = "strict"
	SessionBindingModeLoose  = "loose"
	SessionBindingModeOff    = "off"
)

const coarseFieldSep = "|"

type coarseFingerprint struct {
	browser string // 浏览器/客户端家族（如 chrome、safari、wechat、curl）
	os      string // 操作系统家族（如 windows、android、ios、macos、linux）
	family  string // IP 家族：4、6，0 表示无法解析
	ipHash  string // IP 网段（IPv4 /24、IPv6 /64）短哈希
}

func (c coarseFingerprint) String() string {
	return strings.Join([]string{c.browser, c.os, c.family, c.ipHash}, coarseFieldSep)
}

func parseCoarseFingerprint(raw string) (coarseFingerprint, bool) {
	parts := strings.Split(raw, coarseFieldSep)
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return coarseFingerprint{}, false
	}
	return coarseFingerprint{browser: parts[0], os: parts[1], family: parts[2], ipHash: parts[3]}, true
}

func (c coarseFingerprint) matches(other coarseFingerprint) bool {
	if c.browser != other.browser || c.os != other.os {
		return false
	}
	// IP 仅在两边同家族（同 IPv4 或同 IPv6）时比网段；WiFi(IPv4) <-> 蜂窝(IPv6) 切网允许通过。
	return c.family != other.family || c.ipHash == other.ipHash
}

func (b *SessionBinding) coarse() (coarseFingerprint, bool) {
	if b == nil {
		return coarseFingerprint{}, false
	}
	rawIP := strings.TrimSpace(b.IP)
	ua := strings.TrimSpace(b.UserAgent)
	if rawIP == "" && ua == "" {
		return coarseFingerprint{}, false
	}
	browser, osFamily := coarseUserAgent(ua)
	family, ipHash := coarseIP(rawIP)
	return coarseFingerprint{browser: browser, os: osFamily, family: family, ipHash: ipHash}, true
}

// CoarseFingerprint returns the coarse client/network fingerprint string (empty if unavailable).
func (b *SessionBinding) CoarseFingerprint() string {
	c, ok := b.coarse()
	if !ok {
		return ""
	}
	return c.String()
}

// BindingMatch describes the result of comparing current request fingerprint with stored session fingerprint.
type BindingMatch int

const (
	BindingMismatch BindingMatch = iota
	BindingMatched
	BindingMatchedAcrossIPFamily
)

// Match compares the current request binding against stored exact hash and coarse fingerprint.
func (b *SessionBinding) Match(mode, storedHash, storedCoarse string) BindingMatch {
	mode = normalizeSessionBindingMode(mode)
	if mode == SessionBindingModeOff {
		return BindingMatched
	}
	current := b.Hash()
	if current == "" || storedHash == "" || current == storedHash {
		return BindingMatched
	}
	if mode != SessionBindingModeLoose || storedCoarse == "" {
		return BindingMismatch
	}
	stored, ok := parseCoarseFingerprint(storedCoarse)
	if !ok {
		return BindingMismatch
	}
	cur, ok := b.coarse()
	if !ok {
		return BindingMatched
	}
	if !stored.matches(cur) {
		return BindingMismatch
	}
	if stored.family != cur.family {
		return BindingMatchedAcrossIPFamily
	}
	return BindingMatched
}

// Matches reports whether the current request is considered the same session binding under mode.
func (b *SessionBinding) Matches(mode, storedHash, storedCoarse string) bool {
	return b.Match(mode, storedHash, storedCoarse) != BindingMismatch
}

// SameClientAndNetwork is used for refresh leeway retry: requires same browser, OS, IP family, and /24 or /64 subnet.
func (b *SessionBinding) SameClientAndNetwork(mode, storedHash, storedCoarse string) bool {
	mode = normalizeSessionBindingMode(mode)
	if mode == SessionBindingModeOff {
		return true
	}
	current := b.Hash()
	if current == "" || storedHash == "" || current == storedHash {
		return true
	}
	if mode != SessionBindingModeLoose || storedCoarse == "" {
		return false
	}
	stored, ok := parseCoarseFingerprint(storedCoarse)
	if !ok {
		return false
	}
	cur, ok := b.coarse()
	if !ok {
		return true
	}
	return stored == cur
}

// ClientFamilyMatches checks whether browser family and OS family match (ignoring IP drift).
func (b *SessionBinding) ClientFamilyMatches(storedCoarse string) bool {
	if storedCoarse == "" {
		return true
	}
	stored, ok := parseCoarseFingerprint(storedCoarse)
	if !ok {
		return false
	}
	cur, ok := b.coarse()
	if !ok {
		return true
	}
	return stored.browser == cur.browser && stored.os == cur.os
}

func normalizeSessionBindingMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case SessionBindingModeStrict:
		return SessionBindingModeStrict
	case SessionBindingModeOff:
		return SessionBindingModeOff
	default:
		return SessionBindingModeLoose
	}
}

func sessionBindingNetworkPrefix(rawIP string) string {
	parsed := net.ParseIP(strings.TrimSpace(rawIP))
	if parsed == nil {
		return strings.TrimSpace(rawIP)
	}
	if v4 := parsed.To4(); v4 != nil {
		masked := v4.Mask(net.CIDRMask(24, 32))
		return masked.String() + "/24"
	}
	v6 := parsed.To16()
	masked := v6.Mask(net.CIDRMask(64, 128))
	return masked.String() + "/64"
}

func coarseIP(raw string) (family, hash string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "0", ""
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return "0", coarseShortHash("raw:" + raw)
	}
	family = "6"
	if ip.To4() != nil {
		family = "4"
	}
	return family, coarseShortHash("ip" + family + ":" + sessionBindingNetworkPrefix(raw))
}

func coarseShortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:4])
}

var coarseBrowserMarkers = []struct{ marker, name string }{
	{"MicroMessenger/", "wechat"},
	{"MQQBrowser/", "qqbrowser"},
	{"QQBrowser/", "qqbrowser"},
	{"EdgiOS/", "edge"},
	{"EdgA/", "edge"},
	{"Edg/", "edge"},
	{"Edge/", "edge"},
	{"OPR/", "opera"},
	{"OPiOS/", "opera"},
	{"Opera", "opera"},
	{"SamsungBrowser/", "samsung"},
	{"YaBrowser/", "yandex"},
	{"Vivaldi/", "vivaldi"},
	{"UCBrowser/", "uc"},
	{"Quark/", "quark"},
	{"DingTalk", "dingtalk"},
	{"Firefox/", "firefox"},
	{"FxiOS/", "firefox"},
	{"CriOS/", "chrome"},
	{"Chromium/", "chromium"},
	{"Chrome/", "chrome"},
	{"Safari/", "safari"},
}

func coarseUserAgent(ua string) (browser, osFamily string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "none", "none"
	}
	for _, m := range coarseBrowserMarkers {
		if strings.Contains(ua, m.marker) {
			browser = m.name
			break
		}
	}
	if browser == "" {
		browser = coarseProductToken(ua)
	}
	return browser, coarseOS(ua)
}

func coarseProductToken(ua string) string {
	token := ua
	if idx := strings.IndexAny(token, " /("); idx > 0 {
		token = token[:idx]
	}
	token = strings.ToLower(strings.TrimSpace(token))
	if token == "" || len(token) > 32 {
		return "other"
	}
	return token
}

func coarseOS(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"), strings.Contains(ua, "iPod"), strings.Contains(ua, "CPU OS"):
		return "ios"
	case strings.Contains(ua, "Android"):
		return "android"
	case strings.Contains(ua, "Windows"):
		return "windows"
	case strings.Contains(ua, "CrOS"):
		return "chromeos"
	case strings.Contains(ua, "Macintosh"), strings.Contains(ua, "Mac OS X"):
		return "macos"
	case strings.Contains(ua, "Linux"), strings.Contains(ua, "X11"):
		return "linux"
	default:
		return "other"
	}
}
