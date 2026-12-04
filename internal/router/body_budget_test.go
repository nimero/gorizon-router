package router

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A chunked body books per read, so release must return what was booked, not the
// byte total rounded once.
func TestChunkedBodiesReleaseTheirBudget(t *testing.T) {
	limiter := newBodyLimiter(512 << 20)
	payload := bytes.Repeat([]byte("a"), 1<<20)

	for i := 0; i < 100; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
			io.NopCloser(bytes.NewReader(payload)))
		req.ContentLength = -1

		data, release, err := readJSONBody(req, limiter)
		if err != nil {
			t.Fatalf("body %d: %v", i+1, err)
		}
		if len(data) != len(payload) {
			t.Fatalf("body %d: read %d bytes, want %d", i+1, len(data), len(payload))
		}
		release()
	}

	if held := len(limiter.slots); held != 0 {
		t.Fatalf("%d of %d slots are still booked after 100 chunked bodies", held, cap(limiter.slots))
	}
}
