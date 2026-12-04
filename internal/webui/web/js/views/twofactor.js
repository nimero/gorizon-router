import { t } from '../i18n.js'
import { $, el } from '../utils.js'
import { api } from '../api.js'
import { openDrawer, closeDrawer, requestCloseDrawer, setDrawerGuard, formField, makeInput, makeButton, copyToClipboard, flashLabel, showApiDrawerError, showDrawerError, showNotice } from '../ui.js'

let enabled = false

export async function loadTwoFactorPanel() {
  const toggle = $('totp-toggle')
  const status = $('totp-status')
  if (!status.textContent) status.textContent = t('twofa.loading')
  const result = await api('/admin/2fa')
  if (!result.ok) {
    toggle.hidden = true
    if (result.unauthorized) return
    status.textContent = t('twofa.loadFailed')
    status.classList.add('error')
    return
  }
  enabled = result.data.enabled
  status.textContent = t(enabled ? 'twofa.on' : 'twofa.off', { count: result.data.recovery_left })
  status.classList.remove('error')
  toggle.textContent = t(enabled ? 'twofa.disable' : 'twofa.enable')
  toggle.hidden = false
}

export function toggleTwoFactor() {
  if (enabled) openDisableDrawer()
  else openEnableDrawer()
}

function passwordInput() {
  const input = makeInput('password', '')
  input.autocomplete = 'current-password'
  return input
}

function codeInput() {
  const input = makeInput('text', '')
  input.autocomplete = 'one-time-code'
  input.spellcheck = false
  return input
}

// One drawer screen: fields, the primary action and CANCEL; Enter submits.
function step(body, nodes, label, variant, run) {
  const form = el('div', 'form-grid')
  const actions = el('div', 'form-actions')
  const submit = makeButton(t(label), { variant, onClick: run })
  actions.append(submit, makeButton(t('common.cancel'), { onClick: requestCloseDrawer }))
  form.append(...nodes)
  form.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' && event.target.matches('input') && !submit.disabled) submit.click()
  })
  body.append(form, actions)
}

function openEnableDrawer() {
  openDrawer(t('twofa.enableTitle'), (body) => {
    const password = passwordInput()
    step(body, [formField(t('settings.currentPassword'), password, true)], 'twofa.continue', 'accent', async () => {
      const result = await api('/admin/2fa/setup', { method: 'POST', body: JSON.stringify({ password: password.value }) })
      if (!result.ok) {
        showApiDrawerError(result)
        return
      }
      showSecretStep(body, result.data)
    })
  })
}

function showSecretStep(body, setup) {
  if ($('drawer').hidden) return
  body.textContent = ''
  const qr = el('img', 'totp-qr')
  qr.src = setup.qr
  qr.alt = t('twofa.qrAlt')
  qr.width = 232
  qr.height = 232
  const secret = el('code', 'totp-secret mono', setup.secret.match(/.{1,4}/g).join(' '))
  const copy = makeButton(t('common.copy'), {
    className: 'totp-copy',
    onClick: async () => {
      if (await copyToClipboard(setup.secret)) flashLabel(copy, 'common.copied')
      else showDrawerError(t('twofa.copyFailed'))
    },
  })
  const code = codeInput()
  code.inputMode = 'numeric'
  body.append(el('p', 'note', t('twofa.scan')), qr, el('p', 'note', t('twofa.manual')), secret, copy)
  step(body, [formField(t('auth.code'), code, true)], 'twofa.enable', 'accent', async () => {
    const result = await api('/admin/2fa/enable', { method: 'POST', body: JSON.stringify({ code: code.value.replace(/\s/g, '') }) })
    if (!result.ok) {
      showApiDrawerError(result)
      return
    }
    showRecoveryCodes(result.data.recovery_codes)
  })
  setDrawerGuard(null)
  // Focusing the code field would open the phone keyboard over the QR image.
  copy.focus({ preventScroll: true })
}

// The codes are shown once: open the drawer even if it was closed mid-request.
function showRecoveryCodes(codes) {
  loadTwoFactorPanel()
  let copied = false
  const list = el('ul', 'recovery-codes mono')
  list.append(...codes.map((code) => el('li', '', code)))
  const copy = makeButton(t('common.copy'), {
    variant: 'accent',
    onClick: async () => {
      if (await copyToClipboard(codes.join('\n'))) {
        copied = true
        flashLabel(copy, 'common.copied')
        return
      }
      showDrawerError(t('twofa.copyFailed'))
    },
  })
  const actions = el('div', 'form-actions')
  actions.append(copy, makeButton(t('common.done'), { onClick: requestCloseDrawer }))
  openDrawer(t('twofa.recoveryTitle'), (body) => {
    body.append(el('p', 'note', t('twofa.recoveryHint')), list, actions)
  })
  setDrawerGuard(() => !copied, 'twofa.closeWarning')
  copy.focus()
}

function openDisableDrawer() {
  openDrawer(t('twofa.disableTitle'), (body) => {
    const password = passwordInput()
    const code = codeInput()
    const fields = [
      formField(t('settings.currentPassword'), password, true),
      formField(t('twofa.codeOrRecovery'), code, true),
    ]
    step(body, fields, 'twofa.disable', 'danger', async () => {
      const result = await api('/admin/2fa/disable', {
        method: 'POST',
        body: JSON.stringify({ password: password.value, code: code.value.trim() }),
      })
      if (!result.ok) {
        showApiDrawerError(result)
        return
      }
      closeDrawer()
      showNotice('settings', 'twofa.disabled', false)
      loadTwoFactorPanel()
    })
  })
}
