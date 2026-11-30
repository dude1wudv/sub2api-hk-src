package migrations

import (
	"strings"
	"testing"
)

func TestChannelMonitorV2CacheOutlierFilterMigration(t *testing.T) {
	raw, err := FS.ReadFile("352_channel_monitor_v2_cache_outlier_filter.sql")
	if err != nil {
		t.Fatalf("read 352_channel_monitor_v2_cache_outlier_filter.sql: %v", err)
	}
	sql := string(raw)
	for _, needle := range []string{
		"SET LOCAL lock_timeout = '5s';",
		"ALTER TABLE channel_monitor_v2_metrics_rollup",
		"ADD COLUMN IF NOT EXISTS cache_filtered_read_tokens BIGINT",
		"ADD COLUMN IF NOT EXISTS cache_filtered_total_tokens BIGINT",
	} {
		if !strings.Contains(sql, needle) {
			t.Fatalf("expected migration 352 to contain %q", needle)
		}
	}
}
