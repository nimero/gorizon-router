import { t } from '../i18n.js'
import { $, el, cell, badge, formatDecimal } from '../utils.js'
import { api } from '../api.js'
import { loadSection, openDrawer, closeDrawer, requestCloseDrawer, drawerForm, setDrawerGuard, formField, makeInput, makeCheckbox, makeSelect, smallButton, actionMenu, makeButton, showApiNotice, showApiDrawerError, showDrawerError, copyToClipboard, showNotice, apiErrorText, rememberDrawerFocus, usageBar, flashLabel } from '../ui.js'

export function matchClientKeys(key, term) {
  const parts = [key.Name, key.KeyPrefix, key.ResetPeriod]
  parts.push(...(key.AllowedModels || []))
  return parts.join(' ').toLowerCase().includes(term)
}

export const loadClientKeys = () => loadSection('client-keys', '/admin/client-keys', renderClientKey, matchClientKeys)

export function renderClientKey(key) {
  const row = el('tr')
  if (!key.Active) row.classList.add('row-muted')
  row.append(
    clientCell(key),
    limitsCell(key),
    budgetCell(key),
    cell(key.BudgetLimit ? resetLabel(key.ResetPeriod) : '-'),
    modelsCell(key.AllowedModels || []),
    flagsCell(key),
    clientKeyActions(key),
  )
  return row
}

export function clientKeyActions(key) {
  const td = el('td')
  td.append(actionMenu([
    { label: t('common.edit'), action: () => openClientKeyDrawer(key) },
    {
      label: t(key.Active ? 'common.disable' : 'common.enable'),
      confirmLabel: key.Active ? t('common.confirmDisable') : null,
      danger: key.Active,
      action: () => toggleClientKey(key),
    },
    {
      label: t('clientKeys.reissue'),
      confirmLabel: t('common.confirmReplace'),
      action: () => reissueClientKey(key),
    },
    {
      label: t('common.delete'),
      confirmLabel: t('common.confirmDelete'),
      danger: true,
      action: async () => {
        const result = await api('/admin/client-keys/' + key.ID, { method: 'DELETE' })
        if (!result.ok) {
          showApiNotice('client-keys', result)
          return
        }
        showNotice('client-keys', 'common.deleted', false)
        loadClientKeys()
      },
    },
  ]))
  return td
}

export async function toggleClientKey(key) {
  const result = await api('/admin/client-keys/' + key.ID, {
    method: 'PATCH',
    body: JSON.stringify({ active: !key.Active }),
  })
  if (!result.ok) {
    showApiNotice('client-keys', result)
    return
  }
  showNotice('client-keys', key.Active ? 'clientKeys.revoked' : 'clientKeys.activated', false)
  loadClientKeys()
}

export async function reissueClientKey(key) {
  const result = await api('/admin/client-keys/' + key.ID + '/reissue', { method: 'POST' })
  if (!result.ok) {
    showApiNotice('client-keys', result)
    return
  }
  showNotice('client-keys', 'clientKeys.reissued', false)
  showIssuedKey(result.data.key)
}

export let modelPickerSeq = 0

export async function loadModelCatalog() {
  const [providersResult, combosResult, settingsResult] = await Promise.all([
    api('/admin/providers'), api('/admin/combos'), api('/admin/settings'),
  ])
  if (!providersResult.ok) return { ok: false, result: providersResult }
  if (!combosResult.ok) return { ok: false, result: combosResult }
  const entries = new Map()
  const add = (name, provider) => {
    name = String(name || '').trim()
    if (!name) return
    if (!entries.has(name)) entries.set(name, { name, providers: new Set() })
    if (provider) entries.get(name).providers.add(provider)
  }
  if (settingsResult.ok) {
    for (const setting of settingsResult.data.data || []) {
      if (setting.Key !== 'custom_routes') continue
      try {
        const parsed = JSON.parse(setting.Value || '{}')
        const routes = Array.isArray(parsed) ? parsed : parsed.routes || []
        for (const route of routes) {
          if (route && route.prefix) add('custom:' + route.prefix, t('clientKeys.providerCustom'))
        }
      } catch {
        // A corrupt custom_routes value simply contributes no choices.
      }
    }
  }
  for (const provider of providersResult.data.data || []) {
    for (const model of provider.Models || []) {
      if (!model.Enabled) continue
      add(model.Alias || model.ModelID, provider.Name)
    }
  }
  for (const combo of combosResult.data.data || []) {
    add(combo.Name, t('clientKeys.providerCombo'))
  }
  const list = [...entries.values()]
    .map((entry) => ({
      name: entry.name,
      provider: entry.providers.size ? [...entry.providers].join(', ') : '',
    }))
    .sort((a, b) => a.name.localeCompare(b.name))
  return { ok: true, entries: list }
}

