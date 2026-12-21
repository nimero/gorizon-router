import { t } from '../i18n.js'
import { $, el, cell, formatDateTime, formatMegabytes, formatNumber } from '../utils.js'
import { api } from '../api.js'
import { loadSection, openDrawer, closeDrawer, drawerForm, formField, makeInput, showApiNotice, showApiDrawerError, showDrawerError, actionMenu, showNotice, statusLine, armConfirm, makeButton } from '../ui.js'

export function matchSettings(setting, term) {
  return String(setting.Key + ' ' + setting.Value).toLowerCase().includes(term)
}

// Keys with their own panel above, or that only the router itself writes,
// stay out of the raw table so it lists what an operator can tune by hand.
const panelKeys = new Set([
  'admin_password_hash', 'admin_jwt_secret', 'admin_session_epoch', 'master_key_canary',
  'ui_language', 'currency', 'currency_sync', 'currency_sync_at', 'model_sync_at',
  'first_byte_timeout_seconds', 'header_timeout_seconds', 'stream_idle_timeout_seconds', 'failover_retries',
  'breaker_failures', 'breaker_window_seconds', 'breaker_base_seconds', 'breaker_max_seconds',
])

const editableSettings = (rows) => rows.filter((setting) => !panelKeys.has(setting.Key))

export const loadSettings = () => loadSection('settings', '/admin/settings', renderSetting, matchSettings, editableSettings)

export function renderSetting(setting) {
  const row = el('tr')
  const value = setting.Value === '[redacted]' ? t('settings.redacted') : setting.Value
  row.append(cell(setting.Key), cell(value, 'setting-value'), settingsActions(setting))
  return row
}

export function settingsActions(setting) {
  const td = el('td')
  const actions = el('div', 'actions-cell')
  actions.append(actionMenu([
    { label: t('common.edit'), action: () => openSettingDrawer(setting) },
    {
      label: t('common.delete'),
      confirmLabel: t('common.confirmDelete'),
      danger: true,
      action: async () => {
        const result = await api('/admin/settings/' + encodeURIComponent(setting.Key), { method: 'DELETE' })
        if (!result.ok) {
          showApiNotice('settings', result)
          return
        }
        loadSettings()
        refreshCurrencyPanels(setting.Key)
      },
    },
  ]))
  td.append(actions)
  return td
}

function refreshCurrencyPanels(key) {
  if (key === 'currency') loadCurrencyPanel()
  if (key === 'currency_sync' || key === 'currency_sync_at') loadCurrencySource()
}

export function openSettingDrawer(setting) {
  const editing = !!setting
  const masked = editing && setting.Value === '[redacted]'
  openDrawer(t(editing ? 'settings.editTitle' : 'settings.createTitle'), (body) => {
    const { form, actions, save } = drawerForm(editing ? 'common.save' : 'common.create')
    const key = makeInput('text', setting ? setting.Key : '')
    key.disabled = editing
    const value = el('textarea')
    value.value = setting && !masked ? setting.Value : ''
    if (masked) value.placeholder = t('settings.redactedPlaceholder')
    form.append(formField(t('settings.key'), key, true), formField(t('settings.value'), value, true))
    body.append(form, actions)
    save.addEventListener('click', async () => {
      if (masked && value.value === '') {
        showDrawerError(t('settings.valueRequired'))
        return
      }
      save.disabled = true
      const path = editing ? '/admin/settings/' + encodeURIComponent(setting.Key) : '/admin/settings'
      const payload = editing ? { value: value.value } : { key: key.value.trim(), value: value.value }
      const result = await api(path, { method: editing ? 'PUT' : 'POST', body: JSON.stringify(payload) })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      showNotice('settings', 'settings.saved', false)
      loadSettings()
      refreshCurrencyPanels(editing ? setting.Key : key.value.trim())
    })
  })
}

export function openPasswordDrawer() {
  openDrawer(t('settings.passwordTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing: true })
    const current = makeInput('password', '')
    const password = makeInput('password', '')
    const confirm = makeInput('password', '')
    current.autocomplete = 'current-password'
    password.autocomplete = 'new-password'
    confirm.autocomplete = 'new-password'
    form.append(
      formField(t('settings.currentPassword'), current, true),
      formField(t('settings.newPassword'), password, true),
      formField(t('settings.confirmPassword'), confirm, true),
    )
    body.append(form, actions)
    save.addEventListener('click', async () => {
      const bytes = new TextEncoder().encode(password.value).length
      if (bytes < 8 || bytes > 72) {
        showDrawerError(t('settings.passwordWeak'))
        return
      }
      if (password.value !== confirm.value) {
        showDrawerError(t('settings.passwordMismatch'))
        return
      }
      save.disabled = true
      const result = await api('/admin/password', {
        method: 'PUT',
        body: JSON.stringify({ current_password: current.value, new_password: password.value }),
      })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      showNotice('settings', 'settings.passwordChanged', false)
    })
  })
}

