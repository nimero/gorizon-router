# Anthropic Python

`main.py` speaks the Anthropic Messages protocol to `/v1/messages`. Gorizon
translates it when the selected provider speaks OpenAI.

```sh
export GORIZON_BASE_URL=http://127.0.0.1:8080
export ANTHROPIC_AUTH_TOKEN=sk-grzn-...
python main.py
```

With the official SDK:

```python
from anthropic import Anthropic
client = Anthropic(base_url="http://127.0.0.1:8080", api_key="sk-grzn-...")
print(client.messages.create(
    model="mock-gpt", max_tokens=64,
    messages=[{"role": "user", "content": "hello"}],
).content[0].text)
```
