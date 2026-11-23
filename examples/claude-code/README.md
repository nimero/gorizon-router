# Claude Code through Gorizon

Claude Code speaks the Anthropic Messages protocol. Point it at Gorizon and use
any provider, including an OpenAI-compatible one: Gorizon translates the
request and the streaming response.

```sh
export ANTHROPIC_BASE_URL=http://127.0.0.1:8080
export ANTHROPIC_AUTH_TOKEN=sk-grzn-...
export ANTHROPIC_MODEL=mock-gpt
claude
```

`ANTHROPIC_AUTH_TOKEN` is a Gorizon client key, not an upstream Anthropic key.
The provider row must have `api_protocol=openai` for OpenAI-compatible
providers; the router sends `anthropic-version` only to Anthropic upstreams.

Tool use, images, system prompts and `thinking` budgets are translated. If the
client asks for `logprobs`, `n > 1` or `response_format: json_schema`, the
request is rejected with `400 unsupported_for_provider` instead of silently
dropping the field.
