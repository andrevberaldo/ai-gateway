package api

import (
	"testing"
	"time"
)

func TestStatsWindow(t *testing.T) {
	now := time.Date(2026, 12, 5, 22, 37, 42, 0, time.UTC)
	from, to, bucket, ok := StatsWindow("1h", now)
	if !ok || bucket != time.Minute || !to.Equal(time.Date(2026, 12, 5, 22, 38, 0, 0, time.UTC)) || to.Sub(from) != time.Hour {
		t.Errorf("1h: %v %v %v", from, to, bucket)
	}
	if _, _, _, ok := StatsWindow("2h", now); ok {
		t.Error("accepted an unknown range")
	}
}

func TestLooksLikeUUID(t *testing.T) {
	if !looksLikeUUID("0b6a8b2e-3c1f-4a5b-9c7d-1e2f3a4b5c6d") || looksLikeUUID("x' OR 1=1") {
		t.Error("unexpected result")
	}
}