export function makeModelPicker(selectedModels) {
  const selected = new Set(selectedModels || [])
  const field = el('div', 'form-field wide model-picker')
  field.dataset.select = ''
  field.append(el('label', '', t('clientKeys.allowedModels')))

  const toggle = makeButton('', { className: 'model-picker-toggle' })
  toggle.setAttribute('aria-expanded', 'false')
  const summary = el('span', 'model-picker-summary')
  const mark = el('span', 'model-picker-mark mono', '[+]')
  toggle.append(summary, mark)

  const panel = el('div', 'model-picker-panel')
  panel.hidden = true
  const panelID = 'model-picker-' + (++modelPickerSeq)
  panel.id = panelID
  toggle.setAttribute('aria-controls', panelID)

  const search = makeInput('search', '')
  search.className = 'model-picker-search'
  search.placeholder = t('clientKeys.modelsSearch')
  search.setAttribute('aria-label', t('clientKeys.modelsSearch'))
  const list = el('div', 'model-picker-list')
  const foot = el('div', 'model-picker-foot')
  const clear = smallButton(t('clientKeys.modelsClear'), () => {
    selected.clear()
    for (const box of list.querySelectorAll('input[type="checkbox"]')) box.checked = false
    updateSummary()
  })
  const done = smallButton(t('common.done'), () => setOpen(false))
  foot.append(clear, done)
  panel.append(search, list, foot)
  field.append(toggle, panel)

  let catalog = []
  let loading = true

  function updateSummary() {
    summary.textContent = selected.size
      ? t('clientKeys.pickerSelected', { count: selected.size })
      : t('clientKeys.pickerAll')
    clear.disabled = selected.size === 0
    field.value = Array.from(selected).sort().join(',')
  }

  function renderList() {
    list.textContent = ''
    if (loading) {
      list.append(el('p', 'model-picker-empty', t('clientKeys.modelsLoading')))
      return
    }
    const query = search.value.trim().toLocaleLowerCase()
    const entries = catalog.slice()
    for (const name of selected) {
      if (!entries.some((entry) => entry.name === name)) entries.unshift({ name, provider: '' })
    }
    const filtered = entries.filter((entry) =>
      !query ||
      entry.name.toLocaleLowerCase().includes(query) ||
      entry.provider.toLocaleLowerCase().includes(query))
    if (!filtered.length) {
      list.append(el('p', 'model-picker-empty', query ? t('clientKeys.modelsNoMatch') : t('clientKeys.modelsEmpty')))
      return
    }
    for (const entry of filtered) {
      const option = el('label', 'model-picker-option')
      const box = el('input')
      box.type = 'checkbox'
      box.value = entry.name
      box.checked = selected.has(entry.name)
      box.dataset.dirtyIgnore = ''
      box.addEventListener('change', () => {
        if (box.checked) selected.add(entry.name)
        else selected.delete(entry.name)
        updateSummary()
      })
      option.append(box)
      if (entry.provider) option.append(el('span', 'model-picker-provider', entry.provider + ' / '))
      option.append(el('span', 'model-picker-name', entry.name))
      list.append(option)
    }
  }

  function setOpen(open) {
    panel.hidden = !open
    toggle.setAttribute('aria-expanded', String(open))
    mark.textContent = open ? '[-]' : '[+]'
    if (open) {
      renderList()
      search.focus()
    }
  }

  function loadCatalog() {
    loading = true
    renderList()
    loadModelCatalog().then((result) => {
      loading = false
      if (!result.ok) {
        list.textContent = ''
        list.append(el('p', 'model-picker-empty', apiErrorText(result.result, 'common.failed')))
        list.append(smallButton(t('common.retry'), loadCatalog))
        return
      }
      catalog = result.entries
      renderList()
    })
  }

  toggle.addEventListener('click', () => setOpen(panel.hidden))
  search.addEventListener('input', renderList)
  search.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return
    event.stopPropagation()
    setOpen(false)
    toggle.focus()
  })
  updateSummary()
  loadCatalog()

  field.selected = selected
  return field
}

