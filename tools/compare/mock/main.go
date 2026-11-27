// Command mock is an OpenAI-compatible upstream with fixed timings. Every
// gateway in a comparison run points at the same instance, so the differences
// in the results come from the gateways alone.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

const maxBody = 1 << 20

func main() {
	addr := flag.String("addr", "127.0.0.1:19300", "listen address")
	ttft := flag.Duration("ttft", 2*time.Millisecond, "delay before the first byte")
	chunks := flag.Int("chunks", 20, "SSE content chunks per streamed answer")
	gap := flag.Duration("gap", 10*time.Millisecond, "delay between SSE chunks")
	flag.Parse()

	models := []byte(`{"object":"list","data":[{"id":"mock-model","object":"model","created":0,"owned_by":"mock"}]}`)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(models); err != nil {
			log.Printf("write models: %v", err)
		}
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		time.Sleep(*ttft)
		if !req.Stream {
			writeJSON(w, req.Model)
			return
		}
		writeStream(w, req.Model, *chunks, *gap)
	})
	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Printf("mock upstream on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}

func writeJSON(w http.ResponseWriter, model string) {
	w.Header().Set("Content-Type", "application/json")
	_, err := fmt.Fprintf(w, `{"id":"chatcmpl-mock","object":"chat.completion","created":%d,"model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":"ok from mock"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}`, time.Now().Unix(), model)
	if err != nil {
		log.Printf("write completion: %v", err)
	}
}

func writeStream(w http.ResponseWriter, model string, chunks int, gap time.Duration) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, canFlush := w.(http.Flusher)
	created := time.Now().Unix()
	for i := 0; i < chunks; i++ {
		_, err := fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-mock\",\"object\":\"chat.completion.chunk\",\"created\":%d,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{\"content\":\"tok%d \"},\"finish_reason\":null}]}\n\n", created, model, i)
		if err != nil {
			return
		}
		if canFlush {
			flusher.Flush()
		}
		time.Sleep(gap)
	}
	_, err := fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-mock\",\"object\":\"chat.completion.chunk\",\"created\":%d,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":%d,\"total_tokens\":%d}}\n\ndata: [DONE]\n\n", created, model, chunks, 12+chunks)
	if err != nil {
		return
	}
	if canFlush {
		flusher.Flush()
	}
}
