package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
)

type tallyUpstream struct {
	*httptest.Server
	calls atomic.Int64
}

func newTallyServer() *tallyUpstream {
	u := &tallyUpstream{}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[]}`)
	}))
	return u
}

func sameNameFixture(t *testing.T, first, second *tallyUpstream, firstPriority, secondPriority int) (*fixture, *httptest.Server) {
	t.Helper()
	p1, p2 := provider(1, "openai", first.URL), provider(2, "openai", second.URL)
	p1.Name, p2.Name = "Alpha One", "beta"
	p1.Priority, p2.Priority = firstPriority, secondPriority
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{p1, p2},
		models:    []domain.Model{model(1, 1, "deepseek", 1), model(2, 2, "deepseek", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
	})
	return f, f.server(t)
}

func askModel(t *testing.T, f *fixture, url, name string) *http.Response {
	t.Helper()
	resp := f.request(t, http.MethodPost, url+"/v1/chat/completions",
		strings.NewReader(`{"model":"`+name+`"}`), "application/json")
	readBody(t, resp)
	return resp
}

func TestProviderPrefixPinsTheRequestToThatProvider(t *testing.T) {
	first, second := newTallyServer(), newTallyServer()
	defer first.Close()
	defer second.Close()
	f, srv := sameNameFixture(t, first, second, 0, 0)

	for _, address := range []string{"beta/deepseek", "BETA/deepseek"} {
		if resp := askModel(t, f, srv.URL, address); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d", address, resp.StatusCode)
		}
	}
	if resp := askModel(t, f, srv.URL, "alpha-one/deepseek"); resp.StatusCode != http.StatusOK {
		t.Fatalf("slug address: status = %d", resp.StatusCode)
	}
	if first.calls.Load() != 1 || second.calls.Load() != 2 {
		t.Errorf("alpha calls = %d beta calls = %d, want 1 and 2", first.calls.Load(), second.calls.Load())
	}
	if resp := askModel(t, f, srv.URL, "gamma/deepseek"); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown provider: status = %d, want 404", resp.StatusCode)
	}
}

func TestProviderPriorityOrdersSameNamedModels(t *testing.T) {
	first, second := newTallyServer(), newTallyServer()
	defer first.Close()
	defer second.Close()
	f, srv := sameNameFixture(t, first, second, 5, 1)

	askModel(t, f, srv.URL, "deepseek")
	if first.calls.Load() != 0 || second.calls.Load() != 1 {
		t.Errorf("alpha calls = %d beta calls = %d, want the lower priority number to answer", first.calls.Load(), second.calls.Load())
	}
}

func TestModelListAddsProviderAddressesOnlyForSharedNames(t *testing.T) {
	first, second := newTallyServer(), newTallyServer()
	defer first.Close()
	defer second.Close()
	p1, p2 := provider(1, "openai", first.URL), provider(2, "openai", second.URL)
	p1.Name, p2.Name = "alpha", "beta"
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{p1, p2},
		models:    []domain.Model{model(1, 1, "deepseek", 1), model(2, 2, "deepseek", 1), model(3, 1, "solo", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	body := readBody(t, resp)
	for _, want := range []string{`"alpha/deepseek"`, `"beta/deepseek"`, `"solo"`} {
		if !strings.Contains(body, want) {
			t.Errorf("model list lacks %s: %s", want, body)
		}
	}
	if strings.Contains(body, `"alpha/solo"`) {
		t.Errorf("a name served by one provider needs no address: %s", body)
	}
	if strings.Count(body, `"id":"deepseek"`) != 1 {
		t.Errorf("a shared name must be listed once: %s", body)
	}
}
