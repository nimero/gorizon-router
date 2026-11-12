(() => {
  'use strict'

  const $ = (id) => document.getElementById(id)
  const login = $('login')
  const app = $('app')

  const root = document.documentElement
  const savedMode = localStorage.getItem('gorizon-theme')
  if (savedMode === 'light' || savedMode === 'dark') root.dataset.mode = savedMode
  $('theme').textContent = root.dataset.mode === 'dark' ? 'LIGHT' : 'DARK'
  $('theme').addEventListener('click', () => {
    root.dataset.mode = root.dataset.mode === 'dark' ? 'light' : 'dark'
    localStorage.setItem('gorizon-theme', root.dataset.mode)
    $('theme').textContent = root.dataset.mode === 'dark' ? 'LIGHT' : 'DARK'
  })

  let stream = null
  let statusTimer = null

  function showLogin() {
    login.hidden = false
    app.hidden = true
    if (stream) {
      stream.close()
      stream = null
    }
    if (statusTimer) {
      clearInterval(statusTimer)
      statusTimer = null
    }
  }

  function showApp() {
    login.hidden = true
    app.hidden = false
    if (!stream) startStream()
    if (!statusTimer) statusTimer = setInterval(refreshStatus, 5000)
  }

  async function refreshStatus() {
    let response
    try {
      response = await fetch('/admin/status', { credentials: 'same-origin' })
    } catch {
      return
    }
    if (response.status === 401) {
      showLogin()
      return
    }
    if (!response.ok) return
    const status = await response.json()
    showApp()

    $('models').textContent = status.models
    $('card-models').textContent = status.models
    $('card-combos').textContent = status.combos

    const mb = (status.rss_bytes / (1024 * 1024)).toFixed(1) + ' MB'
    $('card-rss').textContent = mb
    $('foot-rss').textContent = mb

    const uptime = formatDuration(status.uptime_seconds)
    $('uptime').textContent = uptime
    $('card-uptime').textContent = uptime
    $('foot-uptime').textContent = uptime
  }

  function formatDuration(seconds) {
    const s = Math.max(0, Math.floor(seconds))
    if (s < 60) return s + 's'
    const m = Math.floor(s / 60)
    if (m < 60) return m + 'm ' + (s % 60) + 's'
    const h = Math.floor(m / 60)
    return h + 'h ' + (m % 60) + 'm'
  }

  function setStreamState(live) {
    $('stream-state').textContent = live ? 'LIVE' : 'OFFLINE'
    $('stream-state').classList.toggle('live', live)
    $('foot-stream').textContent = live ? 'LIVE' : 'OFFLINE'
  }

  function startStream() {
    stream = new EventSource('/admin/logs/stream', { withCredentials: true })
    stream.onopen = () => setStreamState(true)
    stream.onerror = () => {
      setStreamState(false)
      if (stream && stream.readyState === EventSource.CLOSED) stream = null
    }
    stream.onmessage = (event) => {
      try {
        addRow(JSON.parse(event.data))
      } catch {
        // ignore malformed events
      }
    }
  }

  function addRow(entry) {
    const rows = $('rows')
    rows.prepend(renderRow(entry))
    while (rows.children.length > 200) rows.lastChild.remove()
    $('empty').hidden = rows.children.length > 0
  }

  function renderRow(entry) {
    const row = document.createElement('tr')

    const created = entry.CreatedAt ? new Date(entry.CreatedAt) : new Date()
    const time = isNaN(created.getTime()) ? '—' : created.toLocaleTimeString('ru-RU', { hour12: false })

    row.append(
      cell(time),
      cell(entry.StatusCode, statusClass(entry.StatusCode)),
      cell(entry.ClientKeyName || '—'),
      cell(entry.ModelRequested || '—'),
      cell(entry.ProviderKeyName || '—'),
      cell(entry.Modality || '—'),
      cell(entry.TTFTms ? entry.TTFTms + 'ms' : '—'),
      cell((entry.DurationMs || 0) + 'ms'),
      cell(tokenSummary(entry)),
      cell(cost(entry), entry.CacheHit ? 'status-ok' : ''),
    )

    if (entry.CacheHit) {
      row.children[1].append(badge('CACHE HIT', 'cache'))
    }
    if (entry.ErrorMessage) row.title = entry.ErrorMessage
    return row
  }

  async function loadHistory() {
    let response
    try {
      response = await fetch('/admin/logs?limit=200', { credentials: 'same-origin' })
    } catch {
      return
    }
    if (response.status === 401) {
      showLogin()
      return
    }
    if (!response.ok) return
    const payload = await response.json()
    const rows = $('history-rows')
    rows.textContent = ''
    for (const entry of payload.data || []) rows.append(renderRow(entry))
    $('history-empty').hidden = rows.children.length > 0
  }

  $('history-refresh').addEventListener('click', loadHistory)

  function cell(value, className) {
    const td = document.createElement('td')
    td.textContent = value === 0 ? '0' : value || '—'
    if (className) td.className = className
    return td
  }

  function badge(text, className) {
    const span = document.createElement('span')
    span.className = 'badge ' + className
    span.textContent = text
    return span
  }

  function statusClass(code) {
    if (!code) return ''
    if (code < 300) return 'status-ok'
    if (code < 500) return 'status-warn'
    return 'status-bad'
  }

  function tokenSummary(entry) {
    const prompt = entry.PromptTokens || 0
    const completion = entry.CompletionTokens || 0
    if (prompt === 0 && completion === 0) return '—'
    return prompt + ' / ' + completion
  }

  function cost(entry) {
    if (entry.CacheHit) return '0.00'
    if (!entry.Cost) return '0.00'
    return entry.Cost.toFixed(6)
  }

  $('login-form').addEventListener('submit', async (event) => {
    event.preventDefault()
    $('login-error').hidden = true
    let response
    try {
      response = await fetch('/admin/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ password: $('password').value }),
      })
    } catch {
      $('login-error').hidden = false
      return
    }
    if (!response.ok) {
      $('login-error').hidden = false
      return
    }
    $('password').value = ''
    refreshStatus()
  })

  $('logout').addEventListener('click', async () => {
    document.cookie = 'gorizon_admin=; Path=/admin; Max-Age=0'
    showLogin()
  })

  document.querySelectorAll('.nav[data-section]').forEach((button) => {
    button.addEventListener('click', () => {
      document.querySelectorAll('.nav[data-section]').forEach((other) => other.classList.toggle('active', other === button))
      document.querySelectorAll('.section').forEach((section) => {
        section.hidden = section.id !== button.dataset.section
      })
      if (button.dataset.section === 'history') loadHistory()
    })
  })

  refreshStatus()
})()
