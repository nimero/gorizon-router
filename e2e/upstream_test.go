//go:build e2e

package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// upstream is a scripted provider. The model id picks the behaviour and the
// provider secret picks the key, so one server covers every scenario.
type upstream struct {
	srv     *httptest.Server
	foreign *httptest.Server

	mu      sync.Mutex
	hits    map[string]int
	headers map[string]http.Header
	files   map[string]string
	cbr     []byte
}

func newUpstream() *upstream {
	u := &upstream{
		hits:    map[string]int{},
		headers: map[string]http.Header{},
		files:   map[string]string{},
		cbr:     cbrFixture,
	}
	u.srv = httptest.NewServer(http.HandlerFunc(u.serve))
	u.foreign = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.record("foreign", r.URL.Path, r.Header)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":{"total_credits":"999","total_usage":0}}`)
	}))
	return u
}

func (u *upstream) URL() string        { return u.srv.URL }
func (u *upstream) ForeignURL() string { return u.foreign.URL }

func (u *upstream) Close() {
	u.srv.Close()
	u.foreign.Close()
}

func (u *upstream) record(model, secret string, header http.Header) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.hits[model+"|"+secret]++
	u.headers[model] = header.Clone()
}

func (u *upstream) Hits(model, secret string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.hits[model+"|"+secret]
}

func (u *upstream) Header(model string) http.Header {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.headers[model]
}

func (u *upstream) File(model, secret string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.files[model+"|"+secret]
}

func (u *upstream) SetCBR(body []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.cbr = body
}

func secretOf(r *http.Request) string {
	if key := r.Header.Get("x-api-key"); key != "" {
		return key
	}
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v1/credits":
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":{"total_credits":"110.00","total_usage":10}}`)
		return
	case "/v1/balance-401":
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":"bad key"}`)
		return
	case "/v1/balance-redirect":
		http.Redirect(w, r, u.foreign.URL+"/v1/credits", http.StatusFound)
		return
	case "/cbr.xml":
		u.mu.Lock()
		body := u.cbr
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/xml; charset=windows-1251")
		w.Write(body)
		return
	}

	secret := secretOf(r)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		u.serveMultipart(w, r, secret)
		return
	}
	var payload struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &payload)
	u.record(payload.Model, secret, r.Header)

	switch {
	case payload.Model == "e2e-rot" && strings.HasSuffix(secret, "-a"),
		payload.Model == "e2e-all429":
		w.Header().Set("Retry-After", "60")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":{"message":"rate limited","type":"rate_limit"}}`)
		return
	case payload.Model == "e2e-big":
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"big","object":"chat.completion","model":"e2e-big","choices":[{"index":0,"message":{"role":"assistant","content":"%s"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`,
			strings.Repeat("x", bigContent))
		return
	case payload.Model == "e2e-usage-chunks":
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 1; i <= 3; i++ {
			fmt.Fprintf(w, "data: {\"id\":\"c\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"t%d\"},\"finish_reason\":null}],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":%d,\"total_tokens\":%d}}\n\n", i, i, 5+i)
		}
		io.WriteString(w, "data: [DONE]\n\n")
		return
	case payload.Model == "e2e-headers":
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "https://evil.example")
		h.Set("Access-Control-Allow-Credentials", "true")
		h.Set("Alt-Svc", `h3=":443"; ma=86400`)
		h.Set("Strict-Transport-Security", "max-age=63072000")
	}

	switch r.URL.Path {
	case "/v1/messages":
		writeAnthropic(w, payload.Stream)
	case "/v1/responses":
		writeResponses(w)
	default:
		writeChat(w, payload.Model, payload.Stream)
	}
}

func (u *upstream) serveMultipart(w http.ResponseWriter, r *http.Request, secret string) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, "bad multipart", http.StatusBadRequest)
		return
	}
	reader := multipart.NewReader(r.Body, params["boundary"])
	model, digest := "", ""
	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}
		data, _ := io.ReadAll(part)
		switch part.FormName() {
		case "model":
			model = string(data)
		case "file":
			sum := sha256.Sum256(data)
			digest = hex.EncodeToString(sum[:])
		}
	}
	u.record(model, secret, r.Header)
	u.mu.Lock()
	u.files[model+"|"+secret] = digest
	u.mu.Unlock()
	if strings.HasSuffix(secret, "-a") {
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":{"message":"rate limited"}}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"text":"hello"}`)
}

const bigContent = 12 << 20

func writeChat(w http.ResponseWriter, model string, stream bool) {
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"id":"mock","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"},"finish_reason":null}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"mock","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"id":"mock","object":"chat.completion","model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`, model)
}

func writeAnthropic(w http.ResponseWriter, stream bool) {
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n\n")
		io.WriteString(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\n")
		io.WriteString(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":2}}\n\n")
		io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{},\"usage\":{\"output_tokens\":4}}\n\n")
		io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"id":"msg","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":7,"output_tokens":4}}`)
}

func writeResponses(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, `{"id":"resp","object":"response","status":"completed","model":"m","output":[{"type":"message","id":"msg","status":"completed","role":"assistant","content":[{"type":"output_text","text":"hello","annotations":[]}]}],"usage":{"input_tokens":3,"output_tokens":1,"total_tokens":4}}`)
}

// cbrFixture follows the CBR XML_daily.asp layout: windows-1251, a comma as
// the decimal separator and a nominal above 1 for JPY.
var cbrFixture = []byte("<?xml version=\"1.0\" encoding=\"windows-1251\"?>\n" +
	"<ValCurs Date=\"25.11.2026\" name=\"Foreign Currency Market\">" +
	"<Valute ID=\"R01235\"><NumCode>840</NumCode><CharCode>USD</CharCode><Nominal>1</Nominal>" +
	"<Name>\xc4\xee\xeb\xeb\xe0\xf0 \xd1\xd8\xc0</Name><Value>90,0000</Value></Valute>" +
	"<Valute ID=\"R01820\"><NumCode>392</NumCode><CharCode>JPY</CharCode><Nominal>100</Nominal>" +
	"<Name>\xc8\xe5\xed</Name><Value>60,0000</Value></Valute>" +
	"</ValCurs>")
