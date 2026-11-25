import { t } from '../i18n.js'
import { $, el, cell, badge, formatDateTime } from '../utils.js'
import { api } from '../api.js'
import { loadSection, openDrawer, closeDrawer, drawerForm, formField, makeInput, showApiNotice, showApiDrawerError, showDrawerError, actionMenu, showNotice } from '../ui.js'
import { statusNoticeTimer, setStatusNoticeTimer } from '../state.js'

export function matchSettings(setting, term) {
  return String(setting.Key + ' ' + setting.Value).toLowerCase().includes(term)
}

export const loadSettings = () => loadSection('settings', '/admin/settings', renderSetting, matchSettings)

export function renderSetting(setting) {
  const row = el('tr')
  const value = setting.Value === '[redacted]' ? t('settings.redacted') : setting.Value
  row.append(cell(setting.Key), cell(value, 'setting-value'), settingsActions(setting))
  return row
}

export function settingsActions(setting) {
  const td = el('td')
  const actions = el('div', 'actions-cell')
  if (setting.Key === 'admin_password_hash' || setting.Key === 'admin_jwt_secret') {
    td.append(badge(t('common.locked'), 'status-muted'))
    return td
  }
  if (setting.Key === 'ui_language') {
    td.append(el('span', 'note mono', '-'))
    return td
  }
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
    const { form, actions, save } = drawerForm('common.save')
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
  const status = $('currency-status')
  status.textContent = t(key)
  status.hidden = false
  status.classList.toggle('error', isError)
  if (statusNoticeTimer) clearTimeout(statusNoticeTimer)
  setStatusNoticeTimer(setTimeout(() => {
    status.hidden = true
  }, 4000))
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
  const status = $('currency-sync-status')
  status.textContent = t(key, params)
  status.hidden = false
  status.classList.toggle('error', isError)
  if (statusNoticeTimer) clearTimeout(statusNoticeTimer)
  setStatusNoticeTimer(setTimeout(() => {
    status.hidden = true
  }, 4000))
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
