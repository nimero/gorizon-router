package router_test

import (
	"net/http"
	"testing"
)

func TestClearingTheCacheNeedsAnAdminSession(t *testing.T) {
	_, srv := modelFixture(t, "http://127.0.0.1:1")
	if status, body := adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/cache", "", nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous clear = %d %s, want 401", status, body)
	}
}
