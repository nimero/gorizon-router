import { lang, setLang, clearSectionData } from './state.js'
import { t } from './i18n.js'
import { $, formatNumber, formatDecimal, formatDuration, formatMegabytes } from './utils.js'
import { api } from './api.js'
import { startStream, stopStream, setStreamState, streamLive } from './ws.js'
import { requestCloseDrawer, closeDrawer, makeSelect, refreshSelectLabels, renderStoredSection, statusLine } from './ui.js'
import { loadQuotas, renderOverviewLive, showOverviewPane } from './views/overview.js'
import { loadHistory, seedLiveRows, showLogsView, syncJournalLive, toggleJournalLive } from './views/logs.js'
import { loadProviders } from './views/providers.js'
import { loadCompatPresets } from './views/providers-shared.js'
import { loadBalanceProbePresets } from './views/providers-shared.js'
import { openProviderDrawer } from './views/providers-modal.js'
import { loadCombos, openComboDrawer } from './views/combos.js'
import { loadClientKeys, openClientKeyDrawer } from './views/keys.js'
import { loadProxies, openProxyPoolDrawer } from './views/proxies.js'
import { loadUsage } from './views/usage.js'
import { openBackupDrawer, openExportDrawer, openImportDrawer } from './views/backup.js'
import { loadTwoFactorPanel, toggleTwoFactor } from './views/twofactor.js'
import { loadSettings, loadCachePanel, loadFailoverPanel, saveFailover, loadCurrencyPanel, loadCurrencySource, saveCurrency, saveCurrencySource, syncCurrencyNow, toggleCurrencySyncMapping, openSettingDrawer, openPasswordDrawer } from './views/settings.js'

export const login = $('login')

export const setup = $('setup')

export const app = $('app')

export let statusTimer = null

export let liveSeedTimer = null

export let currentSection = 'overview'

export let loginErrorKey = 'auth.invalid'

export let languageStatusKey = ''

export let languageStatusError = false

export const root = document.documentElement

let staticSelectSeq = 0

upgradeAllSelects()

export const savedMode = localStorage.getItem('gorizon-theme')
if (savedMode === 'light' || savedMode === 'dark') root.dataset.mode = savedMode
$('theme').addEventListener('click', () => {
  root.dataset.mode = root.dataset.mode === 'dark' ? 'light' : 'dark'
  localStorage.setItem('gorizon-theme', root.dataset.mode)
  updateThemeLabel()
})
$('setup-theme').addEventListener('click', () => {
  root.dataset.mode = root.dataset.mode === 'dark' ? 'light' : 'dark'
  localStorage.setItem('gorizon-theme', root.dataset.mode)
  updateThemeLabel()
})

export function applyLanguage(next, options) {
  if (next !== 'en' && next !== 'ru') return
  setLang(next)
  localStorage.setItem('gorizon-lang', lang)
  document.documentElement.lang = lang
  document.title = t('app.title')
  document.querySelectorAll('[data-i18n]').forEach((element) => {
    element.textContent = t(element.dataset.i18n)
  })
  document.querySelectorAll('[data-i18n-placeholder]').forEach((element) => {
    element.placeholder = t(element.dataset.i18nPlaceholder)
  })
  document.querySelectorAll('[data-i18n-aria-label]').forEach((element) => {
    element.setAttribute('aria-label', t(element.dataset.i18nAriaLabel))
  })
  updateLanguageButtons()
  updateDynamicLabels()
  refreshSelectLabels()
  if (!options || options.rerender !== false) rerenderCurrentSection()
}

export function updateLanguageButtons() {
  document.querySelectorAll('[data-lang]').forEach((button) => {
    const active = button.dataset.lang === lang
    button.classList.toggle('accent', active)
    button.setAttribute('aria-pressed', String(active))
  })
}

export function updateThemeLabel() {
  const label = root.dataset.mode === 'dark' ? t('top.light') : t('top.dark')
  $('theme').textContent = label
  const setupTheme = $('setup-theme')
  if (setupTheme) setupTheme.textContent = label
}

export function updateDynamicLabels() {
  updateThemeLabel()
  setStreamState(streamLive)
  syncJournalLive()
  if (!$('login-error').hidden) showLoginError(loginErrorKey)
  if (!$('language-status').hidden && languageStatusKey) {
    $('language-status').textContent = t(languageStatusKey)
    $('language-status').classList.toggle('error', languageStatusError)
  }
}

export function rerenderCurrentSection() {
  if (currentSection === 'overview') {
    refreshStatus()
    loadQuotas()
    renderOverviewLive()
    return
  }
  if (currentSection === 'logs') {
    if (!$('history-view').hidden) loadHistory()
    if (!$('usage-view').hidden) loadUsage()
    return
  }
  const loader = loaders[currentSection]
  if (loader) loader()
}

