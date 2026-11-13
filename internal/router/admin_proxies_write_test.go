package router_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestAdminProxyPoolCRUDImportAndPing(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/proxy-pools", `{"name":"x","strategy":"random","check_interval_sec":30}`, nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous pool create = %d, want 401", status)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/proxy-pools/1", ``, cookie); status != http.StatusConflict {
		t.Errorf("delete guarded pool = %d %s, want 409", status, body)
	}

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/proxy-pools", `{
		"name":"new-pool","strategy":"random","check_interval_sec":30
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create pool = %d %s", status, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create body = %s, %v", body, err)
	}
	poolPath := "/admin/proxy-pools/" + strconv.FormatInt(created.ID, 10)

	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, poolPath+"/proxies/import", `{
		"text":"http://10.0.0.2:8080\nsocks5://user:pass@10.0.0.3:1080\nnot-a-proxy\n"
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("import = %d %s", status, body)
	}
	var imported struct {
		Added   int      `json:"added"`
		Invalid []string `json:"invalid"`
	}
	if err := json.Unmarshal([]byte(body), &imported); err != nil || imported.Added != 2 || len(imported.Invalid) != 1 {
		t.Errorf("import = %+v, %v, body %s", imported, err, body)
	}

	_, proxiesBody := adminGet(t, srv, "/admin/proxies")
	if !strings.Contains(proxiesBody, `"Name":"new-pool"`) || !strings.Contains(proxiesBody, "10.0.0.2:8080") {
		t.Errorf("proxies after import = %s", proxiesBody)
	}
	if strings.Contains(proxiesBody, "user:pass") {
		t.Errorf("proxies response leaked credentials: %s", proxiesBody)
	}

	var pools struct {
		Data []struct {
			ID      int64 `json:"ID"`
			Proxies []struct {
				ID int64 `json:"ID"`
			} `json:"Proxies"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(proxiesBody), &pools); err != nil {
		t.Fatalf("decode proxies: %v", err)
	}
	var proxyID int64
	for _, pool := range pools.Data {
		if pool.ID == created.ID && len(pool.Proxies) > 0 {
			proxyID = pool.Proxies[0].ID
		}
	}
	if proxyID == 0 {
		t.Fatalf("imported proxy not found: %s", proxiesBody)
	}
	proxyPath := poolPath + "/proxies/" + strconv.FormatInt(proxyID, 10)

	if status, body := adminJSONRequest(t, srv.URL, http.MethodPut, proxyPath, `{"url":"http://10.0.0.9:8080"}`, cookie); status != http.StatusOK {
		t.Fatalf("update proxy = %d %s", status, body)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodDelete, proxyPath, ``, cookie); status != http.StatusOK {
		t.Fatalf("delete proxy = %d %s", status, body)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodPost, poolPath+"/ping", `{}`, cookie); status != http.StatusOK {
		t.Fatalf("ping = %d %s", status, body)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodDelete, poolPath, ``, cookie); status != http.StatusOK {
		t.Fatalf("delete pool = %d %s", status, body)
	}
	_, proxiesBody = adminGet(t, srv, "/admin/proxies")
	if strings.Contains(proxiesBody, `"Name":"new-pool"`) {
		t.Errorf("deleted pool still listed: %s", proxiesBody)
	}
}
