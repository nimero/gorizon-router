# OpenAI Python

```sh
pip install openai
export OPENAI_BASE_URL=http://127.0.0.1:8080/v1
export OPENAI_API_KEY=sk-grzn-...
python main.py
```

The same request through the official SDK:

```python
from openai import OpenAI
client = OpenAI(base_url="http://127.0.0.1:8080/v1", api_key="sk-grzn-...")
print(client.chat.completions.create(
    model="mock-gpt",
    messages=[{"role": "user", "content": "hello"}],
).choices[0].message.content)
```

`main.py` uses only the standard library so the examples smoke test has no
third-party dependency.
