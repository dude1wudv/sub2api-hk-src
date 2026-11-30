package middleware

import "strings"

type gatewayVersionSpec struct {
	segments []string
	family   string
}

func gatewayVersionSpecs(variant int) []gatewayVersionSpec {
	specs := []gatewayVersionSpec{
		{segments: repeatVersionSegment(gatewayVersionSegmentPrefix, variant), family: gatewayVersionSegmentPrefix},
		{segments: repeatVersionSegment(gatewayVersionSegmentPrefix+"beta", variant), family: gatewayVersionSegmentPrefix + "beta"},
	}
	if variant == 1 {
		specs = append(specs, gatewayVersionSpec{
			segments: []string{gatewayVersionSegmentPrefix, "beta"},
			family:   gatewayVersionSegmentPrefix + "beta",
		})
	}
	return specs
}

func repeatVersionSegment(segment string, count int) []string {
	repeated := make([]string, 0, count)
	for i := 0; i < count; i++ {
		repeated = append(repeated, segment)
	}
	return repeated
}

func matchGatewayVersionRun(segments []string, from int, spec gatewayVersionSpec) (int, int) {
	run := 0
	offset := from
	for offset+len(spec.segments) <= len(segments) {
		matched := true
		for i, segment := range spec.segments {
			if segments[offset+i] != segment {
				matched = false
				break
			}
		}
		if !matched {
			break
		}
		run++
		offset += len(spec.segments)
	}
	if run == 0 {
		return 0, 0
	}
	return run, offset - from
}

type gatewayStripMode int

const (
	foldToOne gatewayStripMode = iota
	stripAll
)

type gatewayStripCandidate struct {
	start   int
	end     int
	spec    gatewayVersionSpec
	run     int
	mode    gatewayStripMode
	replace []string
}

func scanVersionFamilyRun(segments []string, from int) int {
	length := 0
	for from+length < len(segments) && isGatewayVersionSegment(segments[from+length]) {
		length++
	}
	return length
}

func (idx gatewayRouteIndex) stripGatewayVersionPath(method string, segments []string) (gatewayPathAliasInfo, bool) {
	var candidates []gatewayStripCandidate
	for variant := 1; variant <= maxGatewayVersionFamilyStep; variant++ {
		for _, spec := range gatewayVersionSpecs(variant) {
			for start := 0; start < len(segments); {
				run, length := matchGatewayVersionRun(segments, start, spec)
				if run == 0 {
					start++
					continue
				}
				if run >= 2 {
					candidates = append(candidates, gatewayStripCandidate{
						start: start, end: start + length, spec: spec, run: run, mode: foldToOne,
						replace: []string{spec.family},
					})
					start += length
					continue
				}
				whole := scanVersionFamilyRun(segments, start)
				if whole != 0 && start+whole < len(segments) && !isGatewayVersionSegment(segments[start+whole]) {
					candidates = append(candidates, gatewayStripCandidate{
						start: start, end: start + whole, spec: spec, run: whole / len(spec.segments), mode: stripAll,
					})
				}
				start += max(length, whole, 1)
			}
		}
	}
	for _, candidate := range candidates {
		if candidate.mode == stripAll {
			continue
		}
		if idx.applyStripCandidate(method, segments, candidate) {
			return idx.stripInfo(segments, candidate, false), true
		}
	}
	for _, candidate := range candidates {
		if candidate.mode != stripAll {
			continue
		}
		if !idx.isVersionlessPrefixFamily(strings.Join(segments[:candidate.start], "/")) {
			continue
		}
		if candidate.end < len(segments) && isGatewayVersionSegment(segments[candidate.end]) {
			continue
		}
		if idx.applyStripCandidate(method, segments, candidate) {
			return idx.stripInfo(segments, candidate, true), true
		}
	}
	return gatewayPathAliasInfo{}, false
}

func (idx gatewayRouteIndex) applyStripCandidate(method string, segments []string, candidate gatewayStripCandidate) bool {
	normalizedSegments := make([]string, 0, len(segments))
	normalizedSegments = append(normalizedSegments, segments[:candidate.start]...)
	normalizedSegments = append(normalizedSegments, candidate.replace...)
	normalizedSegments = append(normalizedSegments, segments[candidate.end:]...)
	return matchGatewayRouteParts(idx, method, normalizedSegments)
}

func (idx gatewayRouteIndex) stripInfo(segments []string, candidate gatewayStripCandidate, versionless bool) gatewayPathAliasInfo {
	normalizedSegments := make([]string, 0, len(segments))
	normalizedSegments = append(normalizedSegments, segments[:candidate.start]...)
	normalizedSegments = append(normalizedSegments, candidate.replace...)
	normalizedSegments = append(normalizedSegments, segments[candidate.end:]...)
	prefixSegments := append(append([]string{}, segments[:candidate.start]...), candidate.spec.family)
	written := 0
	for _, segment := range segments[candidate.start:candidate.end] {
		if isGatewayVersionSegment(segment) {
			written++
		}
	}
	return gatewayPathAliasInfo{
		Original:          "/" + strings.Join(segments, "/"),
		Normalized:        "/" + strings.Join(normalizedSegments, "/"),
		Rule:              PathAliasRuleDuplicateVersionPrefix,
		Prefix:            gatewayPrefixLabel(prefixSegments),
		Version:           candidate.spec.family,
		DuplicatePrefixes: written,
		VersionlessPrefix: versionless,
	}
}

func unmatchedDuplicateVersionInfo(segments []string) (gatewayPathAliasInfo, bool) {
	specs := gatewayVersionSpecs(1)
	for start := 0; start < len(segments); start++ {
		for _, spec := range specs {
			run, length := matchGatewayVersionRun(segments, start, spec)
			if run < 2 {
				continue
			}
			folded := make([]string, 0, len(segments))
			folded = append(folded, segments[:start]...)
			folded = append(folded, spec.family)
			folded = append(folded, segments[start+length:]...)
			return gatewayPathAliasInfo{
				Original:          "/" + strings.Join(segments, "/"),
				Normalized:        "/" + strings.Join(folded, "/"),
				Rule:              PathAliasRuleDuplicateVersionPrefix,
				Prefix:            gatewayPrefixLabel(append(append([]string{}, segments[:start]...), spec.family)),
				Version:           spec.family,
				DuplicatePrefixes: run,
			}, true
		}
	}
	return gatewayPathAliasInfo{}, false
}
