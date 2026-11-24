package router_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// startLocalForwardProxy is a real HTTP forward proxy: it receives absolute
// requests and forwards them to the origin. This is the same shape as a proxy
// provider, unlike a handler that only returns a status code.
func startLocalForwardProxy(t *testing.T) string {
	t.Helper()
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.IsAbs() {
			http.Error(w, "absolute-form request required", http.StatusBadRequest)
			return
		}
		out, err := http.NewRequest(r.Method, r.URL.String(), r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		out.Header = r.Header.Clone()
		resp, err := transport.RoundTrip(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for name, values := range resp.Header {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(srv.Close)
	return "http://" + srv.Listener.Addr().String()
}

func TestAdminProxyPingMarksOrigin4xxProxyAlive(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(origin.Close)
	proxyURL := startLocalForwardProxy(t)
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/proxy-pools", `{
		"name":"local","strategy":"round_robin","health_check_url":"`+origin.URL+`","check_interval_sec":60
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create pool = %d %s", status, body)
	}
	var pool struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &pool); err != nil {
		t.Fatalf("decode pool: %v", err)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPost,
		"/admin/proxy-pools/"+strconv.FormatInt(pool.ID, 10)+"/proxies/import",
		`{"text":"`+proxyURL+`"}`, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"added":1`) {
		t.Fatalf("import proxy = %d %s", status, body)
	}
	if status, body = adminJSONRequest(t, srv.URL, http.MethodPost,
		"/admin/proxy-pools/"+strconv.FormatInt(pool.ID, 10)+"/ping", ``, cookie); status != http.StatusOK {
		t.Fatalf("ping = %d %s", status, body)
	}

	status, body = adminGet(t, srv, "/admin/proxies")
	if status != http.StatusOK {
		t.Fatalf("proxies = %d %s", status, body)
	}
	var payload struct {
		Data []struct {
			ID      int64 `json:"ID"`
			Proxies []struct {
				URL           string     `json:"URL"`
				Alive         bool       `json:"Alive"`
				LastCheckedAt *time.Time `json:"LastCheckedAt"`
			} `json:"Proxies"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode proxies: %v", err)
	}
	for _, item := range payload.Data {
		if item.ID != pool.ID {
			continue
		}
		if len(item.Proxies) != 1 {
			t.Fatalf("pool proxies = %+v", item.Proxies)
		}
		proxy := item.Proxies[0]
		if !proxy.Alive {
			t.Fatalf("proxy through a real forward proxy shows dead: %+v", proxy)
		}
		if proxy.LastCheckedAt == nil {
			t.Errorf("proxy health check timestamp is missing: %+v", proxy)
		}
		return
	}
	t.Fatalf("local pool %d missing from %s", pool.ID, body)
}
