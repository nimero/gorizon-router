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

  const sectionBoxes = {
    quotas: { panel: 'quotas-list', rows: 'quotas-list' },
    providers: { panel: 'providers-list', rows: 'providers-list' },
    combos: { panel: 'combos-list', rows: 'combos-list' },
    'client-keys': { panel: 'client-keys-table', rows: 'client-keys-rows' },
    proxies: { panel: 'proxies-list', rows: 'proxies-list' },
    settings: { panel: 'settings-table', rows: 'settings-rows' },
  }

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

  async function api(path) {
    let response
    try {
      response = await fetch(path, { credentials: 'same-origin' })
    } catch {
      return { ok: false, network: true }
    }
    if (response.status === 401) {
      showLogin()
      return { ok: false, unauthorized: true }
    }
    if (!response.ok) return { ok: false, status: response.status }
    try {
      return { ok: true, data: await response.json() }
    } catch {
      return { ok: false, parse: true }
    }
  }

  async function refreshStatus() {
    const result = await api('/admin/status')
    if (!result.ok) {
      if (!result.unauthorized) $('overview-error').hidden = false
      return
    }
    $('overview-error').hidden = true
    const status = result.data
    showApp()

    const proxies = (status.proxies_alive || 0) + '/' + (status.proxies_total || 0)
    $('models').textContent = status.models
    $('proxies').textContent = proxies
    $('card-models').textContent = status.models
    $('card-combos').textContent = status.combos
    $('card-proxies').textContent = proxies

    const mb = (status.rss_bytes / (1024 * 1024)).toFixed(1) + ' MB'
    $('card-rss').textContent = mb
    $('foot-rss').textContent = mb

    const uptime = formatDuration(status.uptime_seconds)
    $('uptime').textContent = uptime
    $('foot-uptime').textContent = uptime
  }

  async function bootstrap() {
    const result = await api('/admin/session')
    if (!result.ok) {
      showLogin()
      return
    }
    if (result.data.authenticated) {
      showApp()
      refreshStatus()
      loadQuotas()
      return
    }
    showLogin()
    if (!result.data.login_enabled) {
      showLoginError('ADMIN LOGIN IS DISABLED IN SETTINGS')
    }
  }

  function showLoginError(message) {
    $('login-error').textContent = message
    $('login-error').hidden = false
  }

  function loginError(status) {
    if (status === 429) return 'TOO MANY ATTEMPTS. WAIT AND RETRY.'
    if (status === 503) return 'ADMIN LOGIN IS DISABLED IN SETTINGS'
    return 'INVALID PASSWORD'
  }

  function formatDuration(seconds) {
    const s = Math.max(0, Math.floor(seconds))
    if (s < 60) return s + 's'
    const m = Math.floor(s / 60)
    if (m < 60) return m + 'm ' + (s % 60) + 's'
    const h = Math.floor(m / 60)
    return h + 'h ' + (m % 60) + 'm'
  }

  function formatClock(value) {
    if (!value) return '-'
    const date = new Date(value)
    if (isNaN(date.getTime())) return '-'
    return date.toLocaleTimeString('ru-RU', { hour12: false })
  }

  function formatDateTime(value) {
    if (!value) return '-'
    const date = new Date(value)
    if (isNaN(date.getTime())) return '-'
    return date.toLocaleString('ru-RU', { hour12: false })
  }

  function remaining(value) {
    if (!value) return '-'
    const ms = new Date(value).getTime() - Date.now()
    if (isNaN(ms)) return '-'
    if (ms <= 0) return 'READY'
    return formatDuration(ms / 1000)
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
        // The hub only sends JSON; ignore a partial frame instead of breaking the stream.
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
    const time = formatClock(entry.CreatedAt)
    row.title = entry.CreatedAt ? formatDateTime(entry.CreatedAt) : time

    const statusCell = cell(entry.StatusCode, statusClass(entry.StatusCode))
    if (entry.CacheHit) statusCell.append(' ', badge('CACHE HIT', 'cache'))

    row.append(
      cell(time),
      statusCell,
      cell(entry.ClientKeyName || '-'),
      cell(entry.ModelRequested || '-'),
      cell(entry.ProviderKeyName || '-'),
      cell(entry.Modality || '-'),
      cell(latencySummary(entry)),
      cell(tokenSummary(entry)),
      cell(cost(entry), entry.CacheHit ? 'status-ok' : ''),
    )
    if (entry.ErrorMessage) row.title = entry.ErrorMessage
    return row
  }

  function cell(value, className) {
    const td = document.createElement('td')
    td.textContent = value === 0 ? '0' : value || '-'
    if (className) td.className = className
    return td
  }

  function el(tag, className, text) {
    const node = document.createElement(tag)
    if (className) node.className = className
    if (text !== undefined && text !== null) node.textContent = String(text)
    return node
  }

  function badge(text, className) {
    return el('span', 'badge ' + (className || ''), text)
  }

  function chip(text, extra) {
    return el('span', 'chip ' + (extra || ''), text)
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
    if (prompt === 0 && completion === 0) return '-'
    return prompt + ' / ' + completion
  }

  function latencySummary(entry) {
    const ttft = entry.TTFTms ? entry.TTFTms + 'ms' : '-'
    const total = (entry.DurationMs || 0) + 'ms'
    return ttft + ' / ' + total
  }

  function cost(entry) {
    if (entry.CacheHit) return '0.00'
    if (!entry.Cost) return '0.00'
    return entry.Cost.toFixed(6)
  }

  function grid(headers) {
    const table = el('table', 'grid mono')
    const thead = el('thead')
    const row = el('tr')
    for (const header of headers) row.append(el('th', '', header))
    thead.append(row)
    table.append(thead)
    return table
  }

  function setSectionState(name, state) {
    const loading = $(name + '-loading')
    const error = $(name + '-error')
    const empty = $(name + '-empty')
    const target = sectionBoxes[name]
    const panel = target && $(target.panel)
    if (loading) loading.hidden = state !== 'loading'
    if (error) error.hidden = state !== 'error'
    if (empty) empty.hidden = state !== 'empty'
    if (panel) panel.hidden = state !== 'ready'
  }

  async function loadSection(name, path, render) {
    setSectionState(name, 'loading')
    const result = await api(path)
    if (!result.ok) {
      if (!result.unauthorized) setSectionState(name, 'error')
      return
    }
    const items = result.data.data || []
    const target = sectionBoxes[name]
    const rows = $(target.rows)
    rows.textContent = ''
    for (const item of items) rows.append(render(item))
    setSectionState(name, items.length ? 'ready' : 'empty')
  }

  const loadProviders = () => loadSection('providers', '/admin/providers', renderProvider)
  const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderQuota)
  const loadCombos = () => loadSection('combos', '/admin/combos', renderCombo)
  const loadClientKeys = () => loadSection('client-keys', '/admin/client-keys', renderClientKey)
  const loadProxies = () => loadSection('proxies', '/admin/proxies', renderPool)
  const loadSettings = () => loadSection('settings', '/admin/settings', renderSetting)

  function renderProvider(provider) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', provider.Name))
    title.append(badge(provider.Enabled ? 'ENABLED' : 'DISABLED', provider.Enabled ? 'status-ok' : 'status-muted'))
    if (provider.KillSwitch) title.append(badge('STRICT IP LOCK ACTIVE', 'status-bad'))
    titleBlock.append(title, el('p', 'note mono', provider.Type + ' // ' + provider.BaseURL))

    const chips = el('div', 'chips mono')
    chips.append(chip('ROTATION: ' + provider.KeyRotation))
    chips.append(chip('MODELS: ' + provider.ModelCount))
    chips.append(chip(provider.ProxyPoolID ? 'POOL: ' + provider.ProxyPoolID : 'DIRECT', provider.ProxyPoolID ? '' : 'muted'))
    head.append(titleBlock, chips)
    card.append(head)

    if (provider.Keys && provider.Keys.length) {
      card.append(renderProviderKeys(provider.Keys, provider.ID))
    } else {
      card.append(el('p', 'empty', 'No keys configured for this provider.'))
    }
    card.append(renderModels(provider.Models || []))
    return card
  }

  function renderProviderKeys(keys, providerID) {
    const wrap = el('div', 'table-wrap')
    const table = grid(['KEY', 'HINT', 'WEIGHT', 'STATUS', 'COOLDOWN', 'STICKY PROXY', 'LAST USED', 'ACTIONS'])
    table.classList.add('compact')
    const body = el('tbody')
    for (const key of keys) {
      const row = el('tr')
      row.append(
        cell(key.Name),
        cell(key.KeyHint),
        cell(key.Weight),
        cellNode(keyStatus(key.Status)),
        cell(key.Status === 'cooldown' ? remaining(key.CooldownUntil) : '-'),
        cell(key.StickyProxyID ? key.StickyProxyID : '-'),
        cell(formatDateTime(key.LastUsedAt)),
        actionsCell(key, providerID),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    return wrap
  }

  function actionsCell(key, providerID) {
    const td = el('td')
    if (key.Status === 'active') {
      td.textContent = '-'
      return td
    }
    const button = el('button', 'btn', 'RESET')
    button.type = 'button'
    button.addEventListener('click', async () => {
      button.disabled = true
      let response
      try {
        response = await fetch('/admin/providers/' + providerID + '/keys/' + key.ID + '/reset', {
          method: 'POST',
          credentials: 'same-origin',
        })
      } catch {
        button.disabled = false
        button.textContent = 'RETRY'
        return
      }
      if (response.status === 401) {
        showLogin()
        return
      }
      if (!response.ok) {
        button.disabled = false
        button.textContent = 'RETRY'
        return
      }
      loadProviders()
    })
    td.append(button)
    return td
  }

  function keyStatus(status) {
    switch (status) {
      case 'active':
        return badge('ACTIVE [OK]', 'status-ok')
      case 'cooldown':
        return badge('COOLDOWN [429]', 'status-warn')
      case 'exhausted':
        return badge('EXHAUSTED [DEAD]', 'status-bad')
      case 'disabled':
        return badge('DISABLED [OFF]', 'status-muted')
      default:
        return badge(String(status || 'UNKNOWN').toUpperCase(), 'status-muted')
    }
  }

  function renderModels(models) {
    const details = el('details', 'models-toggle')
    details.append(el('summary', '', 'MODELS [' + models.length + ']'))
    if (!models.length) {
      details.append(el('p', 'empty', 'No models configured for this provider.'))
      return details
    }
    const wrap = el('div', 'table-wrap')
    const table = grid(['MODEL', 'ALIAS', 'MODALITY', 'INPUT', 'OUTPUT', 'CONTEXT', 'STATE'])
    const body = el('tbody')
    for (const model of models) {
      const row = el('tr')
      row.append(
        cell(model.ModelID),
        cell(model.Alias || '-'),
        cell(model.Modality),
        cell(model.InputPrice + ' ' + model.Currency),
        cell(model.OutputPrice + ' ' + model.Currency),
        cell(model.ContextLength || '-'),
        cellNode(badge(model.Enabled ? 'ENABLED' : 'DISABLED', model.Enabled ? 'status-ok' : 'status-muted')),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    details.append(wrap)
    return details
  }

  function renderQuota(quota) {
    const card = el('article', 'panel quota-card')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', quota.key_name), keyStatus(quota.key_status))
    const meta = quota.provider_type && quota.provider_type !== quota.provider_name
      ? quota.provider_name + ' // ' + quota.provider_type
      : quota.provider_name
    titleBlock.append(title, el('p', 'note mono', meta))

    const chips = el('div', 'chips mono')
    chips.append(chip('RUNTIME'))
    head.append(titleBlock, chips)
    card.append(head)

    const body = el('div', 'quota-body')
    if (quota.rule_requests || quota.rule_tokens) {
      if (quota.rule_requests) body.append(quotaRow('REQUESTS', quota.requests_in_window, quota.rule_requests))
      if (quota.rule_tokens) body.append(quotaRow('TOKENS', quota.tokens_in_window, quota.rule_tokens))
      body.append(el('p', 'note mono', quota.window_resets_at ? 'WINDOW RESETS IN ' + remaining(quota.window_resets_at) : 'WINDOW EMPTY'))
    } else {
      body.append(el('p', 'quota-line mono', 'NO LOCAL WINDOW RULE'))
    }

    const upstream = el('div', 'quota-upstream mono')
    if (quota.balance !== null && quota.balance !== undefined) {
      upstream.append(el('span', '', 'BALANCE ' + quota.balance.toFixed(2) + ' ' + (quota.currency || '')))
    }
    if (quota.remaining_requests !== null && quota.remaining_requests !== undefined) {
      upstream.append(el('span', '', 'REQUESTS LEFT ' + formatNumber(quota.remaining_requests) + (quota.limit_requests ? ' / ' + formatNumber(quota.limit_requests) : '')))
    }
    if (quota.remaining_tokens !== null && quota.remaining_tokens !== undefined) {
      upstream.append(el('span', '', 'TOKENS LEFT ' + formatNumber(quota.remaining_tokens) + (quota.limit_tokens ? ' / ' + formatNumber(quota.limit_tokens) : '')))
    }
    if (quota.resets_at) upstream.append(el('span', '', 'UPSTREAM RESET IN ' + remaining(quota.resets_at)))
    if (!upstream.children.length) {
      upstream.append(el('span', 'note', 'NO UPSTREAM READING'))
    } else if (quota.observed_at) {
      upstream.append(el('span', 'note', 'OBSERVED ' + formatDateTime(quota.observed_at)))
    }
    body.append(upstream)
    card.append(body)
    return card
  }

  function quotaRow(label, used, limit) {
    const percent = Math.min(100, Math.round((used / limit) * 100))
    const box = el('div', 'quota-row')
    const head = el('div', 'quota-row-head mono')
    head.append(
      el('span', '', label),
      el('span', '', formatNumber(used) + ' / ' + formatNumber(limit) + ' (' + percent + '%)'),
    )
    const bar = el('div', 'bar')
    bar.setAttribute('role', 'progressbar')
    bar.setAttribute('aria-label', label + ' used')
    bar.setAttribute('aria-valuemin', '0')
    bar.setAttribute('aria-valuemax', String(limit))
    bar.setAttribute('aria-valuenow', String(used))
    const fill = el('span', percent >= 95 ? 'bad' : percent >= 75 ? 'warn' : '')
    fill.style.width = percent + '%'
    bar.append(fill)
    box.append(head, bar)
    return box
  }

  function formatNumber(value) {
    return Number(value).toLocaleString('en-US')
  }

  function renderCombo(combo) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', combo.Name))
    title.append(badge(String(combo.Strategy || '').toUpperCase(), 'status-warn'))
    const targets = combo.Targets || []
    titleBlock.append(title, el('p', 'note mono', targets.length + ' TARGET(S)'))

    const chips = el('div', 'chips mono')
    if (combo.Config && combo.Config.context_threshold) {
      chips.append(chip('CONTEXT > ' + combo.Config.context_threshold))
    }
    if (combo.Config && combo.Config.long_context_model) {
      chips.append(chip('LONG: ' + combo.Config.long_context_model))
    }
    if (combo.Config && combo.Config.image_model) {
      chips.append(chip('IMAGE: ' + combo.Config.image_model))
    }
    head.append(titleBlock, chips)
    card.append(head)

    if (!targets.length) {
      card.append(el('p', 'empty', 'This combo has no targets. Add targets_json rows to route it.'))
      return card
    }
    const pipeline = el('ol', 'pipeline')
    targets.forEach((target, index) => {
      const step = el('li', 'pipeline-step')
      step.append(
        el('span', 'pipeline-index mono', String(index + 1).padStart(2, '0')),
        el('span', 'pipeline-model mono', target.Model),
        el('span', 'note mono', 'WEIGHT ' + target.Weight),
      )
      pipeline.append(step)
      if (combo.Strategy === 'fallback' && index < targets.length - 1) {
        pipeline.append(el('li', 'pipeline-cond mono', 'NEXT ON 5xx / TIMEOUT > 3s'))
      }
    })
    card.append(pipeline)
    return card
  }

  function renderClientKey(key) {
    const row = el('tr')
    row.append(
      clientCell(key),
      limitsCell(key),
      budgetCell(key),
      cell(String(key.ResetPeriod || '').toUpperCase()),
      modelsCell(key.AllowedModels || []),
      flagsCell(key),
    )
    return row
  }

  function clientCell(key) {
    const td = el('td', 'client-cell')
    td.append(el('span', 'client-name', key.Name), el('span', 'note mono', key.KeyPrefix))
    return td
  }

  function limitsCell(key) {
    const td = el('td', 'limits-cell')
    td.append(
      el('span', 'mono', 'RPM ' + (key.RPMLimit || 'UNLIMITED')),
      el('span', 'mono', 'TPM ' + (key.TPMLimit || 'UNLIMITED')),
    )
    return td
  }

  function flagsCell(key) {
    const td = el('td')
    const stack = el('div', 'flag-stack')
    stack.append(
      badge(key.Active ? 'ACTIVE' : 'DISABLED', key.Active ? 'status-ok' : 'status-muted'),
      badge(key.CacheEnabled ? 'CACHE ON' : 'CACHE OFF', key.CacheEnabled ? 'status-ok' : 'status-muted'),
    )
    td.append(stack)
    return td
  }

  function budgetCell(key) {
    const td = el('td')
    if (!key.BudgetLimit) {
      td.append(el('span', 'note mono', 'UNLIMITED'))
      return td
    }
    const percent = Math.min(100, Math.round((key.BudgetUsed / key.BudgetLimit) * 100))
    const box = el('div', 'budget')
    box.append(el('span', 'budget-label mono', key.BudgetUsed.toFixed(2) + ' / ' + key.BudgetLimit.toFixed(2) + ' (' + percent + '%)'))
    const bar = el('div', 'bar')
    bar.setAttribute('role', 'progressbar')
    bar.setAttribute('aria-label', 'Budget used for ' + key.Name)
    bar.setAttribute('aria-valuemin', '0')
    bar.setAttribute('aria-valuemax', String(key.BudgetLimit))
    bar.setAttribute('aria-valuenow', String(key.BudgetUsed))
    const fill = el('span', percent >= 95 ? 'bad' : percent >= 75 ? 'warn' : '')
    fill.style.width = percent + '%'
    bar.append(fill)
    box.append(bar)
    td.append(box)
    return td
  }

  function modelsCell(models) {
    const td = el('td', 'models-cell')
    if (!models.length) {
      td.append(el('span', 'note mono', 'ALL'))
      return td
    }
    if (models.length <= 2) {
      td.textContent = models.join(', ')
      return td
    }
    const text = models.length + ' MODELS'
    td.textContent = text
    td.title = models.join(', ')
    return td
  }

  function renderPool(pool) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    titleBlock.append(el('h2', 'provider-name', pool.Name))
    titleBlock.append(el('p', 'note mono', pool.HealthCheckURL || 'NO HEALTH CHECK URL'))
    const chips = el('div', 'chips mono')
    chips.append(chip('STRATEGY: ' + pool.Strategy))
    chips.append(chip('INTERVAL: ' + pool.CheckIntervalSec + 's'))
    head.append(titleBlock, chips)
    card.append(head)

    if (!pool.Proxies || !pool.Proxies.length) {
      card.append(el('p', 'empty', 'No proxies in this pool. Add rows to the proxies table.'))
      return card
    }
    const wrap = el('div', 'table-wrap')
    const table = grid(['ID', 'PROTOCOL', 'ENDPOINT', 'LIVE', 'LATENCY', 'LAST CHECK'])
    const body = el('tbody')
    for (const proxy of pool.Proxies) {
      const row = el('tr')
      row.append(
        cell(proxy.ID),
        cell(String(proxy.Protocol || '').toUpperCase()),
        cell(proxy.URL),
        cellNode(badge(proxy.Alive ? 'ALIVE' : 'DEAD', proxy.Alive ? 'status-ok' : 'status-bad')),
        cell(proxy.Alive ? (proxy.LatencyMs || 0) + 'ms' : '-'),
        cell(formatDateTime(proxy.LastCheckedAt)),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    card.append(wrap)
    return card
  }

  function renderSetting(setting) {
    const row = el('tr')
    row.append(cell(setting.Key), cell(setting.Value, 'setting-value'))
    return row
  }

  function cellNode(node) {
    const td = el('td')
    td.append(node)
    return td
  }

  function setHistoryState(state) {
    $('history-loading').hidden = state !== 'loading'
    $('history-error').hidden = state !== 'error'
    if (state === 'loading') {
      $('history-table').hidden = true
      $('history-empty').hidden = true
    }
  }

  function historyParams() {
    const params = new URLSearchParams()
    const model = $('filter-model').value.trim()
    const status = $('filter-status').value.trim()
    const clientKey = $('filter-client-key').value.trim()
    const providerKey = $('filter-provider-key').value.trim()
    if (model) params.set('model', model)
    if (status) params.set('status', status)
    if (clientKey) params.set('client_key_id', clientKey)
    if (providerKey) params.set('provider_key_id', providerKey)
    if ($('filter-cache').checked) params.set('cache', '1')
    params.set('limit', $('filter-limit').value)
    return params
  }

  async function loadHistory() {
    setHistoryState('loading')
    const params = historyParams()
    const result = await api('/admin/logs?' + params.toString())
    if (!result.ok) {
      if (!result.unauthorized) setHistoryState('error')
      return
    }
    const rows = $('history-rows')
    rows.textContent = ''
    for (const entry of result.data.data || []) rows.append(renderRow(entry))

    const hasRows = rows.children.length > 0
    $('history-table').hidden = !hasRows
    $('history-empty').hidden = hasRows
    const filtered = ['model', 'status', 'client_key_id', 'provider_key_id', 'cache'].some((key) => params.has(key))
    $('history-empty').textContent = filtered
      ? 'No requests match these filters. Clear one and apply again.'
      : 'No logs yet. Requests appear here after the writer flushes them.'
    setHistoryState(hasRows ? 'ready' : 'empty')
  }

  function showLogsView(view) {
    const live = view === 'live'
    $('tab-live').classList.toggle('active', live)
    $('tab-history').classList.toggle('active', !live)
    $('tab-live').setAttribute('aria-pressed', String(live))
    $('tab-history').setAttribute('aria-pressed', String(!live))
    $('live-view').hidden = !live
    $('history-view').hidden = live
    $('live-note').hidden = !live
    $('history-note').hidden = live
    if (!live) loadHistory()
  }

  $('tab-live').addEventListener('click', () => showLogsView('live'))
  $('tab-history').addEventListener('click', () => showLogsView('history'))
  $('quotas-refresh').addEventListener('click', loadQuotas)
  $('history-filters').addEventListener('submit', (event) => {
    event.preventDefault()
    loadHistory()
  })
  $('history-reset').addEventListener('click', () => {
    setTimeout(loadHistory, 0)
  })

  $('login-form').addEventListener('submit', async (event) => {
    event.preventDefault()
    $('login-error').textContent = 'INVALID PASSWORD'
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
      showLoginError('LOGIN REQUEST FAILED. CHECK THE ROUTER AND RETRY.')
      return
    }
    if (!response.ok) {
      showLoginError(loginError(response.status))
      return
    }
    $('password').value = ''
    refreshStatus()
  })

  $('logout').addEventListener('click', () => {
    document.cookie = 'gorizon_admin=; Path=/admin; Max-Age=0'
    showLogin()
  })

  const loaders = {
    providers: loadProviders,
    combos: loadCombos,
    'client-keys': loadClientKeys,
    proxies: loadProxies,
    settings: loadSettings,
  }

  document.querySelectorAll('.nav[data-section]').forEach((button) => {
    button.addEventListener('click', () => {
      document.querySelectorAll('.nav[data-section]').forEach((other) => other.classList.toggle('active', other === button))
      document.querySelectorAll('.section').forEach((section) => {
        section.hidden = section.id !== button.dataset.section
      })
      if (button.dataset.section === 'overview') {
        refreshStatus()
        loadQuotas()
      }
      if (button.dataset.section === 'logs' && !$('history-view').hidden) loadHistory()
      const loader = loaders[button.dataset.section]
      if (loader) loader()
    })
  })

  bootstrap()
})()
