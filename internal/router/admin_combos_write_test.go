package router_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestAdminComboCRUD(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/combos", `{
		"name":"fast-chat","strategy":"fallback",
		"targets":[{"model":"chat-model","weight":2}]
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create combo = %d %s", status, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create body = %s, %v", body, err)
	}

	_, combosBody := adminGet(t, srv, "/admin/combos")
	if !strings.Contains(combosBody, `"Name":"fast-chat"`) {
		t.Errorf("combo missing after create: %s", combosBody)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/combos/"+strconv.FormatInt(created.ID, 10), `{
		"name":"fast-chat","strategy":"conditional",
		"targets":[{"model":"chat-model","weight":1}],
		"config":{"context_threshold":64000,"long_context_model":"chat-model","image_model":"chat-model"}
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("update combo = %d %s", status, body)
	}
	_, combosBody = adminGet(t, srv, "/admin/combos")
	if !strings.Contains(combosBody, `"Strategy":"conditional"`) {
		t.Errorf("combo strategy not updated: %s", combosBody)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/combos", `{
		"name":"broken","strategy":"conditional",
		"targets":[{"model":"chat-model","weight":1}],
		"config":{"long_context_model":"missing"}
	}`, cookie)
	if status != http.StatusBadRequest {
		t.Errorf("invalid condition = %d %s, want 400", status, body)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/combos/"+strconv.FormatInt(created.ID, 10), ``, cookie)
	if status != http.StatusOK {
		t.Fatalf("delete combo = %d %s", status, body)
	}
	_, combosBody = adminGet(t, srv, "/admin/combos")
	if strings.Contains(combosBody, `"Name":"fast-chat"`) {
		t.Errorf("combo still listed after delete: %s", combosBody)
	}
}
