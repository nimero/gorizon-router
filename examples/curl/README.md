# curl

```sh
export OPENAI_BASE_URL=http://127.0.0.1:8080/v1
export OPENAI_API_KEY=sk-grzn-...
sh request.sh
```

The response includes the diagnostic headers `X-Gorizon-Provider`,
`X-Gorizon-Key-Id`, `X-Gorizon-Attempts`, `X-Gorizon-Cache` and
`X-Gorizon-Cost`. Use `-i` to see them.
