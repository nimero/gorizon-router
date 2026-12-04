# Providers

Ready settings for 20 providers. Each `.json` file is the body of
`POST /admin/providers`; `add.sh` sends it and adds your key.

```sh
export GORIZON_ADMIN_PASSWORD=...        # plus GORIZON_ADMIN_CODE with 2FA on
export PROVIDER_API_KEY=...              # the provider's key; not needed for local servers
./add.sh deepseek
```

The same values can be typed into the admin UI under "Providers & keys".

## Cloud

| File | Base URL | Notes |
|---|---|---|
| `openai` | `https://api.openai.com` | |
| `anthropic` | `https://api.anthropic.com` | Anthropic protocol, `x-api-key` |
| `gemini` | `https://generativelanguage.googleapis.com/v1beta/openai` | OpenAI compatibility endpoint |
| `mistral` | `https://api.mistral.ai` | compat profile for fields Mistral rejects |
| `deepseek` | `https://api.deepseek.com` | compat profile |
| `xai` | `https://api.x.ai` | |
| `groq` | `https://api.groq.com/openai` | |
| `openrouter` | `https://openrouter.ai/api` | attribution headers |
| `together` | `https://api.together.ai` | |
| `fireworks` | `https://api.fireworks.ai/inference` | |
| `cerebras` | `https://api.cerebras.ai` | |
| `cohere` | `https://api.cohere.ai/compatibility` | `stream_options` is stripped |
| `qwen` | `https://dashscope-intl.aliyuncs.com/compatible-mode` | international region; keys are bound to a region |
| `moonshot` | `https://api.moonshot.ai` | China mainland: `api.moonshot.cn` |
| `zai` | `https://api.z.ai/api/paas/v4` | Coding Plan keys use `.../api/coding/paas/v4` |
| `opencode-go` | `https://opencode.ai/inference/go` | sends a session header per conversation |

## Local

| File | Base URL | Start the server |
|---|---|---|
| `ollama` | `http://localhost:11434` | `ollama serve` |
| `lm-studio` | `http://localhost:1234` | start the server in the app |
| `vllm` | `http://localhost:8000` | `vllm serve <model>` |
| `llama-cpp` | `http://localhost:8081` | `llama-server -m <model.gguf> --port 8081` (Gorizon already uses 8080) |

When Gorizon runs in Docker, `localhost` is the container itself. Use the host
instead (on Linux also pass `--add-host=host.docker.internal:host-gateway`):

```sh
PROVIDER_BASE_URL=http://host.docker.internal:11434 ./add.sh ollama
```

## What was checked

The tests in this repository load every file and check the URL Gorizon builds
for it. Addresses were taken from provider documentation. They have not been
called with real keys, and model list sync may be unavailable at some
providers: add models by hand in that case.