export function openClientKeyDrawer(key) {
  const editing = !!key
  openDrawer(t(editing ? 'clientKeys.editTitle' : 'clientKeys.createTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const name = makeInput('text', key ? key.Name : '')
    const picker = makeModelPicker(key ? (key.AllowedModels || []) : [])
    const rpm = makeInput('number', key ? key.RPMLimit : '0')
    const rpd = makeInput('number', key ? key.RPDLimit : '0')
    const ips = makeInput('text', key ? (key.AllowedIPs || []).join(', ') : '')
    ips.placeholder = '203.0.113.7, 10.0.0.0/8'
    const tpm = makeInput('number', key ? key.TPMLimit : '0')
    const budget = makeInput('number', key ? key.BudgetLimit : '0')
    budget.step = '0.01'
    const reset = makeSelect([
      { value: 'never', label: t('reset.never') },
      { value: 'daily', label: t('reset.daily') },
      { value: 'monthly', label: t('reset.monthly') },
    ], key ? key.ResetPeriod : 'never')
    const expires = makeInput('date', key ? localDay(key.ExpiresAt) : '')
    const cache = makeCheckbox(t('clientKeys.cache'), key ? key.CacheEnabled : false)
    const active = makeCheckbox(t('clientKeys.active'), key ? key.Active : true)
    form.append(
      formField(t('clientKeys.name'), name),
      picker,
      formField(t('clientKeys.rpm'), rpm),
      formField(t('clientKeys.rpd'), rpd),
      formField(t('clientKeys.allowedIps'), ips),
      formField(t('clientKeys.tpm'), tpm),
      formField(t('clientKeys.budgetField'), budget),
      formField(t('clientKeys.resetPeriod'), reset),
      formField(t('clientKeys.expires'), expires, { hint: t('clientKeys.expiresHint') }),
      cache,
      active,
    )
    body.append(form)
    body.append(actions)

    save.addEventListener('click', async () => {
      save.disabled = true
      const payload = {
        name: name.value.trim(),
        allowed_models: Array.from(picker.selected),
        allowed_ips: ips.value.split(',').map((value) => value.trim()).filter(Boolean),
        rpm_limit: Number(rpm.value) || 0,
        rpd_limit: Number(rpd.value) || 0,
        tpm_limit: Number(tpm.value) || 0,
        budget_limit: Number(budget.value) || 0,
        reset_period: reset.value,
        cache_enabled: cache.input.checked,
        active: active.input.checked,
        // The key works through the whole chosen day in the operator's time zone.
        expires_at: expires.value ? Math.floor(new Date(expires.value + 'T23:59:59').getTime() / 1000) : 0,
      }
      const result = await api('/admin/client-keys' + (editing ? '/' + key.ID : ''), {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(payload),
      })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      if (editing) {
        closeDrawer()
        showNotice('client-keys', 'clientKeys.saved', false)
        loadClientKeys()
        return
      }
      showIssuedKey(result.data.key)
    })
  })
}

