package service

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

type ExternalQualitySignals map[string]ExternalQualityModelSignals
type ExternalQualityModelSignals struct {
	Candy        []QualityCandy       `json:"candy"`
	Fingerprints []QualityFingerprint `json:"fingerprints"`
	Pics         []QualityPicture     `json:"pics,omitzero"`
}
type QualityCandy struct {
	T     int64  `json:"t"`
	State string `json:"state"`
}
type QualityFingerprint struct {
	T          int64    `json:"t"`
	State      string   `json:"state"`
	Prediction string   `json:"prediction,omitempty"`
	Score      *float64 `json:"score,omitempty"`
}
type QualityPicture struct {
	T   int64  `json:"t"`
	Src string `json:"src"`
}

func externalQualityModel(model string) bool {
	switch model {
	case "gpt-6-astra", "gpt-6.1-sol", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.3-astra":
		return true
	}
	return false
}

var qualityPrediction = regexp.MustCompile(`^[A-Za-z0-9 ./_-]{1,128}$`)

func (signals ExternalQualitySignals) normalize(now time.Time) error {
	validTime := func(t int64) bool { return t > 0 && t <= now.Add(5*time.Minute).Unix() }
	for model, s := range signals {
		if !externalQualityModel(model) {
			return externalQualityInvalid("Invalid signal model")
		}
		for _, v := range s.Candy {
			if !validTime(v.T) || (v.State != "correct" && v.State != "incorrect" && v.State != "failed") {
				return externalQualityInvalid("Invalid candy result")
			}
		}
		for _, v := range s.Fingerprints {
			switch v.State {
			case "match", "different", "running", "partial", "failed":
			default:
				return externalQualityInvalid("Invalid fingerprint state")
			}
			if !validTime(v.T) || v.Score != nil && (*v.Score < 0 || *v.Score > 100) || v.Prediction != "" && !qualityPrediction.MatchString(v.Prediction) {
				return externalQualityInvalid("Invalid fingerprint result")
			}
		}
		sort.SliceStable(s.Candy, func(i, j int) bool { return s.Candy[i].T > s.Candy[j].T })
		sort.SliceStable(s.Fingerprints, func(i, j int) bool { return s.Fingerprints[i].T > s.Fingerprints[j].T })
		sort.SliceStable(s.Pics, func(i, j int) bool { return s.Pics[i].T > s.Pics[j].T })
		s.Candy = append([]QualityCandy{}, s.Candy[:min(len(s.Candy), 100)]...)
		s.Fingerprints = append([]QualityFingerprint{}, s.Fingerprints[:min(len(s.Fingerprints), 100)]...)
		s.Pics = append([]QualityPicture{}, s.Pics[:min(len(s.Pics), 10)]...)
		for _, v := range s.Pics {
			if !validTime(v.T) || !staticQualitySVG(v.Src) {
				return externalQualityInvalid("Invalid quality thumbnail")
			}
		}
		signals[model] = s
	}
	return nil
}

const qualitySVGPrefix = "data:image/svg+xml;base64,"

func staticQualitySVG(src string) bool {
	encoded, ok := strings.CutPrefix(src, qualitySVGPrefix)
	if !ok || len(src) > 192<<10 || strings.ContainsAny(encoded, "\r\n") {
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	depth := 0
	root := false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return root && depth == 0
		}
		if err != nil {
			return false
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || v.Name.Local != "svg" {
					return false
				}
				root = true
			}
			depth++
			if v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
				return false
			}
			switch v.Name.Local {
			case "svg", "g", "defs", "path", "circle", "rect", "ellipse", "line", "polyline", "polygon", "text", "tspan", "textPath", "title", "desc", "linearGradient", "radialGradient", "stop", "clipPath", "mask", "pattern", "use", "symbol", "marker", "filter", "feGaussianBlur", "feOffset", "feBlend", "feMerge", "feMergeNode", "feColorMatrix", "feDropShadow", "feFlood", "feComposite", "feTurbulence", "feDisplacementMap":
			default:
				return false
			}
			for _, a := range v.Attr {
				name, value := strings.ToLower(a.Name.Local), strings.ToLower(strings.TrimSpace(a.Value))
				if strings.HasPrefix(name, "on") || name == "base" || name == "href" && !strings.HasPrefix(value, "#") {
					return false
				}
				if strings.ContainsAny(value, "\\@") || strings.Contains(value, "/*") || strings.Contains(value, "javascript:") {
					return false
				}
				if strings.Contains(value, "animation") || strings.Contains(value, "transition") || !qualityLocalURLs(value) {
					return false
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		case xml.Directive:
			return false
		case xml.ProcInst:
			if root || v.Target != "xml" {
				return false
			}
		}
	}
}

func qualityLocalURLs(value string) bool {
	for _, part := range strings.Split(value, "url(")[1:] {
		if !strings.HasPrefix(strings.TrimLeft(part, " '\u0022"), "#") {
			return false
		}
	}
	return true
}
