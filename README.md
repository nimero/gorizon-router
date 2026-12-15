# Gorizon: self-hosted LLM gateway in Go

[![CI](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml/badge.svg)](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-FFA200.svg)](LICENSE)
![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8.svg)

[Русский](README.ru.md) · **English**

**One endpoint for every model.**

Gorizon is a self-hosted LLM gateway in Go and a lightweight LiteLLM alternative. It accepts requests in OpenAI and Anthropic formats and sends them to any compatible provider, translating between the two, so Claude Code can run on an OpenAI-compatible API. Key rotation, fallback chains and spend tracking.

> Version 0.x: the API, database schema and UI may still change between minor versions. Changes are listed in the [CHANGELOG](CHANGELOG.md).

![Overview: live requests and provider quotas](docs/screenshots/en-dark-overview.png)

## Features

- A key pool per provider with rotation and a pause on rate limits.
- Combos: one model name, several targets and failover.
- Quota, balance and spend tracking.
- Client keys with limits, budgets, expiry dates and allow lists.
- Usage by key and model, one-click model check, backup and configuration transfer from the admin UI.
- HTTP and SOCKS5 proxy pools with a kill switch.
- Response caching: a repeated request is answered from the cache when the key has caching on.
- Automatic model list updates.
- Chat Completions, Responses and Anthropic Messages with format translation, embeddings, audio, images, video and pass-through routes.
- Admin UI in English and Russian, dark and light themes, usable on a phone.
- Two-factor sign-in for the admin UI.

## Performance

Gateway overhead compared with [9router](https://github.com/decolua/9router) and [LiteLLM](https://github.com/BerriAI/litellm).

| | Direct | **Gorizon** | 9router | LiteLLM |
|---|---:|---:|---:|---:|
| Response, one client, p50 | 2.59 ms | **2.62 ms** | 8.02 ms | 20.35 ms |
| First token in a stream, one client, p50 | 2.85 ms | **3.19 ms** | 8.60 ms | 23.03 ms |
| `GET /v1/models`, p50 | 0.31 ms | **0.34 ms** | 286 ms | 10.28 ms |
| Non-stream RPS, 50 clients | 21,887 | **13,408** | 244 | 62 |
| Non-stream p99, 50 clients | 3.18 ms | **6.52 ms** | 291 ms | 866 ms |
| First token p99, 200 streams | 3.39 ms | **5.58 ms** | 683 ms | 9,953 ms |
| Memory after start | | **15 MB** | 97 MB | 449 MB |
| Peak memory | | **79 MB** | 521 MB | 534 MB |

One laptop (Windows 11, Ryzen 7 7730U), a mock upstream, default settings. Method, versions and limits of the measurement: [docs/BENCHMARK.md](docs/BENCHMARK.md).

## Quick start

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)   # keep it: the database cannot be opened without it
docker run -d --name gorizon -p 127.0.0.1:8080:8080 \
  -e GORIZON_MASTER_KEY -v gorizon-data:/app/data \
  ghcr.io/nimero/gorizon-router:latest
docker logs gorizon | grep /admin/setup              # one-time link for the admin password
```

`latest` is the newest release. `edge` is the development build from `main` and may change.

Then in the admin UI at `http://127.0.0.1:8080/admin/`:

1. "Providers & keys" → add a provider, pick a preset, paste keys one per line.
2. Open "Models" and press "Sync from API".
3. "Client keys" → add a key. It is shown once.

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-grzn-..." -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"ping"}]}'
```

Without Docker: download the archive for Linux, macOS or Windows from [Releases](https://github.com/nimero/gorizon-router/releases) or run from source with `go run ./cmd/gorizon` (Go 1.27).

## Connecting clients

| Client | Setting |
|---|---|
| Claude Code | `ANTHROPIC_BASE_URL=http://127.0.0.1:8080`, `ANTHROPIC_AUTH_TOKEN=sk-grzn-...`, `ANTHROPIC_MODEL=<model or combo>` |
| OpenAI SDK, Codex, OpenCode | base URL `http://127.0.0.1:8080/v1`, key `sk-grzn-...` |
| Anthropic SDK | base URL `http://127.0.0.1:8080`, key `sk-grzn-...` |

Claude Code also works through OpenAI-compatible providers. Client examples and setups for 20 providers, local ones included: [examples/](examples).

Responses carry diagnostic headers: `X-Gorizon-Provider`, `X-Gorizon-Attempts`, `X-Gorizon-Cache`, `X-Gorizon-Cost`, `X-Request-Id`. `GORIZON_DIAGNOSTIC_HEADERS=false` turns them off.

## Interface

| | |
|---|---|
| ![Providers and models](docs/screenshots/en-light-providers.png) | ![Combos](docs/screenshots/en-dark-combos.png) |
| ![Client keys](docs/screenshots/en-light-client-keys.png) | ![Logs](docs/screenshots/en-dark-logs.png) |

<p>
  <img src="docs/screenshots/en-dark-mobile-overview.png" width="260" alt="Overview on a phone">
  <img src="docs/screenshots/en-light-mobile-providers.png" width="260" alt="Providers on a phone">
