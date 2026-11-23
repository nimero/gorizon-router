# OpenAI Node

Requires Node 22 or newer (built-in `fetch`).

```sh
export OPENAI_BASE_URL=http://127.0.0.1:8080/v1
export OPENAI_API_KEY=sk-grzn-...
node index.mjs
```

With the official SDK:

```js
import OpenAI from 'openai'
const client = new OpenAI({ baseURL: 'http://127.0.0.1:8080/v1', apiKey: 'sk-grzn-...' })
const response = await client.chat.completions.create({
  model: 'mock-gpt',
  messages: [{ role: 'user', content: 'hello' }],
})
console.log(response.choices[0].message.content)
```
