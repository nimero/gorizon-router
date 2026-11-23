// OpenAI Chat Completions through Gorizon with the built-in fetch.
const base = process.env.OPENAI_BASE_URL || 'http://127.0.0.1:8080/v1'
const key = process.env.OPENAI_API_KEY
const model = process.env.GORIZON_MODEL || 'mock-gpt'

const response = await fetch(base.replace(/\/$/, '') + '/chat/completions', {
  method: 'POST',
  headers: {
    Authorization: 'Bearer ' + key,
    'Content-Type': 'application/json',
  },
  body: JSON.stringify({ model, messages: [{ role: 'user', content: 'hello' }] }),
})
if (!response.ok) {
  console.error(response.status, await response.text())
  process.exit(1)
}
const payload = await response.json()
console.log(payload.choices[0].message.content)
