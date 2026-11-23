package translate_test

import (
	"bytes"
	"fmt"
	"testing"

	"gorizon-router/internal/translate"
)

func BenchmarkTranslateStream(b *testing.B) {
	var input bytes.Buffer
	input.WriteString("event: message_start\n")
	input.WriteString(`data: {"type":"message_start","message":{"id":"m","usage":{"input_tokens":10}}}` + "\n\n")
	input.WriteString("event: content_block_start\n")
	input.WriteString(`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}` + "\n\n")
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&input, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"x\"}}\n\n")
	}
	input.WriteString("event: message_delta\n")
	input.WriteString(`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":100}}` + "\n\n")
	input.WriteString("event: message_stop\n")
	input.WriteString(`data: {"type":"message_stop"}` + "\n\n")
	chunk := input.Bytes()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var out bytes.Buffer
		stream := translate.NewAnthropicToOpenAIStream(&out, "m")
		for start := 0; start < len(chunk); start += 64 {
			end := start + 64
			if end > len(chunk) {
				end = len(chunk)
			}
			if _, err := stream.Write(chunk[start:end]); err != nil {
				b.Fatal(err)
			}
		}
		if err := stream.Close(); err != nil {
			b.Fatal(err)
		}
	}
}