export function showLogin() {
  login.hidden = false
  closeDrawer()
  resetCodeStep()
  setup.hidden = true
  app.hidden = true
  stopStream()
  clearSectionData()
  if (statusTimer) {
    clearInterval(statusTimer)
    statusTimer = null
  }
  if (liveSeedTimer) {
    clearInterval(liveSeedTimer)
    liveSeedTimer = null
  }
}

export function showSetup() {
  login.hidden = true
  app.hidden = true
  setup.hidden = false
  stopStream()
  const token = new URLSearchParams(window.location.search).get('token')
  if (token) $('setup-token').value = token
  $('setup-password').focus()
}

function showSetupError(key) {
  const node = $('setup-error')
  node.textContent = t(key)
  node.hidden = false
}

export function showApp() {
  login.hidden = true
  setup.hidden = true
  app.hidden = false
  markSidebarOverflow()
  startStream()
  loadCompatPresets()
  loadBalanceProbePresets()
  if (!statusTimer) statusTimer = setInterval(refreshStatus, 5000)
  if (!liveSeedTimer) {
    liveSeedTimer = setInterval(() => {
      if (currentSection === 'overview') seedLiveRows()
    }, 5000)
  }
}

export async function refreshStatus() {
  const result = await api('/admin/status')
  const line = $('overview-status')
  if (!result.ok) {
    line.classList.remove('line-ok', 'line-warn', 'line-bad', 'line-muted')
    line.classList.add('line-bad')
    if (!result.unauthorized) $('overview-error').hidden = false
    return
  }
  $('overview-error').hidden = true
  const status = result.data
  showApp()

  const total = status.proxies_total || 0
  const alive = status.proxies_alive || 0
  const proxies = alive + '/' + total
  $('foot-proxies').textContent = proxies
  $('foot-currency').textContent = status.currency || '-'

  line.classList.remove('line-ok', 'line-warn', 'line-bad', 'line-muted')
  if (total === 0) line.classList.add('line-muted')
  else if (alive === total) line.classList.add('line-ok')
  else if (alive === 0) line.classList.add('line-bad')
  else line.classList.add('line-warn')

  line.textContent = t('overview.statusLine', {
    requests: formatNumber(status.requests_24h || 0),
    rpm: formatNumber(status.rpm || 0),
    cost: formatDecimal(status.cost_24h || 0, 2) + ' / ' + formatDecimal(status.saved_cost_24h || 0, 2),
    hit: Math.round((status.cache_hit_rate || 0) * 100),
    ttft: formatNumber(Math.round(status.avg_ttft_ms || 0)),
    keys: status.active_client_keys || 0,
    proxies,
  })
  if (status.currencies_without_rate && status.currencies_without_rate.length) {
    line.textContent += ' // ' + t('overview.noRate', { value: status.currencies_without_rate.join(', ') })
  }
  if (status.currency_stale) {
    line.textContent += ' // ' + t('overview.currencyStale')
  }

  const memoryLabel = status.memory_resident ? 'footer.memory' : 'footer.memoryGo'
  $('foot-memory-label').dataset.i18n = memoryLabel
  $('foot-memory-label').textContent = t(memoryLabel)
  $('foot-rss').textContent = formatMegabytes(status.rss_bytes)
  $('foot-cache').textContent = formatMegabytes(status.cache_bytes) + ' / ' + formatNumber(status.cache_entries || 0)
  $('foot-goroutines').textContent = status.goroutines || 0
  $('foot-uptime').textContent = formatDuration(status.uptime_seconds)
  $('foot-version').textContent = status.version || '-'
  $('brand-version').textContent = status.version || '-'
}

export async function bootstrap() {
  const result = await api('/admin/session')
  if (!result.ok) {
    showLogin()
    return
  }
  if (result.data.setup_required) {
    showSetup()
    return
  }
  if (result.data.authenticated) {
    if (result.data.language === 'en' || result.data.language === 'ru') {
      applyLanguage(result.data.language, { rerender: false })
    }
    showApp()
    refreshStatus()
    loadQuotas()
    loadCurrencyPanel()
    loadCurrencySource()
    loadFailoverPanel()
    loadCachePanel()
    return
  }
  showLogin()
  if (!result.data.login_enabled) {
    showLoginError('auth.disabled')
  }
}

function resetCodeStep() {
  $('totp-field').hidden = true
  $('totp-code').required = false
  $('totp-code').value = ''
}

function askForCode() {
  $('totp-field').hidden = false
  $('totp-code').required = true
  $('totp-code').value = ''
  $('totp-code').focus()
}

async function errorCodeOf(response) {
  try {
    const payload = await response.json()
    return (payload.error && payload.error.code) || ''
  } catch {
    // A failed response without a JSON body is told apart by its status only.
    return ''
  }
}

