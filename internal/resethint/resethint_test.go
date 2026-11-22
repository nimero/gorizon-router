package resethint_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"gorizon-router/internal/resethint"
)

func TestParseAcceptsTheFormsUpstreamsSend(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"", 0, false},
		{"90", 90 * time.Second, true},
		{"2m", 2 * time.Minute, true},
		{now.Add(5 * time.Minute).UTC().Format(http.TimeFormat), 5 * time.Minute, true},
		{now.Add(time.Hour).Format(time.RFC3339), time.Hour, true},
		{"-5s", 0, false},
		{"0", 0, false},
		{now.Add(-time.Minute).UTC().Format(http.TimeFormat), 0, false},
		{"soon", 0, false},
	}
	for _, tt := range tests {
		got, ok := resethint.Parse(tt.in, now)
		if ok != tt.ok || got != tt.want {
			t.Errorf("Parse(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseTreatsLargeIntegersAsUnixTimestamps(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	stamp := strconv.FormatInt(now.Add(3*time.Minute).Unix(), 10)
	wait, ok := resethint.Parse(stamp, now)
	if !ok || wait != 3*time.Minute {
		t.Fatalf("Parse(%q) = %v, %v; want 3m", stamp, wait, ok)
	}
}

func TestParseDoesNotWrapHugeSeconds(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	wait, ok := resethint.Parse("18446744074", now)
	if !ok {
		t.Fatal("huge Retry-After was rejected instead of clamped")
	}
	if wait < 30*time.Minute {
		t.Fatalf("wait = %v, want a long wait, not a wrapped short one", wait)
	}
}
