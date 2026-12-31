package service

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func qualityImage(body string) string {
	return qualitySVGPrefix + base64.StdEncoding.EncodeToString([]byte(body))
}

func TestExternalQualitySignals(t *testing.T) {
	now := time.Now()
	input := externalQualityFixture(now)
	const model = "gpt-6.3-astra"
	var item ExternalQualityModelSignals
	src := qualityImage(`<svg xmlns="http://www.w3.org/2000/svg"><path fill="url(#x)"/></svg>`)
	zero := 0.0
	for i := int64(1); i <= 101; i++ {
		item.Candy = append(item.Candy, QualityCandy{i, "correct"})
		item.Fingerprints = append(item.Fingerprints, QualityFingerprint{i, "match", "GPT-6.3 / Astra", &zero})
		item.Pics = append(item.Pics, QualityPicture{i, src})
	}
	input.Signals = ExternalQualitySignals{model: item}
	_, err := normalizeExternalQualityImport(input, 1, now)
	require.NoError(t, err)
	got := input.Signals[model]
	require.Len(t, got.Candy, 100)
	require.Len(t, got.Fingerprints, 100)
	require.Len(t, got.Pics, 10)
	require.EqualValues(t, 101, got.Candy[0].T)
	require.EqualValues(t, 2, got.Fingerprints[99].T)
	require.EqualValues(t, 92, got.Pics[9].T)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"score":0`)
	for _, bad := range []string{`{"unknown":{}}`,
		`{"gpt-6-astra":{"candy":[{"t":1,"state":"match"}]}}`,
		`{"gpt-6-astra":{"fingerprints":[{"t":1,"state":"partial","score":101}]}}`,
		`{"gpt-6-astra":{"fingerprints":[{"t":1,"state":"invalid"}]}}`,
		`{"gpt-6-astra":{"pics":[{"t":1,"src":"https://invalid"}]}}`} {
		input.Signals = nil
		require.NoError(t, json.Unmarshal([]byte(bad), &input.Signals))
		_, err = normalizeExternalQualityImport(input, 1, now)
		require.Error(t, err)
	}
}

func TestExternalQualityStaticSVG(t *testing.T) {
	for _, bad := range []string{"<html/>", "<svg>", "<svg/><svg/>", "<svg><script/></svg>", "<svg><animate/></svg>", `<svg onload="x"/>`,
		`<svg><use href="https://invalid"/></svg>`,
		`<svg fill="url(https://invalid)"/>`, "<svg>" + strings.Repeat(" ", 148000) + "</svg>"} {
		require.False(t, staticQualitySVG(qualityImage(bad)))
	}
	require.False(t, staticQualitySVG(qualitySVGPrefix+"!"))
}