export function showLoginError(key) {
  loginErrorKey = key
  $('login-error').textContent = t(key)
  $('login-error').hidden = false
}

export function loginErrorKeyFor(status) {
  if (status === 429) return 'auth.tooMany'
  if (status === 503) return 'auth.disabled'
  if (status >= 500) return 'auth.requestFailed'
  return 'auth.invalid'
}

export function showLanguageStatus(key, isError) {
  languageStatusKey = key
  languageStatusError = isError
  statusLine('language-status', key, { tone: isError ? 'bad' : 'ok' })
}

export async function chooseLanguage(next) {
  if (next !== 'en' && next !== 'ru') return
  applyLanguage(next)
  const result = await api('/admin/settings/ui_language', {
    method: 'PUT',
    body: JSON.stringify({ value: next }),
  })
  if (!result.ok) {
    if (!result.unauthorized) showLanguageStatus('settings.languageError', true)
    return
  }
  showLanguageStatus('', false)
}

$('tab-history').addEventListener('click', () => showLogsView('history'))
$('tab-usage').addEventListener('click', () => showLogsView('usage'))
$('usage-days').addEventListener('change', loadUsage)
$('backup-open').addEventListener('click', openBackupDrawer)
$('export-open').addEventListener('click', openExportDrawer)
$('import-open').addEventListener('click', openImportDrawer)
$('quotas-refresh').addEventListener('click', loadQuotas)
$('overview-show-live').addEventListener('click', () => showOverviewPane('live'))
$('overview-show-quotas').addEventListener('click', () => showOverviewPane('quotas'))
$('overview-open-logs').addEventListener('click', () => document.querySelector('.nav[data-section="logs"]').click())
document.querySelectorAll('.filters-toggle').forEach((toggle) => {
  toggle.addEventListener('click', () => {
    const form = $(toggle.getAttribute('aria-controls'))
    const open = form.dataset.folded === 'true'
    form.dataset.folded = String(!open)
    toggle.setAttribute('aria-expanded', String(open))
  })
})

// On a phone the section list scrolls sideways; the fade marks that more
// sections wait past the right edge.
const sidebar = document.querySelector('.sidebar')
const markSidebarOverflow = () => {
  sidebar.classList.toggle('more-right', sidebar.scrollLeft + sidebar.clientWidth < sidebar.scrollWidth - 2)
}
sidebar.addEventListener('scroll', markSidebarOverflow, { passive: true })
window.addEventListener('resize', markSidebarOverflow)
markSidebarOverflow()

$('currency-save').addEventListener('click', saveCurrency)
$('failover-save').addEventListener('click', saveFailover)
$('currency-sync-save').addEventListener('click', saveCurrencySource)
$('currency-sync-now').addEventListener('click', syncCurrencyNow)
$('currency-sync-format').addEventListener('change', toggleCurrencySyncMapping)
$('journal-live').addEventListener('click', toggleJournalLive)
$('journal-new').addEventListener('click', loadHistory)
document.querySelectorAll('[data-lang]').forEach((button) => {
  button.addEventListener('click', () => chooseLanguage(button.dataset.lang))
})
$('history-filters').addEventListener('submit', (event) => {
  event.preventDefault()
  loadHistory()
})
$('history-reset').addEventListener('click', () => {
  setTimeout(loadHistory, 0)
})

;['providers', 'combos', 'client-keys', 'proxies', 'settings'].forEach((name) => {
  const input = $(name + '-search')
  if (input) input.addEventListener('input', () => renderStoredSection(name))
})
$('providers-create').addEventListener('click', () => openProviderDrawer(null))
$('combos-create').addEventListener('click', () => openComboDrawer(null))
$('client-keys-create').addEventListener('click', () => openClientKeyDrawer(null))
$('proxies-create').addEventListener('click', () => openProxyPoolDrawer(null))
$('settings-create').addEventListener('click', () => openSettingDrawer(null))
$('settings-password').addEventListener('click', openPasswordDrawer)
$('totp-toggle').addEventListener('click', toggleTwoFactor)

$('drawer-close').addEventListener('click', requestCloseDrawer)
$('drawer-scrim').addEventListener('click', requestCloseDrawer)
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') {
    requestCloseDrawer()
    return
  }
  if (event.key !== 'Tab' || $('drawer').hidden) return
  const focusable = Array.from($('drawer').querySelectorAll('button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [data-select]:not([aria-disabled="true"])'))
  if (!focusable.length) return
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault()
    last.focus()
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault()
    first.focus()
  }
})

