package migrations

import (
	"strings"
	"testing"
)

func TestGroupDailyResetModeMigration(t *testing.T) {
	raw, err := FS.ReadFile("353_group_daily_reset_mode.sql")
	if err != nil {
		t.Fatalf("read 353_group_daily_reset_mode.sql: %v", err)
	}
	sql := string(raw)
	for _, needle := range []string{
		"SET LOCAL lock_timeout = '5s';",
		"ALTER TABLE groups",
		"ADD COLUMN IF NOT EXISTS daily_reset_mode VARCHAR(20) NOT NULL DEFAULT 'calendar'",
		"OLD.daily_reset_mode IS NOT DISTINCT FROM NEW.daily_reset_mode",
		"encode(sha256(convert_to(k.key, 'UTF8')), 'hex')",
	} {
		if !strings.Contains(sql, needle) {
			t.Fatalf("expected migration 353 to contain %q", needle)
		}
	}
	if strings.Contains(sql, "k.key_hash") {
		t.Fatalf("migration 353 must hash k.key directly for HK schema compatibility, not k.key_hash")
	}
}
