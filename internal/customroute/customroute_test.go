package customroute_test

import (
	"testing"

	"gorizon-router/internal/customroute"
)

func TestMatchUsesTheLongestPrefix(t *testing.T) {
	reg := customroute.NewRegistry()
	reg.Sync([]customroute.Route{
		{Prefix: "/custom", ProviderID: 1},
		{Prefix: "/custom/my-service", ProviderID: 2},
	})

	route, suffix, ok := reg.Match("/custom/my-service/v1/run")
	if !ok || route.ProviderID != 2 || suffix != "/v1/run" {
		t.Fatalf("match = %+v %q %v, want provider 2 and /v1/run", route, suffix, ok)
	}

	route, suffix, ok = reg.Match("/custom/other")
	if !ok || route.ProviderID != 1 || suffix != "/other" {
		t.Errorf("fallback match = %+v %q %v", route, suffix, ok)
	}

	if _, _, ok := reg.Match("/v1/chat/completions"); ok {
		t.Error("matched a path outside every prefix")
	}
	if _, _, ok := reg.Match("/customizer"); ok {
		t.Error("matched a prefix that is only a string prefix, not a path segment")
	}
}

func TestSyncReplacesRoutes(t *testing.T) {
	reg := customroute.NewRegistry()
	reg.Sync([]customroute.Route{{Prefix: "/custom/a", ProviderID: 1}})
	reg.Sync([]customroute.Route{{Prefix: "/custom/b", ProviderID: 2}})

	if _, _, ok := reg.Match("/custom/a/x"); ok {
		t.Error("removed route still matches")
	}
	if _, _, ok := reg.Match("/custom/b/x"); !ok {
		t.Error("new route does not match")
	}
}
