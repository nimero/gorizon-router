package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestExpiredClientKeyIsRefused(t *testing.T) {
	for name, offset := range map[string]time.Duration{"past": -time.Minute, "future": time.Hour} {
		f := cachedClientFixture(t, time.Now().Add(offset))
		resp := f.request(t, http.MethodGet, f.server(t).URL+"/v1/models", nil, "")
		body := readBody(t, resp)
		resp.Body.Close()
		if name == "past" && (resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "api_key_expired")) {
			t.Errorf("expired key = %d %s", resp.StatusCode, body)
		}
		if name == "future" && resp.StatusCode != http.StatusOK {
			t.Errorf("valid key = %d %s", resp.StatusCode, body)
		}
	}
}

func TestModelCheckReportsTheProviderAnswer(t *testing.T) {
	status := http.StatusOK
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		if _, err := io.WriteString(w, `{"choices":[],"error":{"message":"no such model"}}`); err != nil {
			t.Errorf("write: %v", err)
		}
	}))
	t.Cleanup(upstream.Close)
	_, srv := modelFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)

	code, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/1/check", `{}`, cookie)
	if code != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("working model = %d %s", code, body)
	}
	status = http.StatusBadRequest
	code, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/1/check", `{}`, cookie)
	if code != http.StatusOK || !strings.Contains(body, `"ok":false`) || !strings.Contains(body, "no such model") {
		t.Errorf("failing model = %d %s", code, body)
	}
	if code, _ = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/99/check", `{}`, cookie); code != http.StatusNotFound {
		t.Errorf("unknown model = %d", code)
	}
}

func TestBackupNeedsThePasswordAndReturnsADatabase(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	if code, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/backup", `{"password":"wrong"}`, cookie); code != http.StatusForbidden {
		t.Errorf("wrong password = %d", code)
	}
	code, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/backup", `{"password":"hunter2"}`, cookie)
	if code != http.StatusOK || !strings.HasPrefix(body, "SQLite format 3") {
		t.Errorf("backup = %d, %d bytes", code, len(body))
	}
}

func TestUsageAddsRawLogsAndDailyTotals(t *testing.T) {
	f, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -10).Format("2006-01-02")
	for _, query := range []string{
		`INSERT INTO request_logs (created_at, client_key_id, model_requested, model_used, modality, status_code, prompt_tokens, completion_tokens, cost_in_base_currency)
		 VALUES (` + strconv.FormatInt(now.Unix(), 10) + `, 1, 'chat-model', 'chat-model', 'chat', 200, 10, 5, 0.5)`,
		`INSERT INTO daily_stats (day, client_key_id, requests, prompt_tokens, completion_tokens, cost_in_base_currency) VALUES ('` + old + `', 1, 3, 30, 15, 1.5)`,
		`INSERT INTO daily_model_stats (day, model, requests, prompt_tokens, completion_tokens, cost_in_base_currency) VALUES ('` + old + `', 'chat-model', 3, 30, 15, 1.5)`,
	} {
		if _, err := f.db.Exec(query); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	for days, want := range map[int]string{30: `"Requests":4`, 5: `"Requests":1`} {
		code, body := adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/usage?days="+strconv.Itoa(days), "", cookie)
		if code != http.StatusOK || strings.Count(body, want) != 2 {
			t.Errorf("%d days = %d %s", days, code, body)
		}
	}
	if code, _ := adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/usage?days=0", "", cookie); code != http.StatusBadRequest {
		t.Errorf("zero days = %d", code)
	}
}

func cachedClientFixture(t *testing.T, expires time.Time) *fixture {
	t.Helper()
	return newFixture(fixtureOpts{client: domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), ExpiresAt: expires}})
}

// A client may type any model name; names that reached no provider must not
// become rows of their own.
func TestUnknownModelNamesShareOneUsageRow(t *testing.T) {
	f, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	now := strconv.FormatInt(time.Now().Unix(), 10)
	for _, name := range []string{"made-up-1", "made-up-2"} {
		if _, err := f.db.Exec(`INSERT INTO request_logs (created_at, client_key_id, model_requested, model_used, modality, status_code)
			VALUES (`+now+`, 1, ?, '', 'chat', 404)`, name); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	code, body := adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/usage?days=1", "", cookie)
	if code != http.StatusOK || strings.Contains(body, "made-up") {
		t.Errorf("usage = %d %s", code, body)
	}
}
