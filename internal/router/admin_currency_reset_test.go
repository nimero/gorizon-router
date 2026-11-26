package router_test

import (
	"net/http"
	"testing"
)

func TestResetCurrencyForAnUnknownProviderIs404(t *testing.T) {
	srv, cookie := newCurrencyAdminFixture(t, &fakeCurrencySync{})
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost,
		"/admin/providers/999/models/reset-currency", `{"scope":"all"}`, cookie)
	if status != http.StatusNotFound {
		t.Fatalf("reset for an unknown provider = %d %s, want 404", status, body)
	}
}
