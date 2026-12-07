#!/usr/bin/env node
import { execFileSync, spawn } from 'node:child_process'
import { existsSync, promises as fs } from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = path.dirname(path.dirname(fileURLToPath(import.meta.url)))
const OUT = path.resolve(process.env.GORIZON_VISUAL_OUT || path.join(ROOT, 'visual-report'))
const PASSWORD = 'visual-check-password'
const RATE_URL = 'https://www.cbr.ru/scripts/XML_daily.asp'
const ADMIN = '/admin/'
const THEMES = ['dark', 'light']
const VIEWPORTS = [
  { name: 'desktop', width: 1440, height: 900, mobile: false },
  { name: 'mobile', width: 390, height: 844, mobile: true },
]
const SECTIONS = ['overview', 'logs', 'providers', 'combos', 'client-keys', 'proxies', 'settings']
const READY = {
  overview: `document.getElementById('quotas-loading').hidden && !document.getElementById('quotas-list').hidden`,
  logs: `document.getElementById('history-loading').hidden && (!document.getElementById('history-empty').hidden || document.getElementById('history-rows').children.length > 0)`,
  providers: `document.getElementById('providers-loading').hidden && !document.getElementById('providers-list').hidden`,
  combos: `document.getElementById('combos-loading').hidden && !document.getElementById('combos-list').hidden`,
  'client-keys': `document.getElementById('client-keys-loading').hidden && !document.getElementById('client-keys-table').hidden`,
  proxies: `document.getElementById('proxies-loading').hidden && !document.getElementById('proxies-list').hidden`,
  settings: `document.getElementById('settings-loading').hidden && (!document.getElementById('settings-table').hidden || !document.getElementById('settings-empty').hidden)`,
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

function which(name) {
  const exts = process.platform === 'win32' ? ['.exe', '.cmd', '.bat', ''] : ['']
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    for (const ext of exts) {
      const candidate = path.join(dir, name + ext)
      if (existsSync(candidate)) return candidate
    }
  }
  return ''
}

function findChrome() {
  const candidates = [
    process.env.CHROME_PATH,
    process.env.GOOGLE_CHROME_SHIM,
    which('google-chrome'),
    which('google-chrome-stable'),
    which('chromium'),
    which('chromium-browser'),
    which('chrome'),
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    'C:/Program Files/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
    'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
  ].filter(Boolean)
  return candidates.find((candidate) => existsSync(candidate)) || ''
}

class CDP {
  constructor(ws) {
    this.ws = ws
    this.seq = 0
    this.pending = new Map()
    this.handlers = new Map()
    ws.addEventListener('message', (event) => {
      const message = JSON.parse(event.data)
      if (message.id) {
        const pending = this.pending.get(message.id)
        if (!pending) return
        this.pending.delete(message.id)
        if (message.error) pending.reject(new Error(message.error.message))
        else pending.resolve(message.result)
        return
      }
      for (const handler of this.handlers.get(message.method) || []) handler(message.params)
    })
  }

  on(method, handler) {
    if (!this.handlers.has(method)) this.handlers.set(method, [])
    this.handlers.get(method).push(handler)
  }

  send(method, params = {}) {
    const id = ++this.seq
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject })
      this.ws.send(JSON.stringify({ id, method, params }))
    })
  }
}

async function freePort() {
  const server = net.createServer()
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  const { port } = server.address()
  await new Promise((resolve) => server.close(resolve))
  return port
}

async function launchChrome() {
  const chrome = findChrome()
  if (!chrome) throw new Error('Chrome or Chromium not found; set CHROME_PATH')
  const profile = await fs.mkdtemp(path.join(os.tmpdir(), 'gorizon-visual-chrome-'))
  const args = [
    '--headless=new',
    '--remote-debugging-port=0',
    `--user-data-dir=${profile}`,
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-gpu',
    '--disable-dev-shm-usage',
    '--hide-scrollbars',
    '--force-device-scale-factor=1',
    '--window-size=1440,900',
    'about:blank',
  ]
  if (process.env.CI || process.getuid?.() === 0) args.push('--no-sandbox')
  const child = spawn(chrome, args, { stdio: 'ignore' })
  const portFile = path.join(profile, 'DevToolsActivePort')
  for (let attempt = 0; attempt < 200; attempt++) {
    if (child.exitCode !== null) throw new Error(`Chrome exited with code ${child.exitCode}`)
    if (existsSync(portFile)) {
      const [port] = (await fs.readFile(portFile, 'utf8')).trim().split(/\r?\n/)
      return { child, port: Number(port), profile }
    }
    await sleep(100)
  }
  child.kill()
  throw new Error('Chrome did not expose a debugging port')
}

async function connect(port) {
  for (let attempt = 0; attempt < 100; attempt++) {
    try {
      const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()
      const page = targets.find((target) => target.type === 'page')
      if (page) {
        const ws = new WebSocket(page.webSocketDebuggerUrl)
        await new Promise((resolve, reject) => {
          ws.addEventListener('open', resolve, { once: true })
          ws.addEventListener('error', reject, { once: true })
        })
        return new CDP(ws)
      }
    } catch {}
    await sleep(100)
  }
  throw new Error('Chrome page target did not become available')
}

async function evaluate(cdp, expression) {
  const result = await cdp.send('Runtime.evaluate', {
    expression,
    awaitPromise: true,
    returnByValue: true,
    userGesture: true,
  })
  if (result.exceptionDetails) {
    throw new Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text)
  }
  return result.result.value
}

async function waitFor(cdp, expression, label, timeout = 20000) {
  const deadline = Date.now() + timeout
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      if (await evaluate(cdp, expression)) return
    } catch (error) {
      lastError = error.message
    }
    await sleep(100)
  }
  throw new Error(`timed out waiting for ${label}${lastError ? `: ${lastError}` : ''}`)
}

