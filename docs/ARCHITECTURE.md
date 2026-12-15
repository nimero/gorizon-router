# Gorizon: how it works

A reference for people who read or change the code. How to use the router is described in the [README](../README.md).

## Layout

```
gorizon-router/
├── cmd/gorizon/          # entry point: environment, workers, HTTP, graceful shutdown
├── internal/
│   ├── adminauth/        # bcrypt, JWT in an HttpOnly cookie, brute-force guard
│   ├── domain/           # pure domain: types that make invalid states impossible
│   ├── cache/            # BOUNDARY 1: hot path, an immutable snapshot behind an atomic pointer
│   ├── compress/         # context compression: tool truncation and a sliding window
│   ├── currency/         # converting cost to the base currency
│   ├── customroute/      # registry of /custom/* -> provider (longest prefix)
│   ├── totp/             # TOTP (RFC 6238) and recovery codes for the admin second factor
│   ├── store/            # BRIDGE: SQLite -> snapshot (the only writer of the cache)
│   ├── retention/        # TTL worker: folds logs into daily_stats (7 days), cleans response_cache
│   ├── db/               # BOUNDARY 3: SQLite (WAL), pragmas, embedded SQL migrations
│   │   └── migrations/
│   ├── keypool/          # provider key rotation, cooldown (429), dead keys (401/402)
│   ├── livetail/         # SSE hub of live events for the admin UI
│   ├── quota/            # quotas: header parsing, sliding window, balance poller
│   ├── proxy/            # BOUNDARY 2: RoundTripper, proxy pools, sticky, health checks, kill switch
│   ├── ratelimit/        # RPM, RPD and TPM of client keys over sliding windows
│   ├── requestlog/       # asynchronous batched writer of request_logs (overflow drops, never blocks)
│   ├── router/           # BOUNDARY 4: HTTP /v1 auth, /v1/models, streaming proxy, combos
│   ├── videotask/        # video task_id -> provider and key
│   ├── webui/            # embedded admin UI (HTML, CSS, JS without a build step)
│   └── runtimepersist/   # background flush of key state, quota and limit windows to SQLite
├── Dockerfile            # multi-stage: Go build -> alpine, nonroot
└── docker-compose.yml    # port, data volume, healthcheck
```

## Domain glossary

