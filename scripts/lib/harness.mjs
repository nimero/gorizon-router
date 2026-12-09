import { execFileSync, spawn } from 'node:child_process'
import { existsSync, promises as fs } from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const ROOT = path.dirname(path.dirname(path.dirname(fileURLToPath(import.meta.url))))

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

export function which(name) {
  const exts = process.platform === 'win32' ? ['.exe', '.cmd', '.bat', ''] : ['']
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    for (const ext of exts) {
      const candidate = path.join(dir, name + ext)
      if (existsSync(candidate)) return candidate
    }
  }
  return ''
}

export function findChrome() {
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

export class CDP {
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

export async function freePort() {
  const server = net.createServer()
  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  const { port } = server.address()
  await new Promise((resolve) => server.close(resolve))
  return port
}

export async function launchChrome({ width = 1440, height = 900, scale = 1 } = {}) {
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
    `--force-device-scale-factor=${scale}`,
    `--window-size=${width},${height}`,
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

export async function connect(port) {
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

export async function evaluate(cdp, expression) {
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

export async function waitFor(cdp, expression, label, timeout = 20000) {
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

export async function buildServer() {
  const binary = path.join(os.tmpdir(), `gorizon-visual-${process.pid}${process.platform === 'win32' ? '.exe' : ''}`)
  execFileSync('go', ['build', '-o', binary, './cmd/gorizon'], { cwd: ROOT, stdio: 'inherit' })
  return binary
}

export async function startServer(binary, port, dataDir, password) {
  const child = spawn(binary, [], {
    cwd: ROOT,
    windowsHide: true,
    env: {
      ...process.env,
      GORIZON_PORT: String(port),
      GORIZON_DATA_DIR: dataDir,
      GORIZON_ADMIN_PASSWORD: password,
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

export async function stopServer(child) {
  if (!child || child.exitCode !== null) return
  child.kill('SIGTERM')
  for (let attempt = 0; attempt < 50; attempt++) {
    if (child.exitCode !== null) return
    await sleep(100)
  }
  child.kill('SIGKILL')
}

export async function loginCookie(base, password) {
  const response = await fetch(base + '/admin/login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ password }),
  })
  if (!response.ok) throw new Error(`admin login failed with ${response.status}`)
  const cookies = response.headers.getSetCookie?.() || [response.headers.get('set-cookie')]
  return cookies.filter(Boolean).map((cookie) => cookie.split(';')[0]).join('; ')
}

export async function adminCall(base, cookie, method, url, body, optional = false) {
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
