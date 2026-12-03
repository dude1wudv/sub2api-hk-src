package service

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
)

func teamUsageBucketDate(occurredAt time.Time) string {
	if occurredAt.IsZero() {
		occurredAt = timezone.Now()
	} else if loc := timezone.Location(); loc != nil {
		occurredAt = occurredAt.In(loc)
	}
	return occurredAt.Format("2006-01-02")
}
