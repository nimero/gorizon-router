package router_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"gorizon-router/internal/store"
)

func TestExportNeedsThePasswordAndImportsIntoAnEmptyServer(t *testing.T) {
	source, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	if code, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/export", `{"password":"wrong"}`, cookie); code != http.StatusForbidden {
		t.Fatalf("export with a wrong password = %d", code)
	}
	if code, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/export", `{"password":"hunter2"}`, nil); code != http.StatusUnauthorized {
		t.Fatalf("export without a session = %d", code)
	}
	code, file := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/export", `{"password":"hunter2"}`, cookie)
	if code != http.StatusOK || strings.Contains(file, "sk-very-secret") || strings.Contains(file, "user:pass") {
		t.Fatalf("export = %d, or a secret is readable", code)
	}

	body := `{"password":"hunter2","file_password":"hunter2","file":` + file + `}`
	if code, got := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/import", body, cookie); code != http.StatusConflict {
		t.Fatalf("import over a configuration = %d %s", code, got)
	}
	for _, table := range []string{"combos", "client_keys", "providers", "proxy_pools"} {
		if _, err := source.db.Exec(`DELETE FROM ` + table); err != nil {
			t.Fatalf("empty %s: %v", table, err)
		}
	}
	wrong := strings.Replace(body, `"file_password":"hunter2"`, `"file_password":"nope"`, 1)
	if code, got := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/import", wrong, cookie); code != http.StatusForbidden {
		t.Fatalf("wrong file password = %d %s", code, got)
	}
	if code, got := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/import", body, cookie); code != http.StatusOK {
		t.Fatalf("import = %d %s", code, got)
	}
	config, err := store.ExportConfiguration(context.Background(), source.db)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if got := config.Tables["provider_keys"]; len(got) != 1 || got[0]["api_key_or_token"] != "sk-very-secret-key-1234" {
		t.Errorf("provider keys after import = %v", got)
	}
	if len(config.Tables["client_keys"]) != 1 || len(config.Tables["proxies"]) != 1 {
		t.Errorf("tables after import = %v", config.Tables)
	}
}
