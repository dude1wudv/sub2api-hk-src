package config

import "os"

// BranchSiteEnabled is an explicit deployment opt-in, independent of runtime panel settings.
func BranchSiteEnabled() bool {
	return os.Getenv("BRANCH_SITE") == "true"
}
