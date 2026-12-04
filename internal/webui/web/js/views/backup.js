import { t } from '../i18n.js'
import { el } from '../utils.js'
import { api } from '../api.js'
import { openDrawer, closeDrawer, requestCloseDrawer, formField, makeInput, makeButton, showApiDrawerError, showDrawerError, showNotice } from '../ui.js'

// Downloads are files, so they bypass api(), which parses the answer.
async function download(path, password, fallbackName) {
  let response
  try {
    response = await fetch(path, {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password }),
    })
  } catch {
    return { ok: false, network: true }
  }
  if (response.status === 401) {
    window.dispatchEvent(new CustomEvent('gorizon:unauthorized'))
    return { ok: false, unauthorized: true }
  }
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    return { ok: false, status: response.status, error: payload && payload.error }
  }
  const name = /filename="([^"]+)"/.exec(response.headers.get('Content-Disposition') || '')
  const link = el('a')
  link.href = URL.createObjectURL(await response.blob())
  link.download = name ? name[1] : fallbackName
  link.click()
  URL.revokeObjectURL(link.href)
  return { ok: true }
}

function passwordInput() {
  const input = makeInput('password', '')
  input.autocomplete = 'current-password'
  return input
}

// passwordDrawer is one screen: a hint, fields, the action and CANCEL.
function passwordDrawer(title, hint, fields, label, run) {
  openDrawer(t(title), (body) => {
    const form = el('div', 'form-grid')
    form.append(...fields)
    const submit = makeButton(t(label), { variant: 'accent', onClick: run })
    form.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && event.target.matches('input') && !submit.disabled) submit.click()
    })
    const actions = el('div', 'form-actions')
    actions.append(submit, makeButton(t('common.cancel'), { onClick: requestCloseDrawer }))
    body.append(el('p', 'note', t(hint)), form, actions)
  })
}

function openDownloadDrawer(title, hint, path, fallbackName, done) {
  const password = passwordInput()
  passwordDrawer(title, hint, [formField(t('settings.currentPassword'), password, true)], 'backup.download', async () => {
    const result = await download(path, password.value, fallbackName)
    if (!result.ok) {
      showApiDrawerError(result)
      return
    }
    closeDrawer()
    showNotice('settings', done, false)
  })
}

export function openBackupDrawer() {
  openDownloadDrawer('backup.title', 'backup.hint', '/admin/backup', 'gorizon.db', 'backup.done')
}

export function openExportDrawer() {
  openDownloadDrawer('transfer.exportTitle', 'transfer.exportHint', '/admin/export', 'gorizon-config.json', 'transfer.exported')
}

export function openImportDrawer() {
  const file = makeInput('file', '')
  file.accept = '.json,application/json'
  const filePassword = passwordInput()
  filePassword.autocomplete = 'off'
  const password = passwordInput()
  const fields = [
    formField(t('transfer.file'), file, true),
    formField(t('transfer.filePassword'), filePassword, true),
    formField(t('settings.currentPassword'), password, true),
  ]
  passwordDrawer('transfer.importTitle', 'transfer.importHint', fields, 'transfer.import', async () => {
    let content
    try {
      content = JSON.parse(await file.files[0].text())
    } catch {
      showDrawerError(t('serverErrors.invalid_import_file'))
      return
    }
    const result = await api('/admin/import', {
      method: 'POST',
      body: JSON.stringify({ password: password.value, file_password: filePassword.value, file: content }),
    })
    if (!result.ok) {
      showApiDrawerError(result)
      return
    }
    closeDrawer()
    showNotice('settings', 'transfer.imported', false, {
      providers: result.data.providers,
      keys: result.data.client_keys,
    })
    window.dispatchEvent(new CustomEvent('gorizon:refresh-status'))
  })
}
