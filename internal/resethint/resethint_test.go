package resethint_test

import (
	"net/http"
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
