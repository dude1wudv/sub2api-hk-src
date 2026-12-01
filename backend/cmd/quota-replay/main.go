// quota-replay runs the offline billing fixtures in the service test package.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const reportPrefix = "QUOTA_REPLAY_REPORT "

type replayReport struct {
	Cases []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Checks      []struct {
			Name     string          `json:"name"`
			Expected json.RawMessage `json:"expected"`
			Actual   json.RawMessage `json:"actual"`
			Passed   bool            `json:"passed"`
		} `json:"checks"`
	} `json:"cases"`
	Error string `json:"error"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	options := flag.NewFlagSet("quota-replay", flag.ContinueOnError)
	list := options.Bool("list", false, "list available cases")
	name := options.String("case", "", "run one named case")
	format := options.String("format", "human", "report format (human or json)")
	options.Usage = func() {
		fmt.Fprintln(options.Output(), "Usage from backend: go run -buildvcs=false -mod=readonly ./cmd/quota-replay [--list | --case NAME] [--format human|json]")
		options.PrintDefaults()
	}
	if err := options.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if options.NArg() != 0 || (*list && *name != "") {
		return errors.New("use --list or --case NAME and pass no positional arguments")
	}
	if *format != "human" && *format != "json" {
		return fmt.Errorf("unknown format %q (use human or json)", *format)
	}

	selection := "all"
	switch {
	case *list:
		selection = "list"
	case *name != "":
		if *name == "all" || *name == "list" {
			return fmt.Errorf("unknown case %q (see --list)", *name)
		}
		selection = *name
	}
	rawReport, diagnostics, testErr := runReplayTest(selection)
	if len(rawReport) == 0 {
		return fmt.Errorf("could not run replay from backend with the local Go toolchain and dependency cache (%v)\n%s", testErr, diagnostics)
	}
	var report replayReport
	if err := json.Unmarshal(rawReport, &report); err != nil {
		return fmt.Errorf("decode replay report: %w", err)
	}
	if *format == "json" {
		fmt.Println(string(rawReport))
	} else {
		for _, c := range report.Cases {
			fmt.Printf("%s  %s\n", c.Name, c.Description)
			for _, check := range c.Checks {
				if check.Passed {
					fmt.Printf("  PASS  %s = %s\n", check.Name, check.Actual)
				} else {
					fmt.Printf("  FAIL  %s = %s (expected %s)\n", check.Name, check.Actual, check.Expected)
				}
			}
		}
	}
	if report.Error != "" {
		return errors.New(report.Error)
	}
	if testErr != nil {
		return fmt.Errorf("one or more replay checks failed (%v)", testErr)
	}
	return nil
}

func runReplayTest(selection string) (report []byte, diagnostics string, err error) {
	goName := "go"
	if runtime.GOOS == "windows" {
		goName += ".exe"
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", goName),
		"test", "-v", "-count=1", "-buildvcs=false", "-mod=readonly",
		"./internal/service", "-run", "^TestQuotaBillingReplay$",
		"-args", "-quota-replay="+selection)
	cmd.Env = append(os.Environ(), "GOENV=off", "GOFLAGS=", "GOWORK=off",
		"GOTOOLCHAIN=local", "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOVCS=*:off")
	output, err := cmd.CombinedOutput()
	var other strings.Builder
	for line := range strings.Lines(string(output)) {
		if payload, ok := strings.CutPrefix(line, reportPrefix); ok {
			report = []byte(strings.TrimSpace(payload))
		} else {
			other.WriteString(line)
		}
	}
	return report, strings.TrimSpace(other.String()), err
}
