# OpenAI Responses API

`POST /v1/responses` is passed through to providers that support the Responses
API, and translated to Chat Completions (then to Anthropic when needed) for
everyone else. `previous_response_id`, `store: true` and built-in tools are
rejected with `400 unsupported_for_provider` because Gorizon is stateless.

```sh
export OPENAI_BASE_URL=http://127.0.0.1:8080/v1
export OPENAI_API_KEY=sk-grzn-...
sh request.sh
```

Codex and the OpenAI Agents SDK use the same endpoint through
`OPENAI_BASE_URL=http://127.0.0.1:8080/v1`.
