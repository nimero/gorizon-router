#!/usr/bin/env node
import http from 'node:http'
import { promises as fs } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { ROOT, adminCall, buildServer, connect, evaluate, freePort, launchChrome, loginCookie, sleep, startServer, stopServer, waitFor } from './lib/harness.mjs'

const PASSWORD = 'screenshots-demo-password'
const SITE_OUT = path.join(ROOT, 'site', 'assets', 'shots')
const README_OUT = path.join(ROOT, 'docs', 'screenshots')
const README_SHOTS = new Set([
  'en-dark-combos', 'en-dark-logs', 'en-dark-mobile-overview', 'en-dark-overview',
  'en-light-client-keys', 'en-light-mobile-providers', 'en-light-providers',
  'ru-dark-combos', 'ru-dark-logs', 'ru-dark-overview', 'ru-light-providers',
])
const DESKTOP = { width: 1440, height: 900, mobile: false }
const MOBILE = { width: 390, height: 844, mobile: true }
const DESKTOP_SECTIONS = ['overview', 'providers', 'combos', 'client-keys', 'logs']
const MOBILE_SECTIONS = ['overview', 'providers', 'client-keys']
const READY = {
  overview: `document.getElementById('quotas-loading').hidden && !document.getElementById('quotas-list').hidden`,
  logs: `document.getElementById('history-loading').hidden && document.getElementById('history-rows').children.length > 0`,
  providers: `document.getElementById('providers-loading').hidden && !document.getElementById('providers-list').hidden`,
  combos: `document.getElementById('combos-loading').hidden && !document.getElementById('combos-list').hidden`,
  'client-keys': `document.getElementById('client-keys-loading').hidden && !document.getElementById('client-keys-table').hidden`,
  settings: `document.getElementById('settings-loading').hidden && (!document.getElementById('settings-table').hidden || !document.getElementById('settings-empty').hidden)`,
}

const PROVIDERS = [
  {
    name: 'openai', type: 'openai', url: 'https://api.openai.com', keys: [['team-main', 3], ['team-spare', 1]],
    models: [
      { id: 'gpt-4o-mini', alias: 'fast', input: 0.15, output: 0.6 },
      { id: 'gpt-4o', alias: 'smart', input: 2.5, output: 10, image: true },
    ],
  },
  {
    name: 'deepseek', type: 'openai', url: 'https://api.deepseek.com', keys: [['primary', 1]],
    models: [
      { id: 'deepseek-chat', alias: 'deepseek-chat', input: 0.27, output: 1.1 },
      { id: 'deepseek-reasoner', alias: 'reasoner', input: 0.55, output: 2.19 },
    ],
  },
  {
    name: 'openrouter', type: 'openai', url: 'https://openrouter.ai/api', keys: [['personal', 1], ['backup', 1]],
    models: [
      { id: 'meta-llama/llama-3.3-70b-instruct', alias: 'llama-70b', input: 0.13, output: 0.4 },
      { id: 'qwen/qwen-2.5-coder-32b-instruct', alias: 'coder', input: 0.07, output: 0.16 },
    ],
  },
  {
    name: 'groq', type: 'openai', url: 'https://api.groq.com/openai', keys: [['free-tier', 1]],
    models: [{ id: 'llama-3.3-70b-versatile', alias: 'groq-llama', input: 0.59, output: 0.79 }],
  },
  {
    name: 'moonshot', type: 'openai', url: 'https://api.moonshot.ai', keys: [['primary', 1]],
    models: [{ id: 'kimi-k2', alias: 'kimi-k2', input: 0.6, output: 2.5 }],
  },
]

const CLIENTS = [
  { name: 'claude-code', models: ['smart-chat', 'coding', 'long-context'], rpm: 120, rpd: 20000, tpm: 400000, budget: 25, period: 'monthly', cache: false, share: 8 },
  { name: 'cursor-team', models: ['coding', 'fast', 'cheap-first'], rpm: 60, rpd: 8000, tpm: 200000, budget: 10, period: 'daily', cache: true, share: 6 },
  { name: 'ci-bot', models: ['cheap-first'], rpm: 30, rpd: 5000, tpm: 100000, budget: 5, period: 'monthly', cache: true, share: 3 },
  { name: 'staging-app', models: ['smart-chat', 'fast', 'reasoner'], rpm: 20, rpd: 2000, tpm: 60000, budget: 3, period: 'monthly', cache: false, share: 2 },
]

