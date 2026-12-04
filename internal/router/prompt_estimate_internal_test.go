package router

import (
	"strings"
	"testing"
)

func TestEstimateCountsOnlyRequestText(t *testing.T) {
	text := strings.Repeat("a", 40)
	image := strings.Repeat("A", 4000)
	for name, body := range map[string]string{
		"openai":    `{"model":"m","messages":[{"role":"user","content":"` + text + `"}]}`,
		"parts":     `{"messages":[{"role":"user","content":[{"type":"text","text":"` + text + `"},{"type":"image_url","image_url":{"url":"data:image/png;base64,` + image + `"}}]}]}`,
		"anthropic": `{"system":"` + text[:20] + `","messages":[{"role":"user","content":"` + text[:20] + `"}]}`,
		"responses": `{"input":"` + text + `"}`,
	} {
		if got := estimatePromptTokens([]byte(body)); got != 10 {
			t.Errorf("%s = %d tokens, want 10", name, got)
		}
	}
	if prompt, _ := fillPrompt("chat", 200, []byte(`{"input":"`+text+`"}`), 7, 3); prompt != 7 {
		t.Errorf("a reported prompt was replaced with %d", prompt)
	}
}
