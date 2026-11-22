import { t } from '../i18n.js'
import { $, el, cell, badge } from '../utils.js'
import { api } from '../api.js'
import { loadSection, openDrawer, closeDrawer, formField, makeInput, showApiNotice, showApiDrawerError, showDrawerError, actionMenu, showNotice } from '../ui.js'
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
      },
    },
  ]))
  td.append(actions)
  return td
}

export function openSettingDrawer(setting) {
  const editing = !!setting
  const masked = editing && setting.Value === '[redacted]'
  openDrawer(t(editing ? 'settings.editTitle' : 'settings.createTitle'), (body) => {
    const form = el('div', 'form-grid')
    const key = makeInput('text', setting ? setting.Key : '')
    key.disabled = editing
    const value = el('textarea')
    value.value = setting && !masked ? setting.Value : ''
    if (masked) value.placeholder = t('settings.redactedPlaceholder')
    form.append(formField(t('settings.key'), key, true), formField(t('settings.value'), value, true))
    body.append(form)
    const actions = el('div', 'form-actions')
    const save = el('button', 'btn accent', t(editing ? 'common.save' : 'common.create'))
    save.type = 'button'
    const cancel = el('button', 'btn', t('common.cancel'))
    cancel.type = 'button'
    cancel.addEventListener('click', closeDrawer)
    actions.append(save, cancel)
    body.append(actions)
    save.addEventListener('click', async () => {
      if (masked && value.value === '') {
        closeDrawer()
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
    })
  })
}

export function openPasswordDrawer() {
  openDrawer(t('settings.passwordTitle'), (body) => {
    const form = el('div', 'form-grid')
    const current = makeInput('password', '')
    const password = makeInput('password', '')
    const confirm = makeInput('password', '')
    form.append(
      formField(t('settings.currentPassword'), current, true),
      formField(t('settings.newPassword'), password, true),
      formField(t('settings.confirmPassword'), confirm, true),
    )
    body.append(form)
    const actions = el('div', 'form-actions')
    const save = el('button', 'btn accent', t('common.save'))
    save.type = 'button'
    const cancel = el('button', 'btn', t('common.cancel'))
    cancel.type = 'button'
    cancel.addEventListener('click', closeDrawer)
    actions.append(save, cancel)
    body.append(actions)
    save.addEventListener('click', async () => {
      if (password.value.length < 8) {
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
  loadCurrencyPanel()
  window.dispatchEvent(new CustomEvent('gorizon:refresh-status'))
}