async function buildServer() {
  const binary = path.join(os.tmpdir(), `gorizon-visual-${process.pid}${process.platform === 'win32' ? '.exe' : ''}`)
  execFileSync('go', ['build', '-o', binary, './cmd/gorizon'], { cwd: ROOT, stdio: 'inherit' })
  return binary
}

async function startServer(binary, port, dataDir) {
  const child = spawn(binary, [], {
    cwd: ROOT,
    windowsHide: true,
    env: {
      ...process.env,
      GORIZON_PORT: String(port),
      GORIZON_DATA_DIR: dataDir,
      GORIZON_ADMIN_PASSWORD: PASSWORD,
      GORIZON_MASTER_KEY: 'a'.repeat(64),
      GORIZON_COOKIE_SECURE: 'false',
      GORIZON_LOG_LEVEL: 'warn',
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  })
  let log = ''
  const collect = (chunk) => {
    log = (log + chunk.toString()).slice(-16000)
  }
  child.stdout.on('data', collect)
  child.stderr.on('data', collect)

  const base = `http://127.0.0.1:${port}`
  const deadline = Date.now() + 120000
  while (Date.now() < deadline) {
    if (child.exitCode !== null) throw new Error(`server exited with code ${child.exitCode}\n${log}`)
    try {
      const response = await fetch(base + '/healthz')
      if (response.ok) return { child, base, log: () => log }
    } catch {}
    await sleep(250)
  }
  child.kill()
  throw new Error(`server did not become healthy\n${log}`)
}

async function stopServer(child) {
  if (!child || child.exitCode !== null) return
  child.kill('SIGTERM')
  for (let attempt = 0; attempt < 50; attempt++) {
    if (child.exitCode !== null) return
    await sleep(100)
  }
  child.kill('SIGKILL')
}

async function loginCookie(base) {
  const response = await fetch(base + '/admin/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password: PASSWORD }),
  })
  if (!response.ok) throw new Error(`admin login failed with ${response.status}`)
  const cookies = response.headers.getSetCookie?.() || [response.headers.get('set-cookie')]
  return cookies.filter(Boolean).map((cookie) => cookie.split(';')[0]).join('; ')
}

