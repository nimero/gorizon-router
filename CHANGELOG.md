# Changelog

Notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[semantic versioning](https://semver.org/).

## Unreleased

## 0.1.3 - 2026-12-21

### Added

- The footer shows the response cache size and entry count.
- Settings has a button that clears the response cache.

### Fixed

- The footer memory figure is now the process's resident memory on Linux and
  Windows. It used to show everything the Go runtime had reserved, including
  memory already returned to the system. On other systems it is labelled Go
  memory.

## 0.1.2 - 2026-12-15

### Security

- Built with Go 1.27.5 and `golang.org/x/net` 0.64.0, which fix the HTTP/2 issues
  GO-2026-7051 and GO-2026-7052 in the standard library and `x/net`.

### Added

- Failover settings in Settings: first-byte, response-header and stream-idle
  timeouts, retries, and the provider pause thresholds. They apply without a
  restart. The same timeout and a retry count can be set per combo and per step.
- `provider/model` addressing, for example `opencode-go/deepseek-v4-pro`, and a
  provider Priority that orders providers serving the same model name.
  `/v1/models` lists the addressed form for shared names.
- The provider pause shows its cause (timeout, 5xx, connection) and the failure
  count; each key shows its last result, such as `HTTP 429`.

### Changed

- The default first-byte timeout is 10 seconds instead of 3.
- A first-byte timeout no longer counts as a provider failure, so a slow model
  does not pause the provider's other models.
- Models with the same name now follow provider priority and id, not the order
  they were created in.
- The `NOT IN API` marker sits beside the model name, and modality lists show
  kinds (`image`, `audio`) instead of every MIME type.

## 0.1.1 - 2026-12-09

### Added

- Request history shows the path a fallback took: which targets were skipped or
  failed, and why (breaker open, no usable key, timeout, upstream status).
- Model sync records each model's input and output modalities from `/v1/models`
  and flags models the upstream no longer lists. A full sync overwrites the
  modalities of synced models.
- Delete all models of a provider, or only those missing from the upstream list.

### Changed

- A 5xx or a timeout on one model no longer blocks the other models of the same
  provider in a combo; the next step is tried before the chain moves on.
- One "reset currency" action per provider instead of two.

## 0.1.0 - 2026-12-09

First public release.

### Added

- Provider key pools with rotation and cooldown, combos with failover, quota and
  spend tracking.
- Client keys with rate limits, budgets, model and IP allow lists.
- HTTP and SOCKS5 proxy pools with a kill switch, response caching.
- OpenAI Chat Completions, Responses and Anthropic Messages with translation.
- Admin UI in English and Russian with dark and light themes.
- Two-factor authentication for the admin login.
- Scheduled model list sync.
- Client key expiry, usage by key and model, model check and database backup in
  the admin UI.
- Password-encrypted export and import of the configuration.
- Settings for 20 providers in `examples/providers`.
- One request journal with a live toggle and a counter of new requests, in
  place of the separate Online and History tabs.
- Provider search that also matches models and shows the matching ones.
- A panel with the OpenAI and Anthropic base addresses on the client keys page.
- Settings grouped into account, currency and data, with the rates and the rate
  source folded.

### Upgrading from edge builds

- A combo step stores its provider as well as the model, and requests go only to
  that provider. Steps saved before 0.1.0 have no provider and still go to every
  provider that serves the model; open the combo and save it again to pin them.