export function showIssuedKey(rawKey) {
  loadClientKeys()
  rememberDrawerFocus()
  $('drawer-title').textContent = t('clientKeys.issuedTitle')
  $('drawer').hidden = false
  $('drawer-scrim').hidden = false
  $('drawer').setAttribute('aria-hidden', 'false')
  const body = $('drawer-body')
  body.textContent = ''
  const panel = el('div', 'key-issued')
  panel.append(el('p', 'note mono', t('clientKeys.issuedHint')), el('code', '', rawKey))
  const actions = el('div', 'form-actions')
  const copy = makeButton(t('clientKeys.copy'), { variant: 'accent' })
  copy.type = 'button'
  let copied = false
  copy.addEventListener('click', async () => {
    if (await copyToClipboard(rawKey)) {
      copied = true
      flashLabel(copy, 'clientKeys.copied')
      return
    }
    showDrawerError(t('clientKeys.copyFailed'))
  })
  const done = makeButton(t('common.done'))
  done.type = 'button'
  done.addEventListener('click', requestCloseDrawer)
  actions.append(copy, done)
  panel.append(actions)
  body.append(panel)
  setDrawerGuard(() => !copied, 'clientKeys.closeWarning')
  copy.focus()
}

export function clientCell(key) {
  const td = el('td', 'client-cell')
  td.append(el('span', 'client-name', key.Name), el('span', 'note mono', key.KeyPrefix))
  return td
}

export function limitsCell(key) {
  const td = el('td', 'limits-cell')
  td.append(
    el('span', 'mono', t('clientKeys.rpmShort') + ' ' + (key.RPMLimit || t('common.unlimited'))),
    el('span', 'mono', t('clientKeys.rpdShort') + ' ' + (key.RPDLimit || t('common.unlimited'))),
    el('span', 'mono', t('clientKeys.tpmShort') + ' ' + (key.TPMLimit || t('common.unlimited'))),
  )
  return td
}

export function flagsCell(key) {
  const td = el('td')
  const label = (key.Active ? t('status.clientActive') : t('status.clientDisabled')) +
    (key.CacheEnabled ? ' · ' + t('status.cacheOn') : '')
  td.append(badge(label, key.Active ? 'status-ok' : 'status-muted'))
  if (key.ExpiresAt) {
    const expired = key.ExpiresAt * 1000 <= Date.now()
    const text = expired ? t('clientKeys.expired') : t('clientKeys.until', { date: localDay(key.ExpiresAt) })
    td.append(el('span', expired ? 'note mono key-expired' : 'note mono key-until', text))
  }
  return td
}

function localDay(unix) {
  if (!unix) return ''
  const date = new Date(unix * 1000)
  const two = (value) => String(value).padStart(2, '0')
  return date.getFullYear() + '-' + two(date.getMonth() + 1) + '-' + two(date.getDate())
}

export function resetLabel(period) {
  const key = 'reset.' + period
  const label = t(key)
  return label === key ? String(period || '').toUpperCase() : label
}

export function budgetCell(key) {
  const td = el('td')
  if (!key.BudgetLimit) {
    td.append(el('span', 'note mono', t('common.unlimited')))
    return td
  }
  const { bar, percent } = usageBar(key.BudgetUsed, key.BudgetLimit, t('clientKeys.budgetAria', { name: key.Name }))
  const box = el('div', 'budget')
  box.append(el('span', 'budget-label mono', t('clientKeys.budgetLabel', {
    used: formatDecimal(key.BudgetUsed, 2),
    limit: formatDecimal(key.BudgetLimit, 2),
    percent,
  })))
  box.append(bar)
  td.append(box)
  return td
}

export function modelsCell(models) {
  const td = el('td', 'models-cell')
  if (!models.length) {
    td.append(el('span', 'note mono', t('clientKeys.allModels')))
    return td
  }
  if (models.length <= 2) {
    td.textContent = models.join(', ')
    return td
  }
  td.textContent = t('clientKeys.modelsCount', { count: models.length })
  td.title = models.join(', ')
  return td
}

function fillEndpoints() {
  const origin = window.location.origin
  $('endpoint-openai').textContent = origin + '/v1'
  $('endpoint-anthropic').textContent = origin
  document.querySelectorAll('[data-copy]').forEach((button) => {
    button.addEventListener('click', async () => {
      if (await copyToClipboard($(button.dataset.copy).textContent)) {
        flashLabel(button, 'clientKeys.copied')
        return
      }
      showNotice('client-keys', 'clientKeys.endpointCopyFailed', true)
    })
  })
}

fillEndpoints()
