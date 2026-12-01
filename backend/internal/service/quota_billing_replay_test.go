package service

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"testing"
)

var quotaReplaySelection = flag.String("quota-replay", "", "quota-replay launcher selection")

type quotaReplayCheck struct {
	Name     string `json:"name"`
	Expected any    `json:"expected"`
	Actual   any    `json:"actual"`
	Passed   bool   `json:"passed"`
}

type quotaReplayResult struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Checks      []quotaReplayCheck `json:"checks,omitempty"`
}

type quotaReplayCase struct {
	name        string
	description string
	run         func(context.Context, *quotaReplayResult)
}

func replayCheck[T comparable](result *quotaReplayResult, name string, expected, actual T) {
	result.Checks = append(result.Checks, quotaReplayCheck{name, expected, actual, expected == actual})
}

func TestQuotaBillingReplay(t *testing.T) {
	cases := append(charityReplayCases(), grokReplayCases()...)
	report := struct {
		Cases  []quotaReplayResult `json:"cases"`
		Passed bool                `json:"passed"`
		Error  string              `json:"error,omitempty"`
	}{Cases: []quotaReplayResult{}, Passed: true}

	selection := *quotaReplaySelection
	for _, c := range cases {
		if selection != "" && selection != "all" && selection != "list" && selection != c.name {
			continue
		}
		result := quotaReplayResult{Name: c.name, Description: c.description}
		if selection != "list" {
			passed := t.Run(c.name, func(t *testing.T) {
				c.run(t.Context(), &result)
				for _, check := range result.Checks {
					if !check.Passed {
						t.Errorf("%s = %v, want %v", check.Name, check.Actual, check.Expected)
					}
				}
			})
			report.Passed = report.Passed && passed
		}
		report.Cases = append(report.Cases, result)
	}
	if len(report.Cases) == 0 {
		report.Passed = false
		report.Error = fmt.Sprintf("unknown case %q (see --list)", selection)
		t.Error(report.Error)
	}
	if selection != "" {
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println("QUOTA_REPLAY_REPORT " + string(data))
	}
}