export async function loadCurrencyPanel() {
  const result = await api('/admin/settings')
  if (!result.ok) return
  const setting = (result.data.data || []).find((item) => item.Key === 'currency')
  let base = 'USD'
  let rates = {}
  if (setting) {
    try {
      const parsed = JSON.parse(setting.Value)
      if (parsed.base) base = String(parsed.base).toUpperCase()
      if (parsed.rates && typeof parsed.rates === 'object' && !Array.isArray(parsed.rates)) rates = parsed.rates
    } catch {
      // A malformed stored value falls back to USD and empty rates.
    }
  }
  $('currency-base').value = base
  $('currency-rates').value = Object.keys(rates).length ? JSON.stringify(rates, null, 2) : ''
}

export function showCurrencyStatus(key, isError) {
  statusLine('currency-status', key, { tone: isError ? 'bad' : 'ok' })
}

export async function saveCurrency() {
  const text = $('currency-rates').value.trim()
  let rates = {}
  if (text) {
    try {
      rates = JSON.parse(text)
    } catch {
      showCurrencyStatus('settings.currencyInvalid', true)
      return
    }
  }
  if (!rates || typeof rates !== 'object' || Array.isArray(rates)) {
    showCurrencyStatus('settings.currencyInvalid', true)
    return
  }
  const cleaned = {}
  for (const [code, value] of Object.entries(rates)) {
    const upper = String(code).trim().toUpperCase()
    const number = Number(value)
    if (!/^[A-Z]{3}$/.test(upper) || !(number > 0)) {
      showCurrencyStatus('settings.currencyInvalid', true)
      return
    }
    if (upper !== $('currency-base').value) cleaned[upper] = number
  }
  const value = JSON.stringify({ base: $('currency-base').value, rates: cleaned })
  const result = await api('/admin/settings/currency', {
    method: 'PUT',
    body: JSON.stringify({ value }),
  })
  if (!result.ok) {
    showApiNotice('settings', result, 'settings.currencyInvalid')
    return
  }
  showCurrencyStatus('settings.currencySaved', false)
  loadSettings()
  loadCurrencyPanel()
  loadCurrencySource()
  window.dispatchEvent(new CustomEvent('gorizon:refresh-status'))
}

function showCurrencySyncStatus(key, isError, params) {
  statusLine('currency-sync-status', key, { tone: isError ? 'bad' : 'ok', vars: params })
}

export function toggleCurrencySyncMapping() {
  $('currency-sync-xml-field').hidden = $('currency-sync-format').value !== 'xml'
}

export async function loadCurrencySource() {
  const result = await api('/admin/settings')
  if (!result.ok) return
  const settings = result.data.data || []
  const setting = settings.find((item) => item.Key === 'currency_sync')
  let cfg = { url: '', format: 'json' }
  if (setting && setting.Value) {
    try {
      const parsed = JSON.parse(setting.Value)
      if (parsed && typeof parsed === 'object') cfg = Object.assign(cfg, parsed)
    } catch {
      // A malformed source keeps the empty defaults until it is saved again.
    }
  }
  $('currency-sync-url').value = cfg.url || ''
  $('currency-sync-format').value = cfg.format || 'json'
  if (cfg.format === 'xml') {
    $('currency-sync-xml').value = JSON.stringify({
      base: cfg.base || '',
      item: cfg.item || '',
      code: cfg.code || '',
      rate: cfg.rate || '',
      nominal: cfg.nominal || '',
      direction: cfg.direction || 'base_per_unit',
    }, null, 2)
  }
  toggleCurrencySyncMapping()
  const synced = settings.find((item) => item.Key === 'currency_sync_at')
  const seconds = synced ? Number(synced.Value) : 0
  const stale = seconds > 0 && Date.now() - seconds * 1000 > 72 * 3600 * 1000
  $('currency-sync-date').textContent = seconds > 0
    ? t('settings.rateSourceLast', { value: formatDateTime(seconds * 1000) }) + (stale ? ' // ' + t('settings.rateSourceStale') : '')
    : t('settings.rateSourceNever')
}

