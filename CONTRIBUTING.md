# Contributing

Bug reports, fixes and provider settings are welcome. For a larger change, open
an issue first so the approach can be agreed before you write it.

Security problems do not go into issues: see [SECURITY.md](SECURITY.md).

## Setup

You need Go 1.27. The visual checks also need Node 22 or newer and Chrome or
Edge.

```sh
go build ./...
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
go run ./cmd/gorizon
```

The admin UI is embedded into the binary, so rebuild after editing it.

[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the layout of the code.

## Before you open a pull request

```sh
gofmt -l cmd internal        # must print nothing
go vet ./...
go mod tidy -diff
go test -race ./...
go test -tags e2e -count=1 ./e2e
bash examples/smoke.sh
node scripts/visual-check.mjs   # for changes to the admin UI
```

## Conventions

- Commit subjects follow `type: summary`, such as `feat:`, `fix:`, `docs:` or
  `ci:`. `feat` and `fix` group the release notes.
- Check every error. Validate every external input. Use parameterized SQL.
- Never log keys, tokens, passwords or request bodies.
- Comments explain what the code cannot: one or two lines, no history of the
  change.
- Admin UI strings exist in both English and Russian, and every change works in
  the light and dark themes. Use the CSS variables, not literal colors.
- A change in behaviour comes with a test.

## Adding a provider

Add `examples/providers/<name>.json`, a row in
[examples/providers/README.md](examples/providers/README.md) and the expected
chat URL in `internal/store/provider_examples_test.go`. Link the provider's API
documentation in the pull request.
