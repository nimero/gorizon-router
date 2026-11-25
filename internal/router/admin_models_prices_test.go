package router_test

import (
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminModelSyncImportsPricesAndContext(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"nace-ai/drex-v1.5","context_window":131072,"input_price_per_1m":0.04,"output_price_per_1m":0,"price_currency":"USD"},
			{"id":"deepseek-v4.1-flash","type":"chat","modalities":{"input":["text","image/jpeg"],"output":["text"]},"limit":{"context":1000000},"cost":{"text":{"input":{"price":0.15},"output":{"price":0.6}}}},
			{"id":"openrouter/model","pricing":{"prompt":"0.0000025","completion":"0.00001"},"context_length":128000}
		]}`))
	}))
	defer upstream.Close()

	f, srv := modelFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/sync", `{}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("sync = %d %s", status, body)
	}

	assertModel := func(id string, wantInput, wantOutput float64, wantCurrency string, wantContext int64) {
		t.Helper()
		var input, output float64
		var currency string
		var contextLength int64
		if err := f.db.QueryRow(`SELECT input_price, output_price, currency, context_length
			FROM models WHERE provider_id = 1 AND model_id = ?`, id).
			Scan(&input, &output, &currency, &contextLength); err != nil {
			t.Fatalf("read %s: %v", id, err)
		}
		if math.Abs(input-wantInput) > 1e-9 || math.Abs(output-wantOutput) > 1e-9 ||
			currency != wantCurrency || contextLength != wantContext {
			t.Errorf("%s = %v %v %s %d, want %v %v %s %d",
				id, input, output, currency, contextLength, wantInput, wantOutput, wantCurrency, wantContext)
		}
	}

	assertModel("nace-ai/drex-v1.5", 0.04, 0, "", 131072)
	assertModel("deepseek-v4.1-flash", 0.15, 0.6, "", 1000000)
	assertModel("openrouter/model", 2.5, 10, "", 128000)

	var modalities string
	if err := f.db.QueryRow(`SELECT modalities_json FROM models WHERE provider_id = 1 AND model_id = 'deepseek-v4.1-flash'`).
		Scan(&modalities); err != nil {
		t.Fatalf("read modalities: %v", err)
	}
	if modalities != `["chat","image"]` {
		t.Errorf("modalities = %s", modalities)
	}
}

func TestAdminModelCurrencyResetScopes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	t.Cleanup(upstream.Close)

	f, srv := modelFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)
	if _, err := f.db.Exec(`INSERT INTO models (id, provider_id, model_id, modality, currency, price_source)
		VALUES (2, 1, 'manual', 'chat', 'EUR', 'manual')`); err != nil {
		t.Fatalf("seed manual model: %v", err)
	}
	if _, err := f.db.Exec(`UPDATE models SET currency = 'RUB', price_source = 'sync' WHERE id = 1`); err != nil {
		t.Fatalf("seed synced model: %v", err)
	}

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/reset-currency", `{"scope":"sync"}`, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"updated":1`) {
		t.Fatalf("sync reset = %d %s", status, body)
	}
	var synced, manual string
	if err := f.db.QueryRow(`SELECT currency FROM models WHERE id = 1`).Scan(&synced); err != nil {
		t.Fatalf("read synced: %v", err)
	}
	if err := f.db.QueryRow(`SELECT currency FROM models WHERE id = 2`).Scan(&manual); err != nil {
		t.Fatalf("read manual: %v", err)
	}
	if synced != "" || manual != "EUR" {
		t.Errorf("after sync reset synced=%q manual=%q", synced, manual)
	}

	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/reset-currency", `{"scope":"bogus"}`, cookie); status != http.StatusBadRequest {
		t.Errorf("invalid scope = %d, want 400", status)
	}
}