async function adminCall(base, cookie, method, url, body, optional = false) {
  const response = await fetch(base + url, {
    method,
    headers: { 'Content-Type': 'application/json', Cookie: cookie },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const text = await response.text()
  if (!response.ok && !(optional && response.status === 400)) {
    throw new Error(`${method} ${url} -> ${response.status} ${text}`)
  }
  return text ? JSON.parse(text) : null
}

async function seed(base, cookie) {
  const call = (method, url, body, optional) => adminCall(base, cookie, method, url, body, optional)
  const pool = await call('POST', '/admin/proxy-pools', { name: 'fra-egress', strategy: 'round_robin', check_interval_sec: 300 })
  await call('POST', `/admin/proxy-pools/${pool.id}/proxies/import`, { text: 'http://10.0.0.2:8080\nsocks5://user:pass@10.0.0.3:1080\n' })
  const provider = await call('POST', '/admin/providers', {
    name: 'openai-main',
    type: 'openai',
    base_url: 'https://api.openai.com',
    enabled: true,
    key_rotation: 'round_robin',
    auth_scheme: 'bearer',
    proxy_pool_id: pool.id,
  })
  await call('POST', `/admin/providers/${provider.id}/keys`, {
    name: 'primary',
    api_key: 'sk-test-primary-key-0001',
    weight: 2,
    quota_requests: 1000,
    quota_tokens: 1000000,
    quota_window_seconds: 3600,
  })
  await call('POST', `/admin/providers/${provider.id}/keys`, {
    name: 'backup',
    api_key: 'sk-test-backup-key-0002',
    weight: 1,
  })
  await call('POST', `/admin/providers/${provider.id}/models`, {
    model_id: 'gpt-4o-mini',
    alias: 'fast',
    modality: 'chat',
    modalities: ['chat', 'image'],
    currency: 'USD',
    enabled: true,
  })
  await call('POST', '/admin/providers', {
    name: 'disabled-fallback',
    type: 'custom',
    base_url: 'https://example.invalid',
    enabled: false,
    auth_scheme: 'bearer',
  })
  await call('POST', '/admin/client-keys', {
    name: 'demo-app',
    allowed_models: ['fast'],
    rpm_limit: 60,
    rpd_limit: 10000,
    tpm_limit: 200000,
    budget_limit: 5,
    reset_period: 'monthly',
    cache_enabled: true,
    active: true,
  })
  await call('POST', '/admin/client-keys', { name: 'revoked-app', active: false })
  await call('POST', '/admin/combos', {
    name: 'fast-chat',
    strategy: 'fallback',
    targets: [{ model: 'fast', weight: 1 }],
  })
  await call('POST', '/admin/settings', { key: 'cache_ttl_seconds', value: '3600' }, true)
  await call('POST', '/admin/settings', { key: 'request_timeout_seconds', value: '120' }, true)
  await call('POST', '/admin/settings', {
    key: 'currency_sync',
    value: JSON.stringify({ url: RATE_URL, format: 'cbr' }),
  }, true)
}

const AUDIT = String.raw`
(() => {
  const parseColor = (value) => {
    const text = String(value || '').trim()
    if (/^#[0-9a-f]{6}$/i.test(text)) {
      const n = Number.parseInt(text.slice(1), 16)
      return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255, a: 1 }
    }
    const match = text.match(/rgba?\(([^)]+)\)/)
    if (!match) return null
    const parts = match[1].split(/[ ,/]+/).filter(Boolean).map(Number)
    return { r: parts[0], g: parts[1], b: parts[2], a: parts.length > 3 ? parts[3] : 1 }
  }
  const linear = (value) => {
    const c = value / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  const luminance = (color) => 0.2126 * linear(color.r) + 0.7152 * linear(color.g) + 0.0722 * linear(color.b)
  const ratio = (a, b) => {
    const first = luminance(a)
    const second = luminance(b)
    return (Math.max(first, second) + 0.05) / (Math.min(first, second) + 0.05)
  }
  const background = (element) => {
    let node = element
    while (node && node !== document.documentElement) {
      const style = getComputedStyle(node)
      const color = parseColor(style.backgroundColor)
      if (color && color.a >= 0.95) return color
      node = node.parentElement
    }
    return parseColor(getComputedStyle(document.body).backgroundColor) || { r: 255, g: 255, b: 255, a: 1 }
  }
  const label = (element) => {
    const id = element.id ? '#' + element.id : ''
    const classes = [...element.classList].slice(0, 2).map((name) => '.' + name).join('')
    return element.tagName.toLowerCase() + id + classes
  }
  const accessibleName = (element) => {
    const aria = element.getAttribute('aria-label') || ''
    if (aria.trim()) return aria.trim()
    const labelledBy = element.getAttribute('aria-labelledby')
    if (labelledBy) {
      const parts = labelledBy.split(/\s+/).map((id) => document.getElementById(id)?.textContent || '').join(' ').trim()
      if (parts) return parts
    }
    const text = element.textContent.trim()
    if (text) return text
    if (element.labels && element.labels.length) {
      const parts = [...element.labels].map((node) => node.textContent.trim()).filter(Boolean).join(' ')
      if (parts) return parts
    }
    return (element.getAttribute('title') || '').trim()
  }
  const contrast = []
  const unnamed = []
  const tinyTargets = []
  const seen = new Set()
  for (const element of document.querySelectorAll('body *')) {
    if (element.closest('[hidden]') || element.closest('[aria-hidden="true"]')) continue
    const style = getComputedStyle(element)
    if (style.display === 'none' || style.visibility === 'hidden' || Number(style.opacity) < 0.05) continue
    const rect = element.getBoundingClientRect()
    if (rect.width < 2 || rect.height < 2) continue
    const interactive = element.matches('button, a[href], input:not([type="hidden"]), select, textarea, summary, [role="combobox"]')
    if (interactive) {
      const target = element.labels && element.labels.length ? element.labels[0].getBoundingClientRect() : rect
      if (target.width < 24 || target.height < 24) {
        tinyTargets.push({ el: label(element), w: Math.round(target.width), h: Math.round(target.height) })
      }
      if (!element.disabled && !accessibleName(element)) {
        unnamed.push({ el: label(element), type: element.getAttribute('type') || '' })
      }
    }
    const directText = [...element.childNodes].some((node) => node.nodeType === 3 && node.textContent.trim())
    if (!directText || element.disabled || style.backgroundImage !== 'none') continue
    const foreground = parseColor(style.color)
    const behind = background(element)
    if (!foreground || foreground.a < 0.9) continue
    const size = Number.parseFloat(style.fontSize)
    const weight = Number.parseInt(style.fontWeight, 10) || 400
    const large = size >= 24 || (size >= 18.66 && weight >= 700)
    const need = large ? 3 : 4.5
    const value = ratio(foreground, behind)
    if (value + 0.005 < need) {
      const key = label(element) + '|' + Math.round(value * 100)
      if (seen.has(key)) continue
      seen.add(key)
      contrast.push({ el: label(element), text: element.textContent.trim().slice(0, 60), ratio: Number(value.toFixed(2)), need, fg: style.color, bg: 'rgb(' + behind.r + ', ' + behind.g + ', ' + behind.b + ')' })
    }
  }
  const footer = document.querySelector('.footer')
  const footerInfo = footer ? (() => {
    const style = getComputedStyle(footer)
    const rect = footer.getBoundingClientRect()
    const spans = [...footer.querySelectorAll('span')].filter((element) => element.getClientRects().length > 0).map((element) => {
      const spanRect = element.getBoundingClientRect()
      const spanStyle = getComputedStyle(element)
      const x = Math.min(Math.max(spanRect.left + spanRect.width / 2, 0), innerWidth - 1)
      const y = Math.min(Math.max(spanRect.top + spanRect.height / 2, 0), innerHeight - 1)
      const hit = document.elementFromPoint(x, y)
      return {
        text: element.textContent.trim().slice(0, 40),
        w: Math.round(spanRect.width),
        h: Math.round(spanRect.height),
        visible: spanRect.width > 0 && spanRect.height > 0 && spanStyle.display !== 'none' && spanStyle.visibility !== 'hidden',
        covered: !(hit === element || element.contains(hit)),
      }
    })
    return { found: true, color: style.color, bg: style.backgroundColor, rect: { w: Math.round(rect.width), h: Math.round(rect.height) }, spans }
  })() : { found: false }

  const tokens = getComputedStyle(document.documentElement)
  const token = (name) => parseColor(tokens.getPropertyValue(name).trim())
  const pairs = []
  const addPair = (name, a, b, min) => {
    const first = token(a)
    const second = token(b)
    if (!first || !second) {
      pairs.push({ name, ok: false, ratio: 0, min, detail: 'missing token' })
      return
    }
    const value = ratio(first, second)
    pairs.push({ name, ok: value + 0.005 >= min, ratio: Number(value.toFixed(2)), min })
  }
  addPair('text-main on bg-main', '--text-main', '--bg-main', 4.5)
  addPair('text-main on bg-surface', '--text-main', '--bg-surface', 4.5)
  addPair('text-main on bg-elevated', '--text-main', '--bg-elevated', 4.5)
  addPair('text-main on bg-terminal', '--text-main', '--bg-terminal', 4.5)
  addPair('text-muted on bg-surface', '--text-muted', '--bg-surface', 4.5)
  addPair('text-muted on bg-elevated', '--text-muted', '--bg-elevated', 4.5)
  addPair('text-muted on bg-terminal', '--text-muted', '--bg-terminal', 4.5)
  addPair('accent-ink on bg-main', '--accent-ink', '--bg-main', 4.5)
  addPair('accent-ink on bg-surface', '--accent-ink', '--bg-surface', 4.5)
  addPair('accent-ink on bg-elevated', '--accent-ink', '--bg-elevated', 4.5)
  addPair('accent-ink on bg-terminal', '--accent-ink', '--bg-terminal', 4.5)
  addPair('accent-contrast on accent', '--accent-contrast', '--accent', 4.5)
  addPair('accent on bg-main', '--accent', '--bg-main', 3)
  addPair('accent on bg-surface', '--accent', '--bg-surface', 3)
  addPair('focus on bg-main', '--focus', '--bg-main', 3)
  addPair('focus on bg-surface', '--focus', '--bg-surface', 3)
  for (const status of ['--ok-color', '--warn-color', '--danger-color']) {
    addPair(status + ' on bg-surface', status, '--bg-surface', 4.5)
    addPair(status + ' on bg-elevated', status, '--bg-elevated', 4.5)
    addPair(status + ' on bg-terminal', status, '--bg-terminal', 4.5)
  }
  return {
    pageOverflow: document.documentElement.scrollWidth - innerWidth,
    contentOverflow: (() => {
      const content = document.querySelector('.content')
      return content ? content.scrollWidth - content.clientWidth : 0
    })(),
    footer: footerInfo,
    contrast,
    unnamed,
    tinyTargets,
    tokens: pairs,
  }
})()
`

async function setViewport(cdp, viewport) {
  await cdp.send('Emulation.setDeviceMetricsOverride', {
    width: viewport.width,
    height: viewport.height,
    deviceScaleFactor: 1,
    mobile: viewport.mobile,
  })
}

async function setTheme(cdp, theme) {
  await evaluate(cdp, `(() => {
    if (document.documentElement.dataset.mode !== ${JSON.stringify(theme)}) document.getElementById('theme').click()
    return true
  })()`)
  await sleep(80)
}

async function capture(cdp, name) {
  const shot = await cdp.send('Page.captureScreenshot', { format: 'png', fromSurface: true, captureBeyondViewport: false })
  const file = path.join(OUT, name + '.png')
  await fs.writeFile(file, Buffer.from(shot.data, 'base64'))
  return file
}

async function waitForSection(cdp, section) {
  await waitFor(cdp, `!document.getElementById(${JSON.stringify(section)}).hidden`, section + ' section')
  await waitFor(cdp, READY[section], section + ' data')
  await sleep(120)
}

async function main() {
  await fs.mkdir(OUT, { recursive: true })
  const checks = []
  const screenshots = []
  const check = (name, condition, detail = '') => {
    const ok = Boolean(condition)
    checks.push({ name, ok, detail })
    return ok
  }

  const binary = await buildServer()
  const port = await freePort()
  const dataDir = await fs.mkdtemp(path.join(os.tmpdir(), 'gorizon-visual-data-'))
  let server
  let chrome
  let cdp
  try {
    server = await startServer(binary, port, dataDir)
    const cookie = await loginCookie(server.base)
    await seed(server.base, cookie)

    chrome = await launchChrome()
    cdp = await connect(chrome.port)
    const consoleErrors = []
    cdp.on('Runtime.exceptionThrown', (params) => consoleErrors.push(params.exceptionDetails.text + ' ' + (params.exceptionDetails.exception?.description || '')))
    cdp.on('Log.entryAdded', (params) => {
      if (params.entry.level === 'error') consoleErrors.push(params.entry.text)
    })
    cdp.on('Runtime.consoleAPICalled', (params) => {
      if (params.type === 'error') consoleErrors.push(params.args.map((arg) => arg.value || arg.description).join(' '))
    })
    await cdp.send('Page.enable')
    await cdp.send('Runtime.enable')
    await cdp.send('Log.enable')

    await setViewport(cdp, VIEWPORTS[0])
    await cdp.send('Page.navigate', { url: server.base + ADMIN })
    await waitFor(cdp, `document.readyState === 'complete'`, 'admin page load')
    await waitFor(cdp, `!document.getElementById('login').hidden || !document.getElementById('app').hidden`, 'login or app')

    for (const theme of THEMES) {
      await setTheme(cdp, theme)
      screenshots.push(await capture(cdp, `login-${theme}`))
      const loginAudit = await evaluate(cdp, AUDIT)
      check(`login/${theme}: page has no horizontal overflow`, loginAudit.pageOverflow <= 0, `overflow=${loginAudit.pageOverflow}`)
      check(`login/${theme}: text contrast passes WCAG AA`, loginAudit.contrast.length === 0, JSON.stringify(loginAudit.contrast).slice(0, 700))
      check(`login/${theme}: theme tokens pass contrast`, loginAudit.tokens.every((pair) => pair.ok), JSON.stringify(loginAudit.tokens.filter((pair) => !pair.ok)))
      check(`login/${theme}: controls have accessible names`, loginAudit.unnamed.length === 0, JSON.stringify(loginAudit.unnamed).slice(0, 500))
    }

    await setTheme(cdp, 'dark')
    if (await evaluate(cdp, `!document.getElementById('login').hidden`)) {
      await evaluate(cdp, `(() => { const input = document.getElementById('password'); input.value = ${JSON.stringify(PASSWORD)}; input.dispatchEvent(new Event('input', { bubbles: true })); document.getElementById('login-form').requestSubmit(); return true })()`)
      await waitFor(cdp, `!document.getElementById('app').hidden`, 'app after login', 30000)
    }
    await waitFor(cdp, `document.getElementById('overview-status').textContent.trim() !== '-'`, 'status line')
    const statusStripe = await evaluate(cdp, `(() => {
      const el = document.getElementById('overview-status')
      const style = getComputedStyle(el)
      return { width: style.borderLeftWidth, style: style.borderLeftStyle, className: el.className }
    })()`)
    check('overview status line has a 3px state stripe',
      statusStripe.width === '3px' && statusStripe.style === 'solid' && /line-/.test(statusStripe.className),
      JSON.stringify(statusStripe))

    const darkMode = await evaluate(cdp, `document.documentElement.dataset.mode`)
    await evaluate(cdp, `document.getElementById('theme').click(); true`)
    await sleep(150)
    const toggledMode = await evaluate(cdp, `document.documentElement.dataset.mode`)
    check('theme toggle switches mode', darkMode !== toggledMode, `${darkMode} -> ${toggledMode}`)
    await setTheme(cdp, 'light')
    await cdp.send('Page.reload')
    await waitFor(cdp, `document.readyState === 'complete'`, 'reload')
    await waitFor(cdp, `!document.getElementById('app').hidden`, 'app after reload', 30000)
    check('theme survives reload', (await evaluate(cdp, `document.documentElement.dataset.mode`)) === 'light')
    await setTheme(cdp, 'dark')

    await evaluate(cdp, `document.querySelector('.nav[data-section="settings"]').click(); true`)
    await waitForSection(cdp, 'settings')
    await evaluate(cdp, `document.querySelector('[data-lang="ru"]').click(); true`)
    await waitFor(cdp, `document.documentElement.lang === 'ru'`, 'russian language', 10000)
    check('language switch to Russian', (await evaluate(cdp, `document.querySelector('.nav[data-section="overview"]').textContent`)).includes('ОБЗОР'))
    const golosLoaded = await evaluate(cdp, `document.fonts.load('500 12px "Golos Text"', 'Проверка').then((faces) => faces.length > 0)`)
    check('Golos Text Cyrillic subset loads', golosLoaded)
    const ruHeadingFont = await evaluate(cdp, `getComputedStyle(document.querySelector('#overview h1')).fontFamily`)
    check('russian headings use a Cyrillic font', /JetBrains Mono/i.test(ruHeadingFont), ruHeadingFont)
    await evaluate(cdp, `document.querySelector('[data-lang="en"]').click(); true`)
    await waitFor(cdp, `document.documentElement.lang === 'en'`, 'english language', 10000)
    check('language switch to English', (await evaluate(cdp, `document.querySelector('.nav[data-section="overview"]').textContent`)).includes('OVERVIEW'))
    check('settings statuses are announced', await evaluate(cdp, `['language-status', 'currency-status'].every((id) => document.getElementById(id).getAttribute('aria-live') === 'polite')`))
    const rateSource = await evaluate(cdp, `({
      url: !!document.getElementById('currency-sync-url'),
      format: !!document.getElementById('currency-sync-format'),
      save: !!document.getElementById('currency-sync-save'),
      sync: !!document.getElementById('currency-sync-now'),
      date: !!document.getElementById('currency-sync-date'),
    })`)
    check('settings expose the rate source panel', Object.values(rateSource).every(Boolean), JSON.stringify(rateSource))
    const rateSourceValues = await evaluate(cdp, `({
      url: document.getElementById('currency-sync-url').value,
      format: document.getElementById('currency-sync-format').value,
    })`)
    check('settings load the saved rate source after login',
      rateSourceValues.url === RATE_URL && rateSourceValues.format === 'cbr', JSON.stringify(rateSourceValues))
    await evaluate(cdp, `document.getElementById('currency-source-fold').open = true; true`)
    const dropdownOpen = await evaluate(cdp, `(() => {
      const control = document.getElementById('currency-sync-format')
      control.click()
      const menu = document.querySelector('.tselect-menu')
      return {
        controlRole: control.getAttribute('role'),
        open: control.getAttribute('aria-expanded'),
        parentIsBody: menu ? menu.parentElement === document.body : false,
        background: menu ? getComputedStyle(menu).backgroundColor : '',
        options: menu ? [...menu.querySelectorAll('.tselect-option')].length : 0,
      }
    })()`)
    screenshots.push(await capture(cdp, 'dark-settings-rate-source-menu'))
    const dropdownPick = await evaluate(cdp, `(() => {
      const control = document.getElementById('currency-sync-format')
      const menu = document.querySelector('.tselect-menu')
      const option = menu && [...menu.querySelectorAll('.tselect-option')].find((node) => node.textContent.trim() === 'CBR XML')
      if (option) option.click()
      const value = control.value
      const closed = control.getAttribute('aria-expanded')
      control.value = 'json'
      control.dispatchEvent(new Event('change', { bubbles: true }))
      return { value, closed }
    })()`)
    check('custom currency dropdown opens in the theme layer',
      dropdownOpen.controlRole === 'combobox' && dropdownOpen.open === 'true' && dropdownOpen.parentIsBody &&
      dropdownOpen.background !== 'rgb(255, 255, 255)' && dropdownOpen.options >= 4, JSON.stringify(dropdownOpen))
    check('custom currency dropdown selects an option',
      dropdownPick.value === 'cbr' && dropdownPick.closed === 'false', JSON.stringify(dropdownPick))
    const dropdownKeys = await evaluate(cdp, `(() => {
      const control = document.getElementById('currency-sync-format')
      control.value = 'json'
      control.dispatchEvent(new Event('change', { bubbles: true }))
      control.focus()
      control.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      const open = control.getAttribute('aria-expanded')
      control.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
      control.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      const value = control.value
      const closed = control.getAttribute('aria-expanded')
      control.value = 'json'
      control.dispatchEvent(new Event('change', { bubbles: true }))
      return { open, value, closed }
    })()`)
    check('custom currency dropdown works from the keyboard',
      dropdownKeys.open === 'true' && dropdownKeys.value === 'cbr' && dropdownKeys.closed === 'false', JSON.stringify(dropdownKeys))

    await evaluate(cdp, `document.getElementById('settings-password').click(); true`)
    await waitFor(cdp, `!document.getElementById('drawer').hidden`, 'password drawer')
    await evaluate(cdp, `(() => {
      const inputs = document.querySelectorAll('#drawer-body input')
      inputs[0].value = 'wrong-password'
      inputs[1].value = 'another-strong-pass'
      inputs[2].value = 'another-strong-pass'
      document.querySelector('#drawer-body .form-actions .btn.accent').click()
      return true
    })()`)
    await waitFor(cdp, `!document.getElementById('drawer-error').hidden`, 'password error', 15000)
    const passwordError = await evaluate(cdp, `(() => {
      const error = document.getElementById('drawer-error')
      return { open: !document.getElementById('drawer').hidden, text: error.textContent.trim(), live: error.getAttribute('aria-live') }
    })()`)
    check('wrong current password keeps the drawer open', passwordError.open)
    check('wrong current password shows an inline error', passwordError.text.length > 0, passwordError.text)
    check('drawer error is announced', passwordError.live === 'polite')
    for (let i = consoleErrors.length - 1; i >= 0; i--) {
      if (consoleErrors[i].includes('403 (Forbidden)')) consoleErrors.splice(i, 1)
    }
    for (let attempt = 0; attempt < 2; attempt++) {
      await evaluate(cdp, `document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); true`)
      await sleep(120)
    }
    await waitFor(cdp, `document.getElementById('drawer').hidden`, 'password drawer closed')

    await evaluate(cdp, `document.activeElement && document.activeElement.blur(); true`)
    await evaluate(cdp, `document.querySelector('.nav[data-section="overview"]').focus(); true`)
    await cdp.send('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9, nativeVirtualKeyCode: 9 })
    await cdp.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9, nativeVirtualKeyCode: 9 })
    await sleep(120)
    const focusState = await evaluate(cdp, `(() => { const el = document.activeElement; const style = getComputedStyle(el); return { tag: el.tagName.toLowerCase(), id: el.id, outlineStyle: style.outlineStyle, outlineWidth: style.outlineWidth, outlineColor: style.outlineColor } })()`)
    check('keyboard focus ring is visible', focusState.outlineStyle !== 'none' && Number.parseFloat(focusState.outlineWidth) >= 2, JSON.stringify(focusState))
    await evaluate(cdp, `document.activeElement && document.activeElement.blur(); true`)

    for (const theme of THEMES) {
      for (const viewport of VIEWPORTS) {
        await setViewport(cdp, viewport)
        await setTheme(cdp, theme)
        for (const section of SECTIONS) {
          await evaluate(cdp, `document.querySelector('.nav[data-section=${JSON.stringify(section)}]').click(); true`)
          await waitForSection(cdp, section)
          const audit = await evaluate(cdp, AUDIT)
          const label = `${theme}/${viewport.name}/${section}`
          screenshots.push(await capture(cdp, `${theme}-${viewport.name}-${section}`))
          check(`${label}: page has no horizontal overflow`, audit.pageOverflow <= 0, `overflow=${audit.pageOverflow}`)
          check(`${label}: content has no horizontal overflow`, audit.contentOverflow <= 0, `overflow=${audit.contentOverflow}`)
          check(`${label}: footer is visible`, audit.footer.found && audit.footer.rect.h > 0 && audit.footer.spans.every((span) => span.visible && !span.covered), JSON.stringify(audit.footer).slice(0, 300))
          check(`${label}: footer has text`, audit.footer.found && audit.footer.spans.some((span) => span.text.length > 0))
          check(`${label}: text contrast passes WCAG AA`, audit.contrast.length === 0, JSON.stringify(audit.contrast).slice(0, 700))
          check(`${label}: theme tokens pass contrast`, audit.tokens.every((pair) => pair.ok), JSON.stringify(audit.tokens.filter((pair) => !pair.ok)))
          check(`${label}: controls have accessible names`, audit.unnamed.length === 0, JSON.stringify(audit.unnamed).slice(0, 500))
          check(`${label}: targets are at least 24px`, audit.tinyTargets.length === 0, JSON.stringify(audit.tinyTargets).slice(0, 500))
        }
      }
    }

    await setViewport(cdp, VIEWPORTS[0])
    await setTheme(cdp, 'light')
    await evaluate(cdp, `document.querySelector('.nav[data-section="providers"]').click(); true`)
    await waitForSection(cdp, 'providers')
    const modelCurrency = await evaluate(cdp, `(() => {
      const card = [...document.querySelectorAll('#providers-list .panel')]
        .find((panel) => panel.textContent.includes('openai-main'))
      if (!card) return { found: false }
      const summary = card.querySelector('details.models-toggle summary')
      if (summary) summary.click()
      const table = card.querySelector('details.models-toggle table')
      if (!table) return { found: true, header: '' }
      return { found: true, header: table.querySelector('thead') ? table.querySelector('thead').textContent : '' }
    })()`)
    check('model table shows an effective currency column', modelCurrency.found && modelCurrency.header.includes('CURRENCY'), JSON.stringify(modelCurrency))
    const modelPrices = await evaluate(cdp, `(() => {
      const card = [...document.querySelectorAll('#providers-list .panel')].find((panel) => panel.textContent.includes('openai-main'))
      const row = card && card.querySelector('details.models-toggle tbody tr')
      if (!row) return { found: false }
      const cells = [...row.children].map((cell) => cell.textContent.trim())
      const menuToggle = card.querySelector('.model-head .action-menu-toggle')
      const buttons = [...card.querySelectorAll('.model-head .btn.mini')]
      return {
        found: true, input: cells[3], output: cells[4],
        dangerButtons: card.querySelectorAll('.model-head .btn.danger').length,
        menu: !!card.querySelector('.model-head .action-menu-toggle'),
        buttonHeights: buttons.map((button) => Math.round(button.getBoundingClientRect().height)),
        menuHeight: menuToggle ? Math.round(menuToggle.getBoundingClientRect().height) : 0,
      }
    })()`)
    check('model prices use two decimals', modelPrices.found && /\.\d{2} USD$/.test(modelPrices.input) && /\.\d{2} USD$/.test(modelPrices.output), JSON.stringify(modelPrices))
    check('model danger actions live in the toolbar menu', modelPrices.found && modelPrices.dangerButtons === 0 && modelPrices.menu, JSON.stringify(modelPrices))
    check('model toolbar controls share one height', modelPrices.found && modelPrices.buttonHeights.length > 0 &&
      modelPrices.buttonHeights.every((height) => height === modelPrices.menuHeight), JSON.stringify(modelPrices))
    const lockArm = await evaluate(cdp, `(() => {
      const card = [...document.querySelectorAll('#providers-list .panel')]
        .find((panel) => panel.textContent.includes('openai-main'))
      const toggle = card && card.querySelector('.panel-head .action-menu-toggle')
      if (!toggle) return { found: false }
      toggle.click()
      const item = [...document.querySelectorAll('.action-menu-item')].find((candidate) => /IP LOCK/.test(candidate.textContent))
      if (!item) return { found: false, menu: true }
      item.click()
      const text = item.textContent
      const stillOpen = item.isConnected
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      return { found: true, text, stillOpen, locked: /STRICT IP LOCK/.test(card.querySelector('.provider-name').textContent) }
    })()`)
    check('kill switch requires confirmation before changing state',
      lockArm.found && lockArm.stillOpen && !lockArm.locked && /CONFIRM/.test(lockArm.text),
      JSON.stringify(lockArm))
    await evaluate(cdp, `document.getElementById('providers-create').click(); true`)
    await waitFor(cdp, `!document.getElementById('drawer').hidden`, 'provider drawer')
    await sleep(150)
    const bulk = await evaluate(cdp, `(() => {
      const keys = document.getElementById('provider-keys-input')
      if (!keys) return { found: false }
      const toggle = keys.previousElementSibling
      const before = keys.hidden
      const masked = document.querySelector('.masked') !== null
      toggle.click()
      const after = keys.hidden
      return { found: true, before, after, masked, textSecurity: getComputedStyle(keys).webkitTextSecurity || '' }
    })()`)
    check('bulk key field is hidden until SHOW', bulk.found && bulk.before && !bulk.after, JSON.stringify(bulk))
    check('bulk key field does not rely on text-security', bulk.found && !bulk.masked && bulk.textSecurity !== 'disc', JSON.stringify(bulk))
    const providerFields = await evaluate(cdp, `({
      price: !!document.getElementById('provider-price-currency'),
      probe: !!document.getElementById('provider-balance-probe'),
      preset: !!document.getElementById('provider-balance-preset'),
      key: !!document.getElementById('provider-balance-key'),
      test: !!document.getElementById('provider-balance-test'),
    })`)
    check('provider drawer exposes price currency and balance probe',
      Object.values(providerFields).every(Boolean), JSON.stringify(providerFields))
    const priceCurrency = await evaluate(cdp, `(() => {
      const select = document.getElementById('provider-price-currency')
      return { role: select ? select.getAttribute('role') : '', options: select ? [...select.options].map((option) => option.value) : [] }
    })()`)
    check('price currency uses a currency dropdown', priceCurrency.role === 'combobox' &&
      ['', 'USD', 'EUR', 'RUB', 'CNY', 'KZT'].every((code) => priceCurrency.options.includes(code)), JSON.stringify(priceCurrency))
    const drawerAudit = await evaluate(cdp, `(() => {
      const drawer = document.getElementById('drawer')
      const body = document.getElementById('drawer-body')
      const rect = drawer.getBoundingClientRect()
      const result = (${AUDIT})
      result.drawerInsideViewport = rect.left >= -1 && rect.right <= innerWidth + 1 && rect.top >= -1 && rect.bottom <= innerHeight + 1
      result.drawerBodyOverflow = body.scrollWidth - body.clientWidth
      return result
    })()`)
    screenshots.push(await capture(cdp, 'light-desktop-providers-drawer'))
    check('drawer stays inside the viewport', drawerAudit.drawerInsideViewport)
    check('drawer body has no horizontal overflow', drawerAudit.drawerBodyOverflow <= 0, `overflow=${drawerAudit.drawerBodyOverflow}`)
    check('drawer text contrast passes WCAG AA', drawerAudit.contrast.length === 0, JSON.stringify(drawerAudit.contrast).slice(0, 700))
    check('drawer controls have accessible names', drawerAudit.unnamed.length === 0, JSON.stringify(drawerAudit.unnamed).slice(0, 500))

    await evaluate(cdp, `(() => { const input = document.querySelector('#drawer-body input'); input.value = 'unsaved'; input.dispatchEvent(new Event('input', { bubbles: true })); document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); return true })()`)
    await sleep(120)
    const guardVisible = await evaluate(cdp, `!document.getElementById('drawer').hidden && !document.querySelector('#drawer-body .form-error').hidden`)
    check('drawer guards unsaved edits', guardVisible)
    await evaluate(cdp, `document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); true`)
    await sleep(120)
    check('drawer closes on the second Escape', await evaluate(cdp, `document.getElementById('drawer').hidden`))

    await evaluate(cdp, `document.getElementById('providers-create').click(); true`)
    await waitFor(cdp, `!document.getElementById('drawer').hidden`, 'provider drawer reopen')
    await evaluate(cdp, `(() => {
      const input = document.querySelector('#drawer-body input')
      input.value = 'unsaved'
      input.dispatchEvent(new Event('input', { bubbles: true }))
      const cancel = [...document.querySelectorAll('#drawer-body .form-actions .btn')].find((button) => !button.classList.contains('accent'))
      cancel.click()
      return true
    })()`)
    await sleep(120)
    check('Cancel guards unsaved edits', await evaluate(cdp, `!document.getElementById('drawer').hidden && !document.getElementById('drawer-error').hidden`))
    await evaluate(cdp, `(() => {
      const cancel = [...document.querySelectorAll('#drawer-body .form-actions .btn')].find((button) => !button.classList.contains('accent'))
      cancel.click()
      return true
    })()`)
    await waitFor(cdp, `document.getElementById('drawer').hidden`, 'drawer canceled')

    await evaluate(cdp, `(() => {
      const card = [...document.querySelectorAll('#providers-list .panel')].find((panel) => panel.textContent.includes('openai-main'))
      const row = card && card.querySelector('table tbody tr')
      const toggle = row && row.querySelector('.action-menu-toggle')
      if (!toggle) return false
      toggle.click()
      const edit = [...document.querySelectorAll('.action-menu button')].find((button) => /EDIT/i.test(button.textContent))
      if (!edit) return false
      edit.click()
      return true
    })()`)
    await waitFor(cdp, `!document.getElementById('drawer').hidden`, 'provider key drawer')
    const keyDrawerField = await evaluate(cdp, `(() => {
      const body = document.getElementById('drawer-body')
      const input = body && body.querySelector('input')
      const sticky = body && body.querySelector('.tselect')
      return {
        found: Boolean(input && sticky),
        input: input ? Math.round(input.getBoundingClientRect().height) : 0,
        sticky: sticky ? Math.round(sticky.getBoundingClientRect().height) : 0,
      }
    })()`)
    check('sticky proxy matches the drawer field height',
      keyDrawerField.found && keyDrawerField.input === keyDrawerField.sticky, JSON.stringify(keyDrawerField))
    await evaluate(cdp, `document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); true`)
    await sleep(120)
    await waitFor(cdp, `document.getElementById('drawer').hidden`, 'provider key drawer closed')

    await evaluate(cdp, `document.querySelector('.nav[data-section="proxies"]').click(); true`)
    await waitForSection(cdp, 'proxies')
    const poolActions = await evaluate(cdp, `(() => {
      const card = document.querySelector('#proxies-list .panel')
      const chip = card && card.querySelector('.chips .chip')
      const ping = card && [...card.querySelectorAll('.chips .btn.mini')].find((button) => /PING/i.test(button.textContent))
      return {
        found: Boolean(chip && ping),
        chip: chip ? Math.round(chip.getBoundingClientRect().height) : 0,
        ping: ping ? Math.round(ping.getBoundingClientRect().height) : 0,
      }
    })()`)
    check('proxy pool actions share the chip height',
      poolActions.found && poolActions.ping === poolActions.chip, JSON.stringify(poolActions))
    await evaluate(cdp, `document.getElementById('proxies-create').click(); true`)
    await waitFor(cdp, `!document.getElementById('drawer').hidden`, 'proxy pool drawer')
    const defaultHealth = await evaluate(cdp, `(() => {
      const input = document.querySelector('#drawer-body input[type="url"]')
      return input ? input.value : ''
    })()`)
    check('proxy pool health URL defaults to gstatic 204', defaultHealth === 'https://www.gstatic.com/generate_204', defaultHealth)
    const poolNotes = await evaluate(cdp, `document.querySelectorAll('#drawer-body p.note').length`)
    check('proxy pool drawer carries no explanatory notes', poolNotes === 0, `notes=${poolNotes}`)
    await evaluate(cdp, `document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); true`)
    await sleep(120)
    await waitFor(cdp, `document.getElementById('drawer').hidden`, 'proxy pool drawer closed')

    check('no console errors', consoleErrors.length === 0, JSON.stringify(consoleErrors).slice(0, 1000))

    const report = {
      generatedAt: new Date().toISOString(),
      base: server.base,
      checks,
      failures: checks.filter((item) => !item.ok),
      screenshots,
      consoleErrors,
    }
    await fs.writeFile(path.join(OUT, 'report.json'), JSON.stringify(report, null, 2))
    console.log(`visual checks: ${checks.length - report.failures.length}/${checks.length} passed`)
    console.log(`screenshots: ${screenshots.length} in ${OUT}`)
    if (report.failures.length) {
      for (const failure of report.failures) console.error(`FAIL ${failure.name}${failure.detail ? ': ' + failure.detail : ''}`)
      process.exitCode = 1
    }
  } finally {
    if (cdp) {
      try {
        cdp.ws.close()
      } catch {}
    }
    if (chrome?.child) chrome.child.kill()
    if (chrome?.profile) await fs.rm(chrome.profile, { recursive: true, force: true }).catch(() => {})
    await stopServer(server?.child)
    await fs.rm(dataDir, { recursive: true, force: true }).catch(() => {})
    await fs.rm(binary, { force: true }).catch(() => {})
  }
}

main().catch((error) => {
  console.error(error)
  process.exit(1)
})
