package router_test

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/currency"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/requestlog"
)

func startLogs(t *testing.T) (*requestlog.Writer, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "logs.db"))
	if err != nil {
		t.Fatalf("open logs db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate logs db: %v", err)
	}
	writer := requestlog.NewWriter(conn, 32, 1, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		writer.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return writer, conn
}

func waitForLog(t *testing.T, conn *sql.DB) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM request_logs`).Scan(&n); err != nil {
			t.Fatalf("count logs: %v", err)
		}
		if n > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("request log never appeared")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRequestIsLoggedWithCostAndTimings(t *testing.T) {
	var calls atomic.Int64
	upstream := newCountingUpstream(t, &calls)
	logs, conn := startLogs(t)
	money, err := currency.New("USD", nil)
	if err != nil {
		t.Fatalf("currency: %v", err)
	}

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream)},
		models: []domain.Model{{
			ID: 1, ProviderID: 1, ModelID: "chat-model", Modality: domain.ModalityChat,
			InputPrice: 1, OutputPrice: 1, Currency: "USD",
		}},
		keys:  []domain.ProviderKey{key(1, 1, "upstream-key")},
		logs:  logs,
		money: money,
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	waitForLog(t, conn)

	var (
		clientName, providerKey, requested, used, modality, errMsg sql.NullString
		status, prompt, completion                                 int64
		cost                                                       float64
		ttft, duration                                             sql.NullInt64
	)
	err = conn.QueryRow(`
		SELECT client_key_name, provider_key_name, model_requested, model_used, modality,
		       status_code, ttft_ms, duration_ms, prompt_tokens, completion_tokens,
		       cost_in_base_currency, error_message
		FROM request_logs LIMIT 1
	`).Scan(&clientName, &providerKey, &requested, &used, &modality,
		&status, &ttft, &duration, &prompt, &completion, &cost, &errMsg)
	if err != nil {
		t.Fatalf("scan log: %v", err)
	}

	if clientName.String != "app" || providerKey.String != "k1" {
		t.Errorf("identity = %q/%q, want app/k1", clientName.String, providerKey.String)
	}
	if requested.String != "chat-model" || used.String != "chat-model" || modality.String != "chat" {
		t.Errorf("model = %q -> %q (%s)", requested.String, used.String, modality.String)
	}
	if status != 200 || prompt != 3 || completion != 4 {
		t.Errorf("status/tokens = %d, %d/%d, want 200 and 3/4", status, prompt, completion)
	}
	// (3*1 + 4*1) / 1e6.
	if math.Abs(cost-7e-6) > 1e-12 {
		t.Errorf("cost = %v, want 7e-6", cost)
	}
	if !ttft.Valid || !duration.Valid || duration.Int64 < 0 {
		t.Errorf("timings = %v/%v, want measured", ttft, duration)
	}
}

func TestCacheHitLogsZeroCost(t *testing.T) {
	var calls atomic.Int64
	upstream := newCountingUpstream(t, &calls)
	logs, conn := startLogs(t)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream)},
		models: []domain.Model{{
			ID: 1, ProviderID: 1, ModelID: "chat-model", Modality: domain.ModalityChat,
			InputPrice: 1, OutputPrice: 1, Currency: "USD",
		}},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		logs:      logs,
		responses: testResponses(t),
	})
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":0,"messages":[]}`
	first := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, first)
	waitStored(t, f)
	waitForLog(t, conn)

	second := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	readBody(t, second)

	deadline := time.Now().Add(5 * time.Second)
	for {
		var hit int
		var cost float64
		err := conn.QueryRow(`SELECT is_cache_hit, cost_in_base_currency FROM request_logs ORDER BY id DESC LIMIT 1`).Scan(&hit, &cost)
		if err == nil && hit == 1 {
			if cost != 0 {
				t.Errorf("cached request cost = %v, want 0", cost)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("cache hit was not logged")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