$('setup-form').addEventListener('submit', async (event) => {
  event.preventDefault()
  $('setup-error').hidden = true
  const token = $('setup-token').value.trim()
  const password = $('setup-password').value
  const confirm = $('setup-confirm').value
  if (!token) {
    showSetupError('auth.setupTokenInvalid')
    return
  }
  if (password !== confirm) {
    showSetupError('auth.setupMismatch')
    return
  }
  const bytes = new TextEncoder().encode(password).length
  if (bytes < 8 || bytes > 72) {
    showSetupError('auth.setupWeak')
    return
  }
  let response
  try {
    response = await fetch('/admin/setup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ token, password }),
    })
  } catch {
    showSetupError('auth.requestFailed')
    return
  }
  if (response.status === 409) {
    showSetupError('auth.setupAlready')
    return
  }
  if (response.status === 401) {
    showSetupError('auth.setupTokenInvalid')
    return
  }
  if (response.status === 429) {
    showSetupError('auth.tooMany')
    return
  }
  if (!response.ok) {
    showSetupError('auth.setupWeak')
    return
  }
  history.replaceState({}, '', '/admin/')
  $('setup-password').value = ''
  $('setup-confirm').value = ''
  showApp()
  refreshStatus()
  loadQuotas()
  loadCurrencyPanel()
  loadCurrencySource()
  loadFailoverPanel()
  loadCachePanel()
})

$('login-form').addEventListener('submit', async (event) => {
  event.preventDefault()
  loginErrorKey = 'auth.invalid'
  $('login-error').hidden = true
  let response
  try {
    response = await fetch('/admin/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ password: $('password').value, code: $('totp-code').value.trim() }),
    })
  } catch {
    showLoginError('auth.requestFailed')
    return
  }
  if (!response.ok) {
    const code = await errorCodeOf(response)
    if (code === 'totp_required') {
      askForCode()
      return
    }
    if (code === 'invalid_totp') {
      askForCode()
      showLoginError('auth.invalidCode')
      return
    }
    if (code === 'invalid_password') resetCodeStep()
    showLoginError(loginErrorKeyFor(response.status))
    return
  }
  $('password').value = ''
  resetCodeStep()
  refreshStatus()
  loadQuotas()
  loadCurrencyPanel()
  loadCurrencySource()
  loadFailoverPanel()
  loadCachePanel()
})

$('logout').addEventListener('click', async () => {
  try {
    await api('/admin/logout', { method: 'POST' })
  } finally {
    showLogin()
  }
})

export const loaders = {
  providers: loadProviders,
  combos: loadCombos,
  'client-keys': loadClientKeys,
  proxies: loadProxies,
  settings: () => {
    loadTwoFactorPanel()
    loadSettings()
  },
}

document.querySelectorAll('.nav[data-section]').forEach((button) => {
  button.addEventListener('click', () => {
    currentSection = button.dataset.section
    document.querySelectorAll('.nav[data-section]').forEach((other) => {
      other.classList.toggle('active', other === button)
      if (other === button) other.setAttribute('aria-current', 'page')
      else other.removeAttribute('aria-current')
    })
    document.querySelectorAll('.section').forEach((section) => {
      section.hidden = section.id !== button.dataset.section
    })
    if (button.dataset.section === 'overview') {
      refreshStatus()
      loadQuotas()
      renderOverviewLive()
    }
    if (button.dataset.section === 'logs' && !$('history-view').hidden) loadHistory()
    if (button.dataset.section === 'settings') {
      loadCurrencyPanel()
      loadCurrencySource()
      loadFailoverPanel()
      loadCachePanel()
    }
    button.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    const loader = loaders[button.dataset.section]
    if (loader) loader()
  })
})

function upgradeSelect(native) {
  if (!native || native.tagName !== 'SELECT') return
  const options = [...native.options].map((option) => ({
    value: option.value,
    label: option.textContent,
    i18n: option.dataset.i18n || '',
  }))
  const control = makeSelect(options, native.value)
  if (native.id) control.id = native.id
  control.classList.add(...native.classList)
  if (native.dataset.i18nAriaLabel) control.dataset.i18nAriaLabel = native.dataset.i18nAriaLabel
  if (native.hasAttribute('aria-label')) control.setAttribute('aria-label', native.getAttribute('aria-label'))
  control.setAttribute('aria-disabled', String(native.disabled))
  const label = native.closest('label')
  const caption = label ? label.querySelector(':scope > span') : null
  if (caption) {
    if (!caption.id) caption.id = 'select-label-' + (++staticSelectSeq)
    control.setAttribute('aria-labelledby', caption.id)
    caption.addEventListener('click', () => control.focus())
  }
  native.replaceWith(control)
}

function upgradeAllSelects() {
  document.querySelectorAll('select').forEach(upgradeSelect)
}

window.addEventListener('gorizon:unauthorized', showLogin)
window.addEventListener('gorizon:refresh-status', () => {
  refreshStatus()
})

applyLanguage(lang, { rerender: false })
bootstrap()
