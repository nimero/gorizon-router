package router

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestFirstContentSkipsFramesWithoutOutput(t *testing.T) {
	for name, frames := range map[string][2]string{
		"openai":    {`{"choices":[{"delta":{"role":"assistant","content":""}}]}`, `{"choices":[{"delta":{"reasoning_content":"hm"}}]}`},
		"anthropic": {`{"type":"message_start","message":{"usage":{"input_tokens":3}}}`, `{"type":"content_block_delta","delta":{"type":"text_delta","text":"hi"}}`},
		"responses": {`{"type":"response.created","response":{}}`, `{"type":"response.output_text.delta","delta":"hi"}`},
	} {
		reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
		reader.since = time.Now()
		reader.observe([]byte("data: " + frames[0] + "\n\n"))
		if got := reader.FirstContent(); got != 0 {
			t.Errorf("%s: a frame without output counted: %v", name, got)
		}
		reader.observe([]byte("data: " + frames[1] + "\n\n"))
		if reader.FirstContent() <= 0 {
			t.Errorf("%s: output was not noticed", name)
		}
	}
}
