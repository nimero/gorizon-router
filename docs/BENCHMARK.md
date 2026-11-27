# Gorizon Router benchmark

Measured 2026-11-23 on a development laptop. These numbers are indicative, not
a service-level guarantee.

## Environment

| Item | Value |
|---|---|
| CPU | AMD Ryzen 7 7730U, 8 cores / 16 threads |
| OS | Windows 11 (10.0.22631), amd64 |
| Go | go1.27.4 |
| Storage | local NTFS, SQLite in WAL mode |
| Command | `go run ./cmd/gorizon-bench -scenario all -duration 3s -ttft 2ms -chunks 100 -chunk-delay 20ms` |

Peak RSS is `runtime.MemStats.Sys` on Windows; on Linux the same field reads
`/proc/self/status` `VmHWM`.

## End-to-end scenarios

Direct is the same request sent to the mock upstream. Added latency is Gorizon
minus direct. RPS is the Gorizon rate.

| Scenario | Parallel | Direct p50/p95/p99 ms | Gorizon p50/p95/p99 ms | Added p50/p95/p99 ms | RPS | Peak RSS | Goroutines |
|---|---:|---|---|---|---:|---:|---:|
| non-stream JSON | 200 | 2.6 / 4.9 / 6.2 | 7.3 / 33.6 / 48.5 | 4.7 / 28.8 / 42.2 | 19 716 | 74.5 MB | 1 755 |
| SSE, 100 × 20 ms | 1 000 | 949.3 / 2 080.2 / 2 080.2 | 932.3 / 2 087.5 / 2 088.0 | -17.0 / 7.3 / 7.8 | 136 | 90.9 MB | 2 046 |
| SSE through OpenAI → Anthropic | 1 000 | 959.6 / 2 085.5 / 2 085.8 | 939.8 / 2 084.2 / 2 089.4 | -19.8 / -1.3 / 3.6 | 136 | 99.8 MB | 2 126 |

The negative added latencies are measurement noise: a stream lasts about two
seconds because of the mock's chunk delays, and the percentile spread is
larger than the proxy overhead.

## Go micro-benchmarks

`go test -run TestDoesNotExist -bench . -benchmem ./internal/router ./internal/translate`

```
BenchmarkProxyNonStream-16      8730   119995 ns/op   57969 B/op   195 allocs/op
BenchmarkProxySSE-16            7444   166899 ns/op  102013 B/op   283 allocs/op
BenchmarkTranslateStream-16     1891   748792 ns/op  407184 B/op  6053 allocs/op
```

`BenchmarkProxyNonStream` and `BenchmarkProxySSE` call the full HTTP handler
through `httptest`, including client-key authentication, routing, key rotation,
usage accounting and diagnostics. `BenchmarkTranslateStream` feeds a
100-delta Anthropic stream through the OpenAI translator in 64-byte chunks.

## Comparison with 9router and LiteLLM

Measured 2026-11-27 on the same laptop. All three gateways and the load
generator ran on one machine and pointed at one mock upstream, so the only
thing that differs between rows is the gateway.

| Item | Value |
|---|---|
| Gorizon | commit `d698929`, `go build ./cmd/gorizon`, request logging to SQLite on |
| 9router | npm `9router` 0.5.123, its bundled Next.js server (`custom-server.js`), Node 22.23.2, default settings |
| LiteLLM | `litellm[proxy]` 1.111.0, Python 3.12, `litellm --config`, one worker (the default), no database |
| Upstream | `tools/compare/mock`: 2 ms before the first byte; streams send 20 chunks 10 ms apart |
| Load | `tools/compare/load`; stream TTFB is the time to the first chunk with content |
| Memory | Windows working set of the gateway process: right after start, and peak over the whole run |

### One client at a time

The cost a gateway adds to a single request, with no queueing.

| | Direct | Gorizon | 9router | LiteLLM |
|---|---:|---:|---:|---:|
| Non-stream, p50 | 2.59 ms | 2.62 ms | 8.02 ms | 20.35 ms |
| Non-stream, added | | +0.03 ms | +5.43 ms | +17.76 ms |
| Stream, first chunk p50 | 2.85 ms | 3.19 ms | 8.60 ms | 23.03 ms |
| Stream, added | | +0.34 ms | +5.75 ms | +20.18 ms |
| `GET /v1/models`, p50 | 0.31 ms | 0.34 ms | 286 ms | 10.28 ms |

### Under load

| | Direct | Gorizon | 9router | LiteLLM |
|---|---:|---:|---:|---:|
| Non-stream, 50 clients: RPS | 21 887 | 13 408 | 244 | 62 |
| Non-stream, 50 clients: p50 / p99 | 2.10 / 3.18 ms | 3.66 / 6.52 ms | 203 / 291 ms | 797 / 866 ms |
| Stream, 200 clients: RPS | 947 | 947 | 151 | 29 |
| Stream, 200 clients: first chunk p50 / p99 | 2.27 / 3.39 ms | 2.74 / 5.58 ms | 515 / 683 ms | 4 228 / 9 953 ms |
| Errors | 0 | 0 | 0 | 0 |

The stream rows are capped by the mock: 200 clients with 210 ms streams can
reach about 950 requests per second, which direct and Gorizon both hit.

### Memory

| | Gorizon | 9router | LiteLLM |
|---|---:|---:|---:|
| After start | 15 MB | 97 MB | 449 MB |
| Peak during the run | 79 MB | 521 MB | 534 MB |

### Limits of this comparison

- It ran on Windows. LiteLLM is usually deployed on Linux with several
  uvicorn workers, which raises its throughput; per-request overhead stays.
- Every gateway ran with defaults. 9router's token savers were left as
  shipped; LiteLLM ran without a database, so it wrote no spend logs while
  Gorizon logged every request.
- The mock answers instantly, so the numbers show gateway overhead. With a
  real provider, model latency dominates the total.

## Reproducing

```sh
# Full end-to-end table.
go run ./cmd/gorizon-bench -scenario all

# One scenario with custom load.
go run ./cmd/gorizon-bench -scenario sse -concurrency 1000 -duration 10s

# JSON instead of a markdown table.
go run ./cmd/gorizon-bench -scenario nonstream -json

# Micro-benchmarks.
go test -run TestDoesNotExist -bench . -benchmem ./internal/router ./internal/translate

# Gateway comparison: start the mock, point each gateway at it, then load it.
go run ./tools/compare/mock -ttft 2ms -chunks 20 -gap 10ms
go run ./tools/compare/load -url http://127.0.0.1:8080/v1/chat/completions -key "$KEY" -c 1 -d 10s
go run ./tools/compare/load -url http://127.0.0.1:8080/v1/chat/completions -key "$KEY" -c 50 -d 15s
go run ./tools/compare/load -url http://127.0.0.1:8080/v1/chat/completions -key "$KEY" -stream -c 200 -d 15s
```

The benchmark binary and the mock upstream are developer tools and are not
included in release artifacts.
