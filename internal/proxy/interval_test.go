package proxy

import (
	"testing"
	"time"
)

func TestProxyIsDueByItsPoolInterval(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	state := NewState([]Config{
		{ID: 1, PoolID: 1, URL: "http://127.0.0.1:1", Protocol: ProtocolHTTP, CheckInterval: 2 * time.Minute},
		{ID: 2, PoolID: 2, URL: "http://127.0.0.1:2", Protocol: ProtocolHTTP, CheckInterval: time.Second},
	})
	slow, hasty := state.idx.Load().byID[1], state.idx.Load().byID[2]
	slow.checkedAt.Store(now.Unix())
	hasty.checkedAt.Store(now.Unix())

	if slow.due(now.Add(time.Minute)) || !slow.due(now.Add(2*time.Minute)) {
		t.Error("the pool interval of two minutes was not followed")
	}
	if hasty.due(now.Add(time.Second)) || !hasty.due(now.Add(minHealthInterval)) {
		t.Error("the minimum interval was not applied")
	}
}
