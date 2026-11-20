package router_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminProviderCompatAndPresets(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers", `{
		"name":"compat-test","type":"custom","base_url":"https://example.com","enabled":true,
		"compat":{
			"role_mapping":{"developer":"system"},
			"endpoint_overrides":{"/v1/chat/completions":"/chat/completions"}
		}
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create = %d %s", status, body)
	}

	_, list := adminGet(t, srv, "/admin/providers")
	if !strings.Contains(list, `"role_mapping":{"developer":"system"}`) {
		t.Errorf("compat is missing from the provider list: %s", list)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers", `{
		"name":"bad-compat","type":"custom","base_url":"https://example.com","enabled":true,
		"compat":{"auth_header":"Host"}
	}`, cookie)
	if status != http.StatusBadRequest {
		t.Errorf("unsafe compat = %d %s, want 400", status, body)
	}

	status, presets := adminGet(t, srv, "/admin/compat-presets")
	if status != http.StatusOK {
		t.Fatalf("presets = %d %s", status, presets)
	}
	if !strings.Contains(presets, `"mistral"`) || !strings.Contains(presets, `"opencode-go"`) {
		t.Errorf("presets are incomplete: %s", presets)
	}
}
