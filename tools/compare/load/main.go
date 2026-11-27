// Command load drives one OpenAI-compatible endpoint with a fixed number of
// parallel clients and prints latency percentiles. For streams, time to first
// byte is the time to the first chunk that carries content, so a gateway that
// sends headers early but holds the tokens back is not rewarded.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type result struct {
	Name     string         `json:"name"`
	Stream   bool           `json:"stream"`
	Conc     int            `json:"concurrency"`
	N        int            `json:"requests"`
	OK       int            `json:"ok"`
	RPS      float64        `json:"rps"`
	TTFB     [3]float64     `json:"ttfb_p50_p95_p99_ms"`
	Total    [3]float64     `json:"total_p50_p95_p99_ms"`
	Statuses map[string]int `json:"statuses"`
	FirstErr string         `json:"first_error,omitempty"`
}

type sample struct {
	status string
	ok     bool
	ttfb   time.Duration
	total  time.Duration
	err    string
}

type runner struct {
	client *http.Client
	url    string
	key    string
	body   []byte
	stream bool
}

func main() {
	url := flag.String("url", "http://127.0.0.1:19300/v1/chat/completions", "chat completions endpoint")
	key := flag.String("key", "", "bearer key; GZ_COMPARE_KEY is used when empty")
	model := flag.String("model", "mock-model", "model name as the gateway exposes it")
	stream := flag.Bool("stream", false, "request a streamed answer")
	conc := flag.Int("c", 50, "parallel clients")
	dur := flag.Duration("d", 10*time.Second, "measured duration")
	warm := flag.Duration("warm", 2*time.Second, "unmeasured warm-up")
	name := flag.String("name", "run", "label printed with the result")
	out := flag.String("json", "", "append the result as one JSON line to this file")
	flag.Parse()

	if *key == "" {
		*key = os.Getenv("GZ_COMPARE_KEY")
	}
	body, err := json.Marshal(map[string]any{
		"model": *model, "stream": *stream, "max_tokens": 32,
		"messages": []map[string]string{{"role": "user", "content": "bench"}},
	})
	if err != nil {
		log.Fatalf("encode body: %v", err)
	}
	r := runner{
		client: &http.Client{
			Transport: &http.Transport{MaxIdleConns: 4096, MaxIdleConnsPerHost: 4096, IdleConnTimeout: 90 * time.Second},
			Timeout:   60 * time.Second,
		},
		url: *url, key: *key, body: body, stream: *stream,
	}

	var (
		mu        sync.Mutex
		samples   []sample
		measuring atomic.Bool
		stop      = make(chan struct{})
		wg        sync.WaitGroup
	)
	for i := 0; i < *conc; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				s := r.once()
				if measuring.Load() {
					mu.Lock()
					samples = append(samples, s)
					mu.Unlock()
				}
			}
		}()
	}
	time.Sleep(*warm)
	measuring.Store(true)
	began := time.Now()
	time.Sleep(*dur)
	measuring.Store(false)
	elapsed := time.Since(began)
	close(stop)
	wg.Wait()

	res := summarize(*name, *stream, *conc, samples, elapsed)
	fmt.Printf("%-10s stream=%-5v c=%-4d n=%-7d ok=%-7d rps=%-9.1f ttfb p50/p95/p99=%7.2f/%7.2f/%7.2f  total p50/p95/p99=%7.2f/%7.2f/%7.2f %v %s\n",
		res.Name, res.Stream, res.Conc, res.N, res.OK, res.RPS, res.TTFB[0], res.TTFB[1], res.TTFB[2],
		res.Total[0], res.Total[1], res.Total[2], res.Statuses, res.FirstErr)
	if *out != "" {
		if err := appendJSON(*out, res); err != nil {
			log.Fatalf("write %s: %v", *out, err)
		}
	}
}

func (r runner) once() sample {
	req, err := http.NewRequest(http.MethodPost, r.url, bytes.NewReader(r.body))
	if err != nil {
		return sample{status: "error", err: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	if r.key != "" {
		req.Header.Set("Authorization", "Bearer "+r.key)
	}
	start := time.Now()
	resp, err := r.client.Do(req)
	if err != nil {
		return sample{status: "error", err: err.Error()}
	}
	defer resp.Body.Close()

	s := sample{status: fmt.Sprint(resp.StatusCode), ok: resp.StatusCode == http.StatusOK}
	if !s.ok {
		text, readErr := io.ReadAll(io.LimitReader(resp.Body, 512))
		if readErr != nil {
			s.err = readErr.Error()
		} else {
			s.err = fmt.Sprintf("%d %s", resp.StatusCode, text)
		}
		return s
	}
	if r.stream {
		s.ttfb, s.ok = readStream(resp.Body, start)
	} else {
		s.ttfb, s.ok = readWhole(resp.Body, start)
	}
	s.total = time.Since(start)
	return s
}

func readStream(body io.Reader, start time.Time) (time.Duration, bool) {
	rd := bufio.NewReader(body)
	var ttfb time.Duration
	for {
		line, err := rd.ReadString('\n')
		if ttfb == 0 && strings.Contains(line, `"content"`) {
			ttfb = time.Since(start)
		}
		if strings.HasPrefix(line, "data: [DONE]") {
			return ttfb, ttfb > 0
		}
		if err != nil {
			return ttfb, ttfb > 0 && err == io.EOF
		}
	}
}

func readWhole(body io.Reader, start time.Time) (time.Duration, bool) {
	first := make([]byte, 1)
	if _, err := io.ReadFull(body, first); err != nil {
		return 0, false
	}
	ttfb := time.Since(start)
	if _, err := io.Copy(io.Discard, body); err != nil {
		return ttfb, false
	}
	return ttfb, true
}

func summarize(name string, stream bool, conc int, samples []sample, elapsed time.Duration) result {
	res := result{Name: name, Stream: stream, Conc: conc, N: len(samples), Statuses: map[string]int{}}
	var ttfbs, totals []float64
	for _, s := range samples {
		res.Statuses[s.status]++
		if !s.ok {
			if res.FirstErr == "" {
				res.FirstErr = s.err
			}
			continue
		}
		res.OK++
		ttfbs = append(ttfbs, float64(s.ttfb.Microseconds())/1000)
		totals = append(totals, float64(s.total.Microseconds())/1000)
	}
	sort.Float64s(ttfbs)
	sort.Float64s(totals)
	res.RPS = float64(res.OK) / elapsed.Seconds()
	res.TTFB = [3]float64{percentile(ttfbs, .50), percentile(ttfbs, .95), percentile(ttfbs, .99)}
	res.Total = [3]float64{percentile(totals, .50), percentile(totals, .95), percentile(totals, .99)}
	return res
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(float64(len(sorted)-1)*p)]
}

func appendJSON(path string, res result) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(res); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