</p>

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `GORIZON_MASTER_KEY` | required | AES-256-GCM key for secrets in the database: 64 hex characters or a passphrase of 32 or more |
| `GORIZON_PORT` | `8080` | HTTP port |
| `GORIZON_LISTEN_ADDR` | `0.0.0.0` | listen address; `127.0.0.1` closes the server to the local network |
| `GORIZON_DATA_DIR` | `./data` | directory of `gorizon.db`, WAL and SHM |
| `GORIZON_ADMIN_PASSWORD` | empty | admin password on first start, instead of the link in the log |
| `GORIZON_COOKIE_SECURE` | `false` | `Secure` flag on the admin cookie; turns itself on with TLS or a trusted `X-Forwarded-Proto: https` |
| `GORIZON_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | whose `X-Forwarded-For`, `CF-Connecting-IP`, `X-Real-IP` to believe |
| `GORIZON_TRUSTED_ORIGINS` | empty | extra Origins for admin changes and live logs |
| `GORIZON_CORS_ALLOWED_ORIGINS` | `*` | Origins allowed to call `/v1/*` and `/custom/*` from a browser |
| `GORIZON_PPROF_ADDR` | empty | loopback address for Go profiles, for example `127.0.0.1:6061` |
| `GORIZON_CURRENCY_SYNC_URL` | empty | exchange rate source when none is set in Settings |
| `GORIZON_CURRENCY_SYNC_FORMAT` | `json` | format of that source: `json`, `cbr`, `ecb` or `xml` |
| `GORIZON_MAX_CUSTOM_BODY_MB` | `512` | body limit for `/custom/*` |
| `GORIZON_MAX_INFLIGHT_BODY_MB` | `512` | total memory budget for request bodies; above it the answer is 503 `server_busy` |
| `GORIZON_DEFAULT_MAX_TOKENS` | `4096` | `max_tokens` for an OpenAI request without a limit that goes to Anthropic |
| `GORIZON_BREAKER_FAILURES` | `5` | failures in a row before a provider is disabled; Settings → Failover overrides the four `GORIZON_BREAKER_*` values |
| `GORIZON_BREAKER_WINDOW` | `60` | failure counting window, seconds |
| `GORIZON_BREAKER_BASE` | `30` | first provider pause, seconds; doubles after that |
| `GORIZON_BREAKER_MAX` | `600` | pause ceiling, seconds |
| `GORIZON_METRICS_TOKEN` | empty | Bearer token for `/metrics`; without it metrics are loopback only |
| `GORIZON_DIAGNOSTIC_HEADERS` | `true` | `X-Gorizon-*` response headers |
| `TZ` | system | time zone |

## Operations

<details>
<summary>Docker Compose, image tags, backup</summary>

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
export GORIZON_ADMIN_PASSWORD=change-me
docker compose up -d            # published image; build from source with up -d --build
curl http://127.0.0.1:8080/healthz
```

Data lives in the `gorizon-data` volume and is removed only by `docker compose down -v`.

| Tag | When it appears |
| --- | --- |
| `latest`, `X.Y.Z`, `X.Y` | stable release, tag `vX.Y.Z` |
| `edge` | development build, manual CI run |
| `sha-<sha>` | every publication, to pin a commit |

Platforms: `linux/amd64` and `linux/arm64`.

Backup: stop the container so the WAL stays still, then archive the volume.

```sh
docker compose stop gorizon-router
docker run --rm -v gorizon-data:/data:ro -v "$PWD/backups:/backup" \
  alpine tar czf "/backup/gorizon-$(date +%F-%H%M).tar.gz" -C /data .
docker compose start gorizon-router
```

Restore into an empty volume:

```sh
docker compose down && docker volume rm gorizon-data && docker volume create gorizon-data
docker run --rm -v gorizon-data:/data -v "$PWD/backups:/backup:ro" \
  alpine sh -c 'tar xzf /backup/gorizon-YYYY-MM-DD-HHMM.tar.gz -C /data && chown -R 10001:10001 /data'
docker compose up -d
```

Keep the master key apart from the archive.

Release `checksums.txt` signatures are verified with cosign keyless:

```sh
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/nimero/gorizon-router/.github/workflows/release.yml@refs/tags/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```

</details>

## Security

- Provider keys and proxy addresses are encrypted with `GORIZON_MASTER_KEY`; client keys are stored only as hashes.
- The admin UI sign-in is a password with an attempt limit and an optional second factor. If the phone and recovery codes are lost: `gorizon disable-2fa` (in Docker `docker compose exec gorizon-router gorizon-router disable-2fa`).
- The kill switch never lets a request bypass its assigned proxy.
- A key budget can be slightly exceeded by parallel requests.

Reporting vulnerabilities: [SECURITY.md](SECURITY.md).

## Development

```sh
go build ./...
go test -race ./...
node scripts/visual-check.mjs   # needs Node 22+ and Chrome or Edge
node scripts/screenshots.mjs    # retakes the README and site screenshots
```

Code layout and conventions: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## License

[MIT](LICENSE).