| Term | Meaning |
| --- | --- |
| Model | A normalized provider model. `PublicID` (the alias, otherwise `ModelID`) is what a client asks for; `ModelID` is what goes to the provider. |
| Modality | The kind of work a model does: `chat`, `embedding`, `tts`, `stt`, `image`, `video`, `rerank`. |
| ClientKey | A virtual `sk-grzn-...` key for client applications. Cache and logs hold only its SHA-256 hash and prefix. |
| ProviderKey | One upstream key or account in a provider's pool. States: `active`, `cooldown`, `exhausted`, `disabled`. |
| Cooldown | A key is frozen until `cooldown_until` after a 429 or an exhausted subscription window. The wait comes from `Retry-After` or `x-ratelimit-reset*` (the longest wins), 60 s by default, 30 min at most. |
| Dead key | A key the upstream rejected (401/402). Status `exhausted`; a 429 does not revive it. |
| Rotation | How a key is picked inside a provider: `round_robin` (smooth, weighted), `least_used`, `failover` (the first by id is primary). |
| Passive sniffing | Reading remaining quota from provider response headers (`x-ratelimit-*`, `anthropic-ratelimit-*`) without delaying the stream. |
| Rolling window | A local count of requests and tokens over a window (`quota_config_json`: `{"requests":45,"window":"5h"}`) for providers without precise headers. |
| Quota poller | Background balance polling by `providers.balance_probe_json` for each active key. The interval is configured (1 minute to 24 hours), errors back off up to 1 hour and do not change the key state. |
| Combo | A virtual model name with a chain of targets. `fallback` goes in order, `weighted_round_robin` picks by weight, `cheapest_first` sorts by price, `least_latency` by the provider latency EWMA. |
| TTFT | In logs: time from the request to the first generated output of a stream (text, reasoning or a tool call); empty for plain responses. Metrics and `least_latency` measure the time to upstream headers. In a combo chain a silent upstream is cancelled after the first-byte timeout (10 s by default, set under Settings → Failover, per combo or per step) and the request moves to the next target. That timeout is not counted as a provider failure. |
| RPM / TPM / RPD | Client key limits: requests per minute, requests over a sliding 24 hours, tokens per minute. RPM and RPD are checked before a request; TPM is filled from `usage` in JSON and SSE (OpenAI `usage`, Anthropic `input_tokens`/`output_tokens`). `0` means no limit. |
| IP ACL | `allowed_ips_json` of a key: IP and CIDR list. Another address gets 403 `ip_not_allowed` before any provider call, and the attempt is logged with `client_ip`. The address comes from the socket; `X-Forwarded-For`, `CF-Connecting-IP` and `X-Real-IP` are read only from `GORIZON_TRUSTED_PROXIES`. |
| Upstream routing | `models.upstream_config_json`: `order`, `ignore`, `allow_fallbacks`, `quantizations`, `sort`, `extra_body`, `extra_headers`. For aggregators a `"provider"` object is injected into the JSON body, and the actual host from the response goes to `request_logs.sub_provider`. |
| Budget | A key's spending limit in the base currency. Spend is counted in memory, written to SQLite every 15 s and follows `reset_period` (daily/monthly); an exhausted budget answers 402 before any provider call. |
| Async writer | `requestlog.Writer`: a buffered channel and batched inserts into `request_logs`; on overflow the event is dropped (`Dropped` counter), and the HTTP response never waits for SQLite. The queue is drained on shutdown. |
| Cost | `prompt*input_price + completion*output_price` per 1M tokens. Currency: `models.currency`, otherwise `providers.price_currency`, otherwise the base one from `settings["currency"]`. |
| Price currency | `providers.price_currency` sets the currency of a provider's prices. An empty `models.currency` inherits it; `POST /admin/providers/{id}/models/reset-currency` with `{"scope":"all"\|"sync"}` clears explicit model currencies. |
| Balance probe | `providers.balance_probe_json`: path, method, JSON paths of the fields, currency, divisor, interval and auth override. Presets for OpenRouter and DeepSeek, tested with `POST /admin/providers/{id}/balance-probe/test`. |
| Video task | `POST /v1/video/generations` returns an id and stores id -> provider and key. Only the owning client key may poll it, with the same provider key that created the task; mappings live 30 days, at most 1000 per key. |
| Custom route | A prefix from `settings["custom_routes"]` (`{"routes":[{"prefix":"/custom/x","provider_id":1}]}`) is proxied as is: same method, body and query, with Gorizon applying auth, limits and proxy pools. A key with a non-empty `allowed_models` needs an explicit `custom:<prefix>` grant. |
| Compression | `compression_config_json` of a key: truncating tool output in the middle and a sliding window (system prompt and the last N messages). Tokens are estimated as `bytes/4`. |
| Live Tail | `GET /admin/logs/stream` (SSE) streams request events; a slow subscriber loses events but never blocks the proxy. Needs an admin session. |
| Admin session | `POST /admin/login` checks the bcrypt hash in `settings[admin_password_hash]` and sets a JWT (HS256) in an HttpOnly SameSite=Strict cookie; 5 failures from one IP in 5 minutes give 429. |
| Admin 2FA | Optional second factor: `settings[admin_totp]` (secret, last accepted step, recovery code hashes) is encrypted with the master key and hidden from the settings API. `POST /admin/login` takes `code`; `GET /admin/2fa`, `POST /admin/2fa/setup`, `/enable`, `/disable`. An accepted code cannot be replayed, enabling ends other sessions, and `gorizon disable-2fa` is the way back in. |
| Key expiry | `client_keys.expires_at` (Unix seconds, NULL never). An expired key gets 401 `api_key_expired` before IP, budget and rate checks. |
| Model check | `POST /admin/providers/{id}/models/{modelID}/check` sends one chat request through the normal pipeline, so it spends tokens and affects key cooldowns like any request. It is not written to the request log. |
| Backup | `POST /admin/backup` with the password streams a `VACUUM INTO` copy; secrets in it stay sealed with the master key. |
| Transfer | `POST /admin/export` with the password returns the configuration encrypted with it (Argon2id, AES-256-GCM); `POST /admin/import` needs the server password and the file password, works only on an empty server and reseals secrets with its master key. Admin login settings, logs and runtime state never move. New configuration columns must be added to `store.transferTables` (a test enforces it). |
| Usage | `GET /admin/usage?days=` sums raw `request_logs` with `daily_stats` (by key) and `daily_model_stats` (by requested model). Model totals older than 7 days exist only from migration 0025 on. |
| Model sync | `router.RunModelSync` syncs providers with `auto_sync_models` every `settings["model_sync_hours"]` hours (24 by default, `0` off), the same way as the button: new models and empty fields. The last run is in `model_sync_at`. |
| Runtime state | `runtimepersist` writes key state, quota windows, budgets and client RPM/TPM/RPD windows every 15 seconds and on shutdown. |
| Currency sync | The `currency.Syncer` worker fetches rates from `settings["currency_sync"]` (JSON, CBR XML, ECB XML or a custom XML mapping) and swaps the live converter atomically; manual rates work without it. |
| Admin UI | `/admin/` is embedded with `embed`: square industrial tokens, monospaced data, dark and light themes kept in localStorage, English and Russian in `settings["ui_language"]`. |
| Admin reads | `GET /admin/providers`, `/admin/client-keys`, `/admin/combos`, `/admin/proxies`, `/admin/settings`, `/admin/status`, `/admin/quotas` need an admin session. Keys are masked, proxy URLs lose their credentials, secret settings read `[redacted]`. |
| Admin CRUD | `POST/PUT/PATCH/DELETE` on `/admin/providers`, their `/keys` and `/models`, `/admin/combos`, `/admin/client-keys`, `/admin/proxy-pools` and their `/proxies`, `/admin/settings`; `POST /admin/providers/{id}/models/sync`, `/models/reset-currency`, `/balance-probe/test`, `/admin/currency/sync`; `PUT /admin/password`. After a write the hot snapshot, key pool and quotas reload without a restart. |
| Admin language | `PUT /admin/settings/ui_language` with `{"value":"en\|ru"}`; `/admin/session` returns it for the first render. |
| Admin quotas | `GET /admin/quotas`: runtime windows per provider key and the last upstream observation (balance, remaining, reset), from `quota.Registry` memory without SQLite on the hot path. |
| Provider key reset | `POST /admin/providers/{providerID}/keys/{keyID}/reset` clears cooldown or exhausted, writes `status='active'` and updates the live pool. |
| Log history | `GET /admin/logs?limit=&client_key_id=&provider_key_id=&model=&status=&cache=1&client_ip=`: up to 500 latest `request_logs` rows, newest first, with `client_ip`, `sub_provider` and the stream flag. |
| Snapshot | An immutable slice of hot state, published by swapping a pointer. |
| daily_stats | Compact daily totals per client key, filled by the retention worker before logs are deleted; `client_key_id = 0` is a request without a key. |
| Retention | Logs live 7 days: totals are folded into `daily_stats` in the same transaction. Expired `response_cache` rows and video mappings older than 30 days go in the same pass. |
| Provider | An upstream AI service in hot state: name, type, base URL, proxy pool. Credentials are kept apart in `provider_keys`. |
| Kill switch | With a pool assigned and no healthy proxy at request time, the request is blocked (`ErrKillSwitchTriggered` -> 503) and never falls back to a direct connection. A dead sticky proxy also blocks instead of rotating. The admin API refuses a kill switch without a pool and refuses to delete a pool a kill-switch provider uses (409). |
| Sticky proxy | A proxy pinned to one provider key (`provider_keys.sticky_proxy_id`), so its requests leave from one address. |
| Route | Request metadata in the context: provider -> proxy pool -> sticky proxy. The router computes it, `proxy.State` executes it. |
| Health check | An HTTP probe of each proxy every `check_interval_sec` of its pool (60 s by default, 5 s at least) against `health_check_url` with RTT; an empty URL means a TCP ping. `2xx`, `3xx` and `401/403/404/429` from the target count as a working tunnel; `407` and `5xx` from the proxy itself give `alive=false`. The flag starts `false` (fail closed). A forward proxy resolves the target on its side: netguard protects the connection to the proxy, not the destination. |

