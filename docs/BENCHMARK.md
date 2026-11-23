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
```

The benchmark binary and the mock upstream are developer tools and are not
included in release artifacts.