const COMBOS = [
  {
    name: 'smart-chat', strategy: 'fallback',
    steps: [['openai', 'smart'], ['deepseek', 'deepseek-chat'], ['openrouter', 'llama-70b']],
  },
  {
    name: 'cheap-first', strategy: 'cheapest_first',
    steps: [['openai', 'fast'], ['deepseek', 'deepseek-chat'], ['groq', 'groq-llama']],
  },
  {
    name: 'coding', strategy: 'weighted_round_robin',
    steps: [['openrouter', 'coder', 2], ['deepseek', 'deepseek-chat', 1], ['moonshot', 'kimi-k2', 1]],
  },
  {
    name: 'long-context', strategy: 'conditional',
    steps: [['openai', 'fast'], ['moonshot', 'kimi-k2'], ['openai', 'smart']],
    config: { context_threshold: 64000, long_context_model: 'kimi-k2', image_model: 'smart' },
  },
]

const SAMPLES = [
  'Explain the difference between a mutex and a semaphore.',
  'Write a SQL query that returns the top five customers by revenue.',
  'Summarise this changelog in three bullet points.',
  'Refactor this function to remove the nested loops.',
  'Why does my goroutine leak after the context is cancelled?',
  'Translate the release notes into Russian.',
  'Draft a commit message for the diff below.',
]

function startMock(port) {
  let counter = 0
  const server = http.createServer((req, res) => {
    const chunks = []
    req.on('data', (chunk) => chunks.push(chunk))
    req.on('end', () => {
      counter++
      const provider = req.url.split('/')[1] || 'mock'
      let payload = {}
      try {
        payload = JSON.parse(Buffer.concat(chunks).toString() || '{}')
      } catch {}
      if (!req.url.includes('/chat/completions')) {
        res.writeHead(404, { 'Content-Type': 'application/json' })
        res.end('{"error":{"message":"not found"}}')
        return
      }
      if (provider === 'openrouter' && counter % 11 === 0) {
        res.writeHead(429, { 'Content-Type': 'application/json', 'Retry-After': '45' })
        res.end('{"error":{"message":"rate limited"}}')
        return
      }
      const prompt = 180 + ((counter * 97) % 1700)
      const completion = 60 + ((counter * 53) % 520)
      const headers = {
        'x-ratelimit-limit-requests': '500',
        'x-ratelimit-remaining-requests': String(500 - (counter % 140)),
        'x-ratelimit-limit-tokens': '200000',
        'x-ratelimit-remaining-tokens': String(200000 - ((counter * 911) % 60000)),
      }
      const delay = 90 + ((counter * 37) % 420)
      const usage = { prompt_tokens: prompt, completion_tokens: completion, total_tokens: prompt + completion }
      setTimeout(() => {
        if (payload.stream) {
          res.writeHead(200, { 'Content-Type': 'text/event-stream', ...headers })
          for (const word of ['Here', ' is', ' a', ' short', ' answer.']) {
            res.write(`data: ${JSON.stringify({ id: 'demo', model: payload.model, choices: [{ delta: { content: word } }] })}\n\n`)
          }
          res.write(`data: ${JSON.stringify({ id: 'demo', model: payload.model, choices: [], usage })}\n\n`)
          res.end('data: [DONE]\n\n')
          return
        }
        res.writeHead(200, { 'Content-Type': 'application/json', ...headers })
        res.end(JSON.stringify({
          id: 'demo', object: 'chat.completion', model: payload.model,
          choices: [{ index: 0, message: { role: 'assistant', content: 'Here is a short answer.' }, finish_reason: 'stop' }],
          usage,
        }))
      }, delay)
    })
  })
  return new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(port, '127.0.0.1', () => resolve(server))
  })
}

