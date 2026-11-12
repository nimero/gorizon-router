package proxy_test

import (
	"net/http"
	"sync"
	"testing"

	"gorizon-router/internal/proxy"
)

// Readers keep dialing while the topology is replaced and rechecked; -race
// proves the atomic index and per-entry flags never tear.
func TestConcurrentRoundTripDuringReplace(t *testing.T) {
	origin := startOrigin(t, nil)
	p1 := startForwardProxy(t, "p1")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state)

	configs := []proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	}

	var wg sync.WaitGroup
	for reader := 0; reader < 4; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				req, err := http.NewRequest(http.MethodGet, origin, nil)
				if err != nil {
					continue
				}
				resp, err := state.RoundTrip(req.WithContext(proxy.WithRoute(t.Context(), proxy.Route{ProviderID: 1, PoolID: 1})))
				if err != nil {
					continue // a replace mid-flight may empty the alive set
				}
				resp.Body.Close()
			}
		}()
	}
	for i := 0; i < 50; i++ {
		state.Replace(configs)
		healthy(t, state)
	}
	wg.Wait()
}