## Compatibility profiles

A provider may store `compat_json`: declarative rewrites for APIs that differ from OpenAI. It is parsed when the provider loads, never on the hot path.

| Field | What it does |
| --- | --- |
| `strip_fields` | removes fields from the JSON root |
| `rename_fields` | renames fields; chains are not allowed |
| `role_mapping` | replaces roles in `messages` |
| `merge_consecutive_roles` | merges consecutive messages of one role; leaves `tool` and messages with `tool_calls` |
| `strip_empty_tool_content` | removes empty `content` next to `tool_calls` |
| `auth_header`, `auth_prefix` | a custom header and prefix; `"auth_prefix": ""` sends the key as is |
| `extra_headers` | static headers |
| `endpoint_overrides` | exact path replacement, for example `/v1/chat/completions` -> `/chat/completions` |
| `session_header` | name of a header that receives a conversation id when the client sent none |

Body rewrites run after the model's `upstream_config_json` and only on JSON requests. Custom routes skip them.

The admin UI has presets for Mistral, DeepSeek, Gemini, OpenCode Go and OpenRouter. The OpenCode Go preset sets `User-Agent` and `session_header: "x-opencode-session"`: Gorizon sends a value that is stable per conversation (a hash of the client key and the opening turns) and never overwrites the client's own.

`compat_json` is stored in plain text: do not put API keys there. Secrets live in `provider_keys`.

## Known boundaries

- Runtime state is written every 15 seconds and on shutdown: a crash loses the last seconds, and a quota window comes back as a total without its history.
- Without remaining quota in headers and without a balance probe, usage is counted from our own requests in a sliding window.
- Conditional combos, cost routing and context compression estimate size as `bytes/4`.
- An OpenAI-protocol stream asks for `stream_options.include_usage` and hides the extra chunk from the client; a 400 naming the option is retried without it. If `usage` never arrives, the completion and the prompt text are estimated as `bytes/4`.
- `/custom/*` switches keys on 401, 402 and 429 only for a body of known length up to 1 MiB and with two or more keys; everything else is streamed without a retry.

## Conventions

- A limit of `0` means no limit (RPM, TPM, budget).
- Time in the database is Unix seconds (INTEGER); NULL means not set.
- All tables are STRICT and enumerations are guarded by CHECK: an invalid value is not written.
- The hot path (`/v1/models`, client key validation) never touches SQLite.