async function seed(base, cookie, mockBase) {
  const call = (method, url, body) => adminCall(base, cookie, method, url, body)
  const providerIDs = {}
  const modelAlias = {}
  for (const spec of PROVIDERS) {
    const provider = await call('POST', '/admin/providers', {
      name: spec.name,
      type: spec.type,
      base_url: `${mockBase}/${spec.name}`,
      enabled: true,
      key_rotation: 'round_robin',
      auth_scheme: 'bearer',
      price_currency: 'USD',
    })
    providerIDs[spec.name] = provider.id
    for (const [index, [keyName, weight]] of spec.keys.entries()) {
      await call('POST', `/admin/providers/${provider.id}/keys`, {
        name: keyName,
        api_key: `sk-demo-${spec.name}-${index}-0000000000000000`,
        weight,
        quota_requests: index === 0 ? 500 : 0,
        quota_tokens: index === 0 ? 2000000 : 0,
        quota_window_seconds: index === 0 ? 18000 : 0,
      })
    }
    for (const model of spec.models) {
      await call('POST', `/admin/providers/${provider.id}/models`, {
        model_id: model.id,
        alias: model.alias,
        modality: 'chat',
        modalities: model.image ? ['chat', 'image'] : ['chat'],
        input_price: model.input,
        output_price: model.output,
        currency: 'USD',
        context_length: 128000,
        enabled: true,
      })
      modelAlias[model.alias] = spec.name
    }
  }

  for (const combo of COMBOS) {
    await call('POST', '/admin/combos', {
      name: combo.name,
      strategy: combo.strategy,
      targets: combo.steps.map(([provider, model, weight]) => ({ model, provider_id: providerIDs[provider], weight: weight || 1 })),
      config: combo.config || {},
    })
  }

  const keys = []
  for (const client of CLIENTS) {
    const created = await call('POST', '/admin/client-keys', {
      name: client.name,
      allowed_models: client.models,
      rpm_limit: client.rpm,
      rpd_limit: client.rpd,
      tpm_limit: client.tpm,
      budget_limit: client.budget,
      reset_period: client.period,
      cache_enabled: client.cache,
      active: true,
    })
    keys.push({ ...client, secret: created.key })
  }
  await call('POST', '/admin/client-keys', { name: 'old-prototype', active: false })
  return { keys, providerIDs }
}

async function publishProviderURLs(base, cookie, providerIDs) {
  for (const spec of PROVIDERS) {
    await adminCall(base, cookie, 'PUT', `/admin/providers/${providerIDs[spec.name]}`, {
      name: spec.name,
      type: spec.type,
      base_url: spec.url,
      enabled: true,
      key_rotation: 'round_robin',
      auth_scheme: 'bearer',
      price_currency: 'USD',
    })
  }
}

async function sendTraffic(base, keys) {
  const jobs = []
  let n = 0
  for (const client of keys) {
    for (let i = 0; i < client.share * 6; i++) {
      jobs.push({ client, model: client.models[(i + n) % client.models.length], index: n++ })
    }
  }
  jobs.push({ client: keys[0], model: 'unknown-model', index: n++ }, { client: keys[3], model: 'unknown-model', index: n++ })
  const queue = jobs.sort((a, b) => ((a.index * 7919) % 101) - ((b.index * 7919) % 101))
  const worker = async () => {
    for (let job = queue.shift(); job; job = queue.shift()) {
      const stream = job.index % 5 < 2
      const response = await fetch(base + '/v1/chat/completions', {
        method: 'POST',
        headers: {
          Authorization: `Bearer ${job.client.secret}`,
          'Content-Type': 'application/json',
          'X-Forwarded-For': `203.0.113.${10 + (job.index % 60)}`,
        },
        body: JSON.stringify({
          model: job.model,
          stream,
          messages: [{ role: 'user', content: SAMPLES[job.index % SAMPLES.length] }],
        }),
      })
      await response.text()
    }
  }
  await Promise.all(Array.from({ length: 6 }, worker))
}

async function preferredPort(wanted) {
  const probe = http.createServer()
  const free = await new Promise((resolve) => {
    probe.once('error', () => resolve(false))
    probe.listen(wanted, '127.0.0.1', () => probe.close(() => resolve(true)))
  })
  return free ? wanted : freePort()
}

async function setViewport(cdp, viewport) {
  await cdp.send('Emulation.setDeviceMetricsOverride', {
    width: viewport.width, height: viewport.height, deviceScaleFactor: 2, mobile: viewport.mobile,
  })
}

