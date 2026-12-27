package services

import (
	"testing"
	"time"
)

func TestQuotaDayAndResetUsesPacificTime(t *testing.T) {
	// 2026-12-28 03:00 UTC is still 2026-12-27 19:00 PST.
	now := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	day, reset := quotaDayAndReset(now)
	if day != "2026-12-27" {
		t.Fatalf("expected PST day 2026-12-27, got %s", day)
	}
	wantReset := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	if !reset.Equal(wantReset) {
		t.Fatalf("expected reset %v, got %v", wantReset, reset)
	}
}