export async function saveCurrencySource() {
  const cfg = {
    url: $('currency-sync-url').value.trim(),
    format: $('currency-sync-format').value,
  }
  if (cfg.format === 'xml') {
    try {
      const mapping = JSON.parse($('currency-sync-xml').value || '{}')
      Object.assign(cfg, mapping)
    } catch {
      showCurrencySyncStatus('settings.rateSourceInvalid', true)
      return
    }
  }
  const result = await api('/admin/settings/currency_sync', {
    method: 'PUT',
    body: JSON.stringify({ value: JSON.stringify(cfg) }),
  })
  if (!result.ok) {
    showApiNotice('settings', result, 'settings.rateSourceInvalid')
    return
  }
  showCurrencySyncStatus('settings.rateSourceSaved', false)
  loadSettings()
  loadCurrencySource()
}

export async function syncCurrencyNow() {
  const result = await api('/admin/currency/sync', { method: 'POST' })
  if (!result.ok) {
    showApiNotice('settings', result, 'settings.rateSourceSyncFailed')
    return
  }
  showCurrencySyncStatus('settings.rateSourceSynced', false, {
    rates: result.data.rates || 0,
    value: formatDateTime(result.data.synced_at),
  })
  loadSettings()
  loadCurrencyPanel()
  loadCurrencySource()
  window.dispatchEvent(new CustomEvent('gorizon:refresh-status'))
}

const failoverFields = {
  'failover-timeouts': [
    ['first_byte_timeout_seconds', 'settings.firstByte', '10'],
    ['header_timeout_seconds', 'settings.headerTimeout', '60'],
    ['stream_idle_timeout_seconds', 'settings.streamIdle', '90'],
    ['failover_retries', 'settings.failoverRetries', '0'],
  ],
  'failover-breaker': [
    ['breaker_failures', 'settings.breakerFailures', '5'],
    ['breaker_window_seconds', 'settings.breakerWindow', '60'],
    ['breaker_base_seconds', 'settings.breakerBase', '30'],
    ['breaker_max_seconds', 'settings.breakerMax', '600'],
  ],
}

const failoverInputs = new Map()

function buildFailoverFields() {
  failoverInputs.clear()
  for (const [containerId, fields] of Object.entries(failoverFields)) {
    const container = $(containerId)
    container.textContent = ''
    for (const [key, label, fallback] of fields) {
      const input = makeInput('number', '', fallback)
      input.min = key === 'failover_retries' ? '0' : '1'
      failoverInputs.set(key, input)
      const field = el('label', 'form-field')
      field.append(el('span', '', t(label)), input)
      container.append(field)
    }
  }
}

export async function loadFailoverPanel() {
  buildFailoverFields()
  const result = await api('/admin/settings')
  if (!result.ok) return
  const stored = new Map((result.data.data || []).map((item) => [item.Key, item.Value]))
  for (const [key, input] of failoverInputs) input.value = stored.get(key) || ''
}

export async function saveFailover() {
  for (const [key, input] of failoverInputs) {
    const value = input.value.trim()
    const result = value
      ? await api('/admin/settings/' + key, { method: 'PUT', body: JSON.stringify({ value }) })
      : await api('/admin/settings/' + key, { method: 'DELETE' })
    if (!result.ok && !(value === '' && result.status === 404)) {
      showApiNotice('settings', result)
      return
    }
  }
  statusLine('failover-status', 'settings.failoverSaved', { tone: 'ok' })
  loadSettings()
}

export async function loadCachePanel() {
  const result = await api('/admin/status')
  if (!result.ok) return
  $('cache-usage').textContent = t('cache.usage', {
    count: formatNumber(result.data.cache_entries || 0),
    size: formatMegabytes(result.data.cache_bytes),
  })
  const button = makeButton(t('cache.clear'), { variant: 'danger', disabled: !result.data.cache_entries })
  armConfirm(button, { confirmKey: 'common.confirmDelete' })
  button.addEventListener('click', clearCache)
  $('cache-actions').replaceChildren(button)
}

async function clearCache() {
  const result = await api('/admin/cache', { method: 'DELETE' })
  if (!result.ok) {
    showApiNotice('settings', result)
    return
  }
  showNotice('settings', 'cache.cleared', false, { count: formatNumber(result.data.removed) })
  loadCachePanel()
  window.dispatchEvent(new CustomEvent('gorizon:refresh-status'))
}
