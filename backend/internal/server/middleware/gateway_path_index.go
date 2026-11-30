package middleware

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

type gatewayRoutePattern struct {
	method   string
	segments []string
}

const (
	maxGatewayPrefixDepth       = 4
	maxGatewayVersionFamilyStep = 2
	maxGatewayVersionSegments   = 16
	maxGatewayCleanPathBytes    = 2048
)

var gatewayBusinessPathPrefixes = []string{
	"/v1/",
	"/v1beta/",
	"/anthropic/",
	"/antigravity/",
	"/backend-api/codex/",
	"/api/v3/",
}

var gatewayBusinessRootPaths = []string{
	"/responses",
	"/alpha/search",
	"/models",
	"/messages",
	"/messages/count_tokens",
	"/chat/completions",
	"/embeddings",
	"/images/generations",
	"/images/edits",
	"/images/tasks",
	"/images/batches",
	"/videos",
	"/files",
	"/tts",
	"/stt",
	"/custom-voices",
	"/realtime",
	"/web_search",
	"/x_search",
	"/live",
	"/systemone",
}

func isGatewayBusinessPath(path string) bool {
	if path == "" {
		return false
	}
	for _, prefix := range gatewayBusinessPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	trimmed := strings.TrimSuffix(path, "/")
	for _, prefix := range gatewayBusinessPathPrefixes {
		if trimmed == strings.TrimSuffix(prefix, "/") {
			return true
		}
	}
	for _, root := range gatewayBusinessRootPaths {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

var gatewayEndpointSegments = map[string]bool{
	"messages":       true,
	"count_tokens":   true,
	"responses":      true,
	"chat":           true,
	"completions":    true,
	"embeddings":     true,
	"models":         true,
	"images":         true,
	"videos":         true,
	"files":          true,
	"usage":          true,
	"billing":        true,
	"key":            true,
	"groups":         true,
	"account":        true,
	"realtime":       true,
	"live":           true,
	"tts":            true,
	"stt":            true,
	"custom-voices":  true,
	"web_search":     true,
	"x_search":       true,
	"alpha":          true,
	"tools":          true,
	"systemone":      true,
	"generations":    true,
	"edits":          true,
	"extensions":     true,
	"tasks":          true,
	"batches":        true,
	"contents":       true,
	"cachedContents": true,
	"calls":          true,
	"search":         true,
	"fetch":          true,
	"asr":            true,
	"ocr":            true,
}

func isGatewayRouteSegments(segments []string) bool {
	for _, segment := range segments {
		if strings.HasPrefix(segment, ":") || strings.HasPrefix(segment, "*") {
			continue
		}
		if gatewayEndpointSegments[segment] {
			return true
		}
	}
	return false
}

type gatewayRouteIndex struct {
	routes            []gatewayRoutePattern
	versionPrefix     map[string]int
	prefixSegments    map[string]bool
	versionlessPrefix map[string]map[string]bool
	versionedPrefix   map[string]map[string]bool
	versionlessFamily map[string]bool
}

func newGatewayRouteIndex(router *gin.Engine) gatewayRouteIndex {
	index := gatewayRouteIndex{
		versionPrefix:     make(map[string]int),
		prefixSegments:    make(map[string]bool),
		versionlessPrefix: make(map[string]map[string]bool),
		versionedPrefix:   make(map[string]map[string]bool),
	}
	if router == nil {
		return index
	}
	for _, route := range router.Routes() {
		if route.Method == http.MethodHead {
			continue
		}
		if !isGatewayBusinessPath(route.Path) {
			continue
		}
		segments := splitGatewayPathSegments(route.Path)
		if len(segments) == 0 || !isGatewayRouteSegments(segments) {
			continue
		}
		index.routes = append(index.routes, gatewayRoutePattern{method: route.Method, segments: segments})
		index.collectPrefixSegments(segments)
		index.collectVersionTemplates(segments)
		if len(segments) >= 2 && isGatewayVersionSegment(segments[len(segments)-2]) {
			index.versionPrefix[strings.Join(segments[:len(segments)-2], "/")]++
		}
	}
	index.versionlessFamily = index.gatewayVersionlessPrefixes()
	return index
}

func (idx gatewayRouteIndex) collectVersionTemplates(segments []string) {
	versionAt := -1
	for i, segment := range segments {
		if isGatewayVersionSegment(segment) {
			versionAt = i
			break
		}
		if strings.ContainsAny(segment, ":*") || gatewayEndpointSegments[segment] || i == len(segments)-1 {
			break
		}
	}
	if versionAt >= 0 {
		family := strings.Join(segments[:versionAt+1], "/")
		registerGatewayTemplate(idx.versionedPrefix, family, segments[versionAt+1:])
		return
	}
	endpointAt := -1
	for i, segment := range segments {
		if strings.ContainsAny(segment, ":*") {
			break
		}
		if gatewayEndpointSegments[segment] {
			endpointAt = i
			break
		}
	}
	if endpointAt <= 0 {
		return
	}
	registerGatewayTemplate(idx.versionlessPrefix, strings.Join(segments[:endpointAt], "/"), segments[endpointAt:])
}

func registerGatewayTemplate(target map[string]map[string]bool, family string, tail []string) {
	if family == "" || len(tail) == 0 {
		return
	}
	templates, ok := target[family]
	if !ok {
		templates = make(map[string]bool)
		target[family] = templates
	}
	templates[strings.Join(tail, "/")] = true
}

func (idx gatewayRouteIndex) collectPrefixSegments(segments []string) {
	for i, segment := range segments {
		if i >= maxGatewayPrefixDepth {
			return
		}
		if strings.ContainsAny(segment, ":*") || gatewayEndpointSegments[segment] || i == len(segments)-1 {
			return
		}
		idx.prefixSegments[segment] = true
	}
}

func splitGatewayPathSegments(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func (idx gatewayRouteIndex) isRootBareGatewayPath(path string) bool {
	segments := splitGatewayPathSegments(path)
	if len(segments) == 0 || isGatewayVersionSegment(segments[0]) {
		return false
	}
	if idx.prefixSegments[segments[0]] {
		return false
	}
	if gatewayEndpointSegments[segments[len(segments)-1]] {
		return true
	}
	return len(segments) >= 2 && gatewayEndpointSegments[segments[len(segments)-2]]
}

func matchGatewayRoute(index gatewayRouteIndex, method, path string) bool {
	if path == "/" {
		return false
	}
	return matchGatewayRouteParts(index, method, splitGatewayPathSegments(path))
}

func matchGatewayRouteParts(index gatewayRouteIndex, method string, actual []string) bool {
	if len(actual) == 0 {
		return false
	}
	for _, pattern := range index.routes {
		if pattern.method != method {
			continue
		}
		if matchGatewayRouteSegments(pattern.segments, actual) {
			return true
		}
	}
	return false
}

func matchGatewayRouteSegments(pattern, actual []string) bool {
	for i, segment := range pattern {
		if strings.HasPrefix(segment, "*") {
			return len(actual) > i
		}
		if i >= len(actual) {
			return false
		}
		if strings.HasPrefix(segment, ":") {
			continue
		}
		if segment != actual[i] {
			return false
		}
	}
	return len(actual) == len(pattern)
}

func gatewayVersionFamilies(rest string) []string {
	segments := splitGatewayPathSegments(rest)
	families := make([]string, 0, maxGatewayVersionFamilyStep)
	seen := make(map[string]bool, maxGatewayVersionFamilyStep)
	for _, segment := range segments {
		if !isGatewayVersionSegment(segment) || seen[segment] {
			continue
		}
		seen[segment] = true
		families = append(families, segment)
		if len(families) == maxGatewayVersionFamilyStep {
			break
		}
	}
	return families
}

func (idx gatewayRouteIndex) canonicalGatewayPath(method, path string) (gatewayPathAliasInfo, bool) {
	segments := splitGatewayPathSegments(path)
	if len(segments) == 0 {
		return gatewayPathAliasInfo{}, false
	}
	versionSegments := countGatewayVersionSegments(segments)
	if versionSegments == 0 {
		return idx.gatewayMissingVersionPath(method, path)
	}
	if versionSegments > maxGatewayVersionSegments {
		return gatewayPathAliasInfo{}, false
	}

	if info, ok := idx.stripGatewayVersionPath(method, segments); ok {
		return info, true
	}
	if diagnostic, ok := unmatchedDuplicateVersionInfo(segments); ok {
		return diagnostic, false
	}

	return idx.gatewayMissingVersionPath(method, path)
}

func collapseGatewaySlashes(path string) string {
	if len(path) < 2 || len(path) > maxGatewayCleanPathBytes {
		return path
	}
	if !strings.Contains(path, "//") && !strings.HasSuffix(path, "/") {
		return path
	}
	cleaned := make([]byte, 0, len(path))
	previousSlash := false
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c == '/' {
			if previousSlash {
				continue
			}
			previousSlash = true
		} else {
			previousSlash = false
		}
		cleaned = append(cleaned, c)
	}
	if len(cleaned) > 1 && cleaned[len(cleaned)-1] == '/' {
		cleaned = cleaned[:len(cleaned)-1]
	}
	return string(cleaned)
}

func (idx gatewayRouteIndex) canonicalCleanedGatewayPath(method, path string) (gatewayPathAliasInfo, bool) {
	cleaned := collapseGatewaySlashes(path)
	if cleaned == path {
		return gatewayPathAliasInfo{}, false
	}
	if info, ok := idx.canonicalGatewayPath(method, cleaned); ok {
		info.Original = path
		return info, true
	}
	if !matchGatewayRoute(idx, method, cleaned) {
		return gatewayPathAliasInfo{}, false
	}
	segments := splitGatewayPathSegments(cleaned)
	prefix := segments
	version := ""
	for i, segment := range segments {
		if isGatewayVersionSegment(segment) {
			prefix, version = segments[:i], segment
			break
		}
	}
	if version == "" {
		prefix = nil
	}
	return gatewayPathAliasInfo{
		Original:   path,
		Normalized: cleaned,
		Rule:       PathAliasRuleCleanedSlashes,
		Prefix:     gatewayPrefixLabel(prefix),
		Version:    version,
	}, true
}

func (idx gatewayRouteIndex) gatewayVersionlessPrefixes() map[string]bool {
	prefixes := make(map[string]bool, len(idx.versionlessPrefix))
	for prefix := range idx.versionlessPrefix {
		if idx.isVersionlessPrefixFamily(prefix) {
			prefixes[prefix] = true
		}
	}
	return prefixes
}

func (idx gatewayRouteIndex) isVersionlessPrefixFamily(prefix string) bool {
	if prefix == "" || idx.versionlessFamily != nil {
		return idx.versionlessFamily[prefix]
	}
	if _, ok := idx.versionlessPrefix[prefix]; !ok {
		return false
	}
	for family := range idx.versionedPrefix {
		if family == prefix || strings.HasPrefix(family, prefix+"/") {
			return false
		}
	}
	return true
}

func gatewayTemplateMatches(templates map[string]bool, tail string) bool {
	actual := splitGatewayPathSegments(tail)
	if len(actual) == 0 {
		return false
	}
	for template := range templates {
		if matchGatewayRouteSegments(splitGatewayPathSegments(template), actual) {
			return true
		}
	}
	return false
}

func (idx gatewayRouteIndex) gatewayCanonicalMissingVersionPath(method, path string) (gatewayPathAliasInfo, bool) {
	segments := splitGatewayPathSegments(path)
	if len(segments) == 0 || pathHasVersionSegment(segments) {
		return gatewayPathAliasInfo{}, false
	}
	if matchGatewayRoute(idx, method, path) {
		return gatewayPathAliasInfo{}, false
	}
	matched := make([]gatewayPathAliasInfo, 0, len(idx.versionedPrefix))
	for versionFamily, templates := range idx.versionedPrefix {
		versionSegments := splitGatewayPathSegments(versionFamily)
		if len(versionSegments) < 2 {
			continue
		}
		prefixText := strings.Join(versionSegments[:len(versionSegments)-1], "/")
		versionText := versionSegments[len(versionSegments)-1]
		prefixSegments := splitGatewayPathSegments(prefixText)
		if len(prefixSegments) == 0 || len(segments) <= len(prefixSegments) {
			continue
		}
		if strings.Join(segments[:len(prefixSegments)], "/") != prefixText {
			continue
		}
		tail := strings.Join(segments[len(prefixSegments):], "/")
		if !gatewayTemplateMatches(templates, tail) {
			continue
		}
		normalized := "/" + versionFamily + "/" + tail
		if isExcludedBareGatewayPath(normalized) || !matchGatewayRoute(idx, method, normalized) {
			continue
		}
		matched = append(matched, gatewayPathAliasInfo{
			Original:   path,
			Normalized: normalized,
			Rule:       PathAliasRuleMissingVersionPrefix,
			Prefix:     gatewayPrefixLabel(prefixSegments),
			Version:    versionText,
		})
	}
	if len(matched) != 1 {
		return gatewayPathAliasInfo{}, false
	}
	return matched[0], true
}

func (idx gatewayRouteIndex) gatewayMissingVersionPath(method, path string) (gatewayPathAliasInfo, bool) {
	segments := splitGatewayPathSegments(path)
	if len(segments) == 0 || pathHasVersionSegment(segments) {
		return gatewayPathAliasInfo{}, false
	}
	if !idx.isRootBareGatewayPath(path) && matchGatewayRoute(idx, method, path) {
		return gatewayPathAliasInfo{}, false
	}
	if info, ok := idx.gatewayCanonicalMissingVersionPath(method, path); ok {
		return info, true
	}
	if idx.isRootBareGatewayPath(path) {
		// 仅在原路径没有直接命中或需要补齐到规范 /v1 路由时插入版本段。
		if matchGatewayRoute(idx, method, path) {
			return gatewayPathAliasInfo{}, false
		}
		if relocated, ok := idx.insertVersionAt(method, path, segments, 0); ok {
			return relocated, true
		}
		return gatewayPathAliasInfo{}, false
	}
	return gatewayPathAliasInfo{}, false
}

func (idx gatewayRouteIndex) insertVersionAt(method, path string, segments []string, cut int) (gatewayPathAliasInfo, bool) {
	headSegments := segments[:cut]
	tailSegments := segments[cut:]
	if len(tailSegments) == 0 {
		return gatewayPathAliasInfo{}, false
	}
	families := append([]string{gatewayVersionSegmentPrefix}, gatewayVersionFamilies("/"+strings.Join(tailSegments, "/"))...)
	for _, family := range families {
		candidate := "/" + strings.Join(append(append(append([]string{}, headSegments...), family), tailSegments...), "/")
		if isExcludedBareGatewayPath(candidate) || !matchGatewayRoute(idx, method, candidate) {
			continue
		}
		return gatewayPathAliasInfo{
			Original:   path,
			Normalized: candidate,
			Rule:       PathAliasRuleMissingVersionPrefix,
			Prefix:     gatewayPrefixLabel(headSegments),
			Version:    family,
		}, true
	}
	return gatewayPathAliasInfo{}, false
}

func gatewayPrefixLabel(headSegments []string) string {
	if len(headSegments) == 0 {
		return ""
	}
	return "/" + strings.Join(headSegments, "/")
}

func countGatewayVersionSegments(segments []string) int {
	count := 0
	for _, segment := range segments {
		if isGatewayVersionSegment(segment) {
			count++
		}
	}
	return count
}

func pathHasVersionSegment(segments []string) bool {
	for _, segment := range segments {
		if isGatewayVersionSegment(segment) {
			return true
		}
	}
	return false
}

func isVersionRootedGatewayPath(path string) bool {
	segments := splitGatewayPathSegments(path)
	if len(segments) == 0 {
		return false
	}
	return isGatewayVersionSegment(segments[0])
}

func gatewayUnmatchedDiagnostic(info gatewayPathAliasInfo) bool {
	if info.Rule != PathAliasRuleDuplicateVersionPrefix {
		return false
	}
	return isVersionRootedGatewayPath(info.Normalized)
}

func supportedGatewayPrefixes(index gatewayRouteIndex) []string {
	prefixes := make([]string, 0, len(index.prefixSegments))
	for segment := range index.prefixSegments {
		prefixes = append(prefixes, segment)
	}
	sort.Strings(prefixes)
	return prefixes
}

func gatewayIndexDebugString(index gatewayRouteIndex) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "gateway routes=%d prefix segments=%v\n", len(index.routes), supportedGatewayPrefixes(index))
	versionRoots := make([]string, 0, len(index.versionPrefix))
	for key := range index.versionPrefix {
		versionRoots = append(versionRoots, key)
	}
	sort.Strings(versionRoots)
	fmt.Fprintf(&builder, "version roots=%v", versionRoots)
	return builder.String()
}
