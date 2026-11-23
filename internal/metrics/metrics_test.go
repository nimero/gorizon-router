package metrics_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/metrics"
)

func TestRenderProducesValidUniqueSamples(t *testing.T) {
	reg := metrics.New()
	reg.ObserveRequest(7, "chat", 200, 1200*time.Millisecond, 300*time.Millisecond, 10, 5, 0.25)
	reg.ObserveRequest(7, "chat", 502, 2*time.Second, 0, 0, 0, 0)
	reg.ObserveUpstreamError(7, "timeout")
	reg.CacheHit()
	reg.CacheMiss()
	var out bytes.Buffer
	if err := reg.Render(&out, metrics.Runtime{
		Providers:         []metrics.ProviderState{{ID: 7, Breaker: 2}},
		Keys:              []metrics.KeyState{{ProviderID: 7, Status: "active", Count: 2}},
		RequestLogDropped: 3,
		Started:           time.Unix(1_700_000_000, 0),
	}); err != nil {
		t.Fatalf("Render: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		`gorizon_requests_total{provider="7",modality="chat",status_class="2xx"} 1`,
		`gorizon_requests_total{provider="7",modality="chat",status_class="5xx"} 1`,
		`gorizon_breaker_state{provider="7"} 2`,
		`gorizon_provider_keys{provider="7",status="active"} 2`,
		`gorizon_requestlog_dropped_total 3`,
		`gorizon_cache_hits_total 1`,
		`gorizon_cache_misses_total 1`,
		`gorizon_upstream_errors_total{provider="7",reason="timeout"} 1`,
		`gorizon_request_duration_seconds_bucket{provider="7",le="2.5"} 2`,
		`gorizon_request_duration_seconds_bucket{provider="7",le="1"} 0`,
		`gorizon_request_duration_seconds_count{provider="7"} 2`,
		`process_start_time_seconds 1700000000`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q\n%s", want, text)
		}
	}

	types := map[string]bool{}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "# TYPE ") {
			fields := strings.Fields(line)
			if len(fields) != 4 {
				t.Errorf("bad TYPE line %q", line)
				continue
			}
			if types[fields[2]] {
				t.Errorf("duplicate TYPE for %s", fields[2])
			}
			types[fields[2]] = true
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		if seen[line] {
			t.Errorf("duplicate sample %q", line)
		}
		seen[line] = true
	}
}

func TestEscapeLabel(t *testing.T) {
	got := metrics.EscapeLabel("a\"b\\c\nd")
	if got != `a\"b\\c\nd` {
		t.Errorf("EscapeLabel = %q", got)
	}
}
