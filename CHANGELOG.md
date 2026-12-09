# Changelog

Notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[semantic versioning](https://semver.org/).

## Unreleased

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