async function setTheme(cdp, theme) {
  await evaluate(cdp, `(() => {
    if (document.documentElement.dataset.mode !== ${JSON.stringify(theme)}) document.getElementById('theme').click()
    return true
  })()`)
  await sleep(150)
}

async function openSection(cdp, section) {
  await evaluate(cdp, `document.querySelector('.nav[data-section="${section}"]').click(); true`)
  await waitFor(cdp, `!document.getElementById(${JSON.stringify(section)}).hidden`, `${section} section`)
  await waitFor(cdp, READY[section], `${section} data`)
  await sleep(500)
}

async function setLanguage(cdp, lang) {
  await openSection(cdp, 'settings')
  await evaluate(cdp, `document.querySelector('[data-lang="${lang}"]').click(); true`)
  await waitFor(cdp, `document.documentElement.lang === ${JSON.stringify(lang)}`, `${lang} language`)
  await sleep(300)
}

async function capture(cdp, name) {
  const shot = await cdp.send('Page.captureScreenshot', { format: 'png', fromSurface: true, captureBeyondViewport: false })
  const data = Buffer.from(shot.data, 'base64')
  await fs.writeFile(path.join(SITE_OUT, name + '.png'), data)
  if (README_SHOTS.has(name)) await fs.writeFile(path.join(README_OUT, name + '.png'), data)
  console.log('captured', name)
}

async function main() {
  await fs.mkdir(SITE_OUT, { recursive: true })
  await fs.mkdir(README_OUT, { recursive: true })
  const binary = await buildServer()
  const port = await preferredPort(8080)
  const mockPort = await freePort()
  const dataDir = await fs.mkdtemp(path.join(os.tmpdir(), 'gorizon-shots-data-'))
  let server
  let mock
  let chrome
  try {
    mock = await startMock(mockPort)
    server = await startServer(binary, port, dataDir, PASSWORD)
    const cookie = await loginCookie(server.base, PASSWORD)
    const { keys, providerIDs } = await seed(server.base, cookie, `http://127.0.0.1:${mockPort}`)
    await sendTraffic(server.base, keys)
    await publishProviderURLs(server.base, cookie, providerIDs)
    await sleep(1500)

    chrome = await launchChrome({ width: DESKTOP.width, height: DESKTOP.height, scale: 2 })
    const cdp = await connect(chrome.port)
    await cdp.send('Page.enable')
    await cdp.send('Runtime.enable')
    await setViewport(cdp, DESKTOP)
    await cdp.send('Page.navigate', { url: server.base + '/admin/' })
    await waitFor(cdp, `document.readyState === 'complete'`, 'admin page load')
    await waitFor(cdp, `!document.getElementById('login').hidden || !document.getElementById('app').hidden`, 'login or app')
    if (await evaluate(cdp, `!document.getElementById('login').hidden`)) {
      await evaluate(cdp, `(() => { const input = document.getElementById('password'); input.value = ${JSON.stringify(PASSWORD)}; input.dispatchEvent(new Event('input', { bubbles: true })); document.getElementById('login-form').requestSubmit(); return true })()`)
      await waitFor(cdp, `!document.getElementById('app').hidden`, 'app after login', 30000)
    }

    for (const lang of ['ru', 'en']) {
      await setViewport(cdp, DESKTOP)
      await setLanguage(cdp, lang)
      for (const theme of ['dark', 'light']) {
        await setTheme(cdp, theme)
        for (const section of DESKTOP_SECTIONS) {
          await openSection(cdp, section)
          await capture(cdp, `${lang}-${theme}-${section}`)
        }
        if (lang === 'en') {
          await setViewport(cdp, MOBILE)
          for (const section of MOBILE_SECTIONS) {
            await openSection(cdp, section)
            await capture(cdp, `${lang}-${theme}-mobile-${section}`)
          }
          await setViewport(cdp, DESKTOP)
        }
      }
    }
  } finally {
    if (chrome) chrome.child.kill()
    await stopServer(server?.child)
    if (mock) mock.close()
    await fs.rm(dataDir, { recursive: true, force: true }).catch(() => {})
  }
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
