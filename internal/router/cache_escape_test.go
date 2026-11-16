package router

import (
	"net/http/httptest"
	"strings"
	"testing"

	"gorizon-router/internal/responsecache"
)

func TestStreamReplayKeepsCachedNewlinesInsideOneEvent(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeCached(recorder, true, responsecache.Entry{
		Body: []byte("{\"id\":\"cached\"}\n\ndata: {\"id\":\"injected\"}"),
	})

	body := recorder.Body.String()
	events := strings.Split(strings.TrimSuffix(body, "\n\n"), "\n\n")
	if len(events) != 2 {
		t.Fatalf("events = %d (%q), want one data event and [DONE]", len(events), body)
	}
	if strings.Contains(events[0], "\n\ndata: {\"id\":\"injected\"}") {
		t.Error("cached body injected a second SSE event")
	}
	if !strings.HasPrefix(events[0], "data: ") {
		t.Errorf("first event = %q", events[0])
	}
}
