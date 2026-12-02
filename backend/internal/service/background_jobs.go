package service

import (
	"os"
	"strings"
)

const disableBackgroundJobsEnv = "SUB2API_DISABLE_BACKGROUND_JOBS"

// BackgroundJobsDisabled reports whether this process must leave proactive
// maintenance and shared work queues to the production workers.
// This does not stop jobs that are already running.
func BackgroundJobsDisabled() bool {
	v := strings.TrimSpace(os.Getenv(disableBackgroundJobsEnv))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") || strings.EqualFold(v, "on")
}

// startBackgroundJob keeps providers fully wired without starting their jobs.
// Existing per-service switches still apply inside start when jobs are allowed.
func startBackgroundJob(start func()) {
	if !BackgroundJobsDisabled() && start != nil {
		start()
	}
}
