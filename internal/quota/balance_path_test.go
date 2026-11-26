package quota_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/quota"
)

// Probe paths are absolute: DeepSeek keeps /user/balance outside the /v1 base.
func TestProbePathStartsAtTheOrigin(t *testing.T) {
	for _, c := range []struct {
		name  string
		base  string
		probe string
		want  string
	}{
		{"deepseek preset", "/v1", "/user/balance", "/user/balance"},
		{"openrouter preset", "/api/v1", "/api/v1/auth/key", "/api/v1/auth/key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var gotPath atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath.Store(r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"value":1}`))
			}))
			defer srv.Close()

			probe := domain.BalanceProbe{Path: c.probe, Fields: domain.BalanceProbeFields{Balance: "value"}}
			_, err := quota.ProbeBalance(context.Background(), srv.Client(),
				balanceProvider(1, srv.URL+c.base, probe), balanceKey(1, 1, "sk"))
			if err != nil {
				t.Fatalf("ProbeBalance: %v", err)
			}
			if got, _ := gotPath.Load().(string); got != c.want {
				t.Errorf("probe path = %q, want %q", got, c.want)
			}
		})
	}
}
