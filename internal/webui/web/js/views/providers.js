import { t } from '../i18n.js'
import { el, cell, badge, chip, formatDateTime, formatDecimal, remaining, grid } from '../utils.js'
import { api } from '../api.js'
import { adminProviders, setAdminProviders, sectionData, sectionMatchers, sectionRenderers } from '../state.js'
import { setSectionState, renderStoredSection, makeInput, makeSelect, smallButton, actionMenu, showApiNotice, showDrawerError, keyStatus, cellNode, showNotice, twoStepButton } from '../ui.js'
import { adminPools, setAdminPools, rotationOptions, poolOptions, modalityIcons, modelModalities, setReloadProviders } from './providers-shared.js'
import { openModelDrawer, openProviderDrawer } from './providers-modal.js'

export let adminProxies = []

export function flattenProxies() {
  const flat = []
  for (const pool of adminPools) {
    for (const proxy of pool.Proxies || []) {
      flat.push({ ...proxy, poolID: pool.ID, poolName: pool.Name })
    }
  }
  return flat
}

export function matchProviders(provider, term) {
  const parts = [provider.Name, provider.Type, provider.BaseURL, provider.KeyRotation, provider.AuthScheme]
  for (const key of provider.Keys || []) parts.push(key.Name, key.KeyHint)
  for (const model of provider.Models || []) parts.push(model.ModelID, model.Alias)
  return parts.join(' ').toLowerCase().includes(term)
}

export async function loadProviders() {
  setSectionState('providers', 'loading')
  const [providersResult, poolsResult] = await Promise.all([
    api('/admin/providers'),
    api('/admin/proxies'),
  ])
  if (!providersResult.ok) {
    if (!providersResult.unauthorized) setSectionState('providers', 'error')
    return
  }
  setAdminProviders(providersResult.data.data || [])
  if (poolsResult.ok) {
    setAdminPools(poolsResult.data.data || [])
    adminProxies = flattenProxies()
  }
  sectionData.providers = adminProviders
  sectionRenderers.providers = renderProvider
  sectionMatchers.providers = matchProviders
  renderStoredSection('providers')
}

export function proxyOptions() {
  const options = [{ value: 0, label: t('providers.stickyNone') }]
  for (const proxy of adminProxies) {
    options.push({ value: proxy.ID, label: proxy.poolName + ' // ' + proxy.URL })
  }
  return options
}

export async function patchProvider(provider, patch) {
  const result = await api('/admin/providers/' + provider.ID, {
    method: 'PATCH',
    body: JSON.stringify(patch),
  })
  if (!result.ok) {
    showApiNotice('providers', result)
  }
  loadProviders()
}

export function renderProvider(provider) {
  const card = el('article', 'panel')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  const title = el('h2', 'provider-name')
  title.append(el('span', '', provider.Name))

  const enabled = el('button', 'toggle ' + (provider.Enabled ? 'on' : ''), t(provider.Enabled ? 'status.enabled' : 'status.off'))
  enabled.type = 'button'
  enabled.setAttribute('aria-pressed', String(provider.Enabled))
  enabled.addEventListener('click', () => patchProvider(provider, { enabled: !provider.Enabled }))
  title.append(enabled)

  const lock = el('button', 'toggle ' + (provider.KillSwitch ? 'danger' : ''), t(provider.KillSwitch ? 'providers.killSwitch' : 'providers.killSwitchOff'))
  lock.type = 'button'
  lock.setAttribute('aria-pressed', String(provider.KillSwitch))
  let lockArmed = false
  let lockTimer = null
  const resetLock = () => {
    lockArmed = false
    if (lockTimer) clearTimeout(lockTimer)
    lockTimer = null
    lock.textContent = t(provider.KillSwitch ? 'providers.killSwitch' : 'providers.killSwitchOff')
    lock.classList.toggle('danger', provider.KillSwitch)
  }
  lock.addEventListener('click', () => {
    if (!provider.KillSwitch && !provider.ProxyPoolID) {
      openProviderDrawer(provider)
      showDrawerError(t('providers.killSwitchNeedsPool'))
      return
    }
    if (!lockArmed) {
      lockArmed = true
      lock.textContent = t(provider.KillSwitch ? 'providers.killSwitchResumeConfirm' : 'providers.killSwitchConfirm')
      lock.classList.add('danger')
      lockTimer = setTimeout(resetLock, 4000)
      return
    }
    resetLock()
    patchProvider(provider, { kill_switch: !provider.KillSwitch })
  })
  title.append(lock)
  if (provider.BreakerState && provider.BreakerState !== 'closed') {
    const label = provider.BreakerState === 'open'
      ? t('providers.breakerOpen', { value: provider.BreakerRetryAfter + 's' })
      : t('providers.breakerProbing')
    title.append(badge(label, provider.BreakerState === 'open' ? 'danger' : 'warn'))
  }
  titleBlock.append(title, el('p', 'note mono', provider.Type + ' // ' + provider.BaseURL))

  const chips = el('div', 'chips mono')
  const rotationWrap = el('label', 'chip', t('providers.rotationLabel') + ' ')
  const rotation = makeSelect(rotationOptions(), provider.KeyRotation, { label: t('providers.rotationLabel') })
  rotation.addEventListener('change', () => patchProvider(provider, { key_rotation: rotation.value }))
  rotationWrap.append(rotation)
  chips.append(rotationWrap)

  const poolWrap = el('label', 'chip', t('providers.proxyPool') + ' ')
  const pool = makeSelect(poolOptions(provider.ProxyPoolID), provider.ProxyPoolID || 0, { label: t('providers.proxyPool') })
  pool.addEventListener('change', () => patchProvider(provider, { proxy_pool_id: Number(pool.value) }))
  poolWrap.append(pool)
  chips.append(poolWrap)
  chips.append(chip(t('providers.models', { value: provider.ModelCount })))
  if (provider.BreakerState && provider.BreakerState !== 'closed') {
    chips.append(smallButton(t('providers.breakerReset'), async () => {
      const result = await api('/admin/providers/' + provider.ID + '/breaker/reset', { method: 'POST' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      loadProviders()
    }))
  }
  chips.append(actionMenu([
    {
      label: t('providers.addKey'),
      action: () => {
        const body = card.querySelector('.provider-keys tbody')
        if (body) openInlineKeyEditor(provider, body)
      },
    },
    { label: t('common.edit'), action: () => openProviderDrawer(provider) },
  ]))
  head.append(titleBlock, chips)
  card.append(head)

  card.append(renderProviderKeys(provider.Keys || [], provider))
  card.append(renderModels(provider))
  return card
}

export function renderProviderKeys(keys, provider) {
  const wrap = el('div', 'table-wrap provider-keys')
  const table = grid([
    t('providers.key'), t('providers.hint'), t('providers.weight'), t('common.status'),
    t('providers.cooldown'), t('providers.stickyProxy'), t('providers.lastUsed'), t('common.actions'),
  ])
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
      keyActionsCell(key, provider),
    )
    body.append(row)
  }
  if (!keys.length) {
    const row = el('tr')
    const td = cell(t('providers.noKeys'))
    td.colSpan = 8
    td.className = 'note'
    row.append(td)
    body.append(row)
  }
  table.append(body)
  wrap.append(table)
  return wrap
}

export function keyActionsCell(key, provider) {
  const td = el('td')
  const path = '/admin/providers/' + provider.ID + '/keys/' + key.ID
  const items = []
  if (key.Status === 'cooldown' || key.Status === 'exhausted') {
    items.push({
      label: t('common.resetShort'),
      action: async () => {
        const result = await api(path + '/reset', { method: 'POST' })
        if (!result.ok) {
          showApiNotice('providers', result)
          return
        }
        loadProviders()
      },
    })
  }
  items.push({
    label: t(key.Status === 'disabled' ? 'providers.activate' : 'providers.pause'),
    action: () => patchKeyActive(provider.ID, key.ID, key.Status === 'disabled'),
  })
  items.push({
    label: t('common.edit'),
    action: () => openInlineKeyEdit(td.closest('tr'), provider, key),
  })
  items.push({
    label: t('providers.quotaAction'),
    action: () => toggleQuotaEditor(td.closest('tr'), provider, key),
  })
  items.push({
    label: t('common.delete'),
    confirmLabel: t('common.confirmDelete'),
    danger: true,
    action: async () => {
      const result = await api(path, { method: 'DELETE' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      loadProviders()
    },
  })
  td.append(actionMenu(items))
  return td
}

export async function patchKeyActive(providerID, keyID, active) {
  const result = await api('/admin/providers/' + providerID + '/keys/' + keyID, {
    method: 'PATCH',
    body: JSON.stringify({ active }),
  })
  if (!result.ok) {
    showApiNotice('providers', result)
    return
  }
  loadProviders()
}

let inlineFieldSeq = 0

export function inlineField(label, control) {
  const field = el('div', 'field')
  const caption = el('label', '', label)
  if (!control.id) control.id = 'inline-field-' + (++inlineFieldSeq)
  if (control.matches('[data-select]')) {
    caption.id = control.id + '-label'
    control.setAttribute('aria-labelledby', caption.id)
  } else {
    caption.htmlFor = control.id
  }
  field.append(caption, control)
  return field
}

export function openInlineKeyEditor(provider, tbody) {
  const existing = tbody.querySelector('.key-add-editor')
  if (existing) {
    const input = existing.querySelector('input')
    if (input) input.focus()
    return
  }
  const row = el('tr', 'inline-editor key-add-editor')
  const td = el('td')
  td.colSpan = 8
  const form = el('div', 'inline-form')
  const name = makeInput('text', '', t('providers.keyName'))
  const secret = makeInput('password', '', t('providers.keySecret'))
  const weight = makeInput('number', '1', '1')
  weight.min = '1'
  const sticky = makeSelect(proxyOptions(), 0)
  const quota = makeInput('number', '', '0')
  quota.min = '0'
  const actions = el('div', 'actions')
  const cancel = smallButton(t('common.cancel'), () => row.remove())
  const save = smallButton(t('common.save'), async () => {
    save.disabled = true
    const result = await api('/admin/providers/' + provider.ID + '/keys', {
      method: 'POST',
      body: JSON.stringify({
        name: name.value.trim(),
        api_key: secret.value.trim(),
        weight: Number(weight.value) || 1,
        sticky_proxy_id: Number(sticky.value) || null,
        quota_requests: Number(quota.value) || 0,
        quota_window_seconds: Number(quota.value) > 0 ? 5 * 3600 : 0,
      }),
    })
    if (!result.ok) {
      showApiNotice('providers', result)
      save.disabled = false
      return
    }
    showNotice('providers', 'providers.keyCreated', false)
    loadProviders()
  })
  actions.append(save, cancel)
  form.append(
    inlineField(t('providers.keyName'), name),
    inlineField(t('providers.keySecret'), secret),
    inlineField(t('providers.keyWeight'), weight),
    inlineField(t('providers.keySticky'), sticky),
    inlineField(t('providers.keyQuota'), quota),
    actions,
  )
  td.append(form)
  row.append(td)
  tbody.append(row)
  name.focus()
}

export function openInlineKeyEdit(tr, provider, key) {
  const tbody = tr.parentElement
  tbody.querySelectorAll('.inline-editor').forEach((node) => node.remove())
  const row = el('tr', 'inline-editor key-edit-editor')
  const td = el('td')
  td.colSpan = 8
  const form = el('div', 'inline-form')
  const name = makeInput('text', key.Name)
  const secret = makeInput('password', '')
  secret.placeholder = t('providers.keySecretKeep')
  const weight = makeInput('number', key.Weight, '1')
  weight.min = '1'
  const sticky = makeSelect(proxyOptions(), key.StickyProxyID || 0)
  const requests = makeInput('number', key.QuotaRequests || '', '0')
  requests.min = '0'
  const tokens = makeInput('number', key.QuotaTokens || '', '0')
  tokens.min = '0'
  const hours = makeInput('number', key.QuotaWindow ? Math.round(key.QuotaWindow / 3600) : 5, '5')
  hours.min = '1'
  const actions = el('div', 'actions')
  const cancel = smallButton(t('common.cancel'), () => row.remove())
  const save = smallButton(t('common.save'), async () => {
    save.disabled = true
    const result = await api('/admin/providers/' + provider.ID + '/keys/' + key.ID, {
      method: 'PUT',
      body: JSON.stringify({
        name: name.value.trim(),
        api_key: secret.value.trim(),
        weight: Number(weight.value) || 1,
        sticky_proxy_id: Number(sticky.value) || null,
        quota_requests: Number(requests.value) || 0,
        quota_tokens: Number(tokens.value) || 0,
        quota_window_seconds: (Number(requests.value) || Number(tokens.value)) ? (Number(hours.value) || 5) * 3600 : 0,
      }),
    })
    if (!result.ok) {
      showApiNotice('providers', result)
      save.disabled = false
      return
    }
    showNotice('providers', 'providers.keyCreated', false)
    loadProviders()
  })
  actions.append(save, cancel)
  form.append(
    inlineField(t('providers.keyName'), name),
    inlineField(t('providers.keySecret'), secret),
    inlineField(t('providers.keyWeight'), weight),
    inlineField(t('providers.keySticky'), sticky),
    inlineField(t('providers.keyQuota'), requests),
    inlineField(t('quotas.tokens'), tokens),
    inlineField(t('common.hours'), hours),
    actions,
  )
  td.append(form)
  row.append(td)
  tr.after(row)
  name.focus()
}

export function toggleQuotaEditor(tr, provider, key) {
  if (!tr) return
  const tbody = tr.parentElement
  const existing = tbody.querySelector('.quota-editor')
  if (existing) existing.remove()
  if (existing && existing.dataset.keyID === String(key.ID)) return

  const row = el('tr', 'inline-editor quota-editor')
  row.dataset.keyID = String(key.ID)
  const td = el('td')
  td.colSpan = 8
  const form = el('div', 'inline-form')
  const requests = makeInput('number', key.QuotaRequests || '', '0')
  requests.min = '0'
  const tokens = makeInput('number', key.QuotaTokens || '', '0')
  tokens.min = '0'
  const hours = makeInput('number', key.QuotaWindow ? Math.round(key.QuotaWindow / 3600) : 5, '5')
  hours.min = '1'
  const actions = el('div', 'actions')
  const cancel = smallButton(t('common.cancel'), () => row.remove())
  const save = smallButton(t('common.save'), async () => {
    save.disabled = true
    const result = await api('/admin/providers/' + provider.ID + '/keys/' + key.ID + '/quota', {
      method: 'PUT',
      body: JSON.stringify({
        requests: Number(requests.value) || 0,
        tokens: Number(tokens.value) || 0,
        window_seconds: (Number(requests.value) || Number(tokens.value)) ? (Number(hours.value) || 5) * 3600 : 0,
      }),
    })
    if (!result.ok) {
      showApiNotice('providers', result)
      save.disabled = false
      return
    }
    loadProviders()
  })
  actions.append(save, cancel)
  form.append(
    inlineField(t('quotas.requests'), requests),
    inlineField(t('quotas.tokens'), tokens),
    inlineField(t('common.hours'), hours),
    actions,
  )
  td.append(form)
  row.append(td)
  tr.after(row)
  requests.focus()
}

export function renderModels(provider) {
  const details = el('details', 'models-toggle')
  details.append(el('summary', '', t('providers.modelsCount', { count: (provider.Models || []).length })))
  const head = el('div', 'model-head')
  const actions = el('div', 'chips mono')
  actions.append(
    smallButton(t('providers.addModel'), () => openModelDrawer(provider, null)),
    smallButton(t('providers.syncModels'), async () => {
      const result = await api('/admin/providers/' + provider.ID + '/models/sync', { method: 'POST' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      showNotice('providers', 'providers.syncDone', false, {
        added: result.data.added,
        total: result.data.total,
      })
      loadProviders()
    }),
    twoStepButton('providers.fullSync', 'providers.fullSyncConfirm', async () => {
      const result = await api('/admin/providers/' + provider.ID + '/models/sync?full=1', { method: 'POST' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      showNotice('providers', 'providers.fullSyncDone', false, {
        added: result.data.added,
        updated: result.data.updated,
        total: result.data.total,
      })
      loadProviders()
    }, 'danger'),
    (() => {
      const scope = makeSelect([
        { value: 'sync', label: t('providers.resetScopeSync') },
        { value: 'all', label: t('providers.resetScopeAll') },
      ], 'all', { label: t('providers.resetScope') })
      const counts = el('span', 'chip', t('providers.modelSources', {
        sync: provider.SyncModelCount || 0,
        manual: provider.ManualModelCount || 0,
      }))
      const wrap = el('label', 'chip', t('providers.resetScope') + ' ')
      wrap.append(scope)
      const button = twoStepButton('providers.resetCurrency', 'providers.resetCurrencyConfirm', async () => {
        const result = await api('/admin/providers/' + provider.ID + '/models/reset-currency', {
          method: 'POST',
          body: JSON.stringify({ scope: scope.value }),
        })
        if (!result.ok) {
          showApiNotice('providers', result)
          return
        }
        showNotice('providers', 'providers.currencyResetDone', false, { updated: result.data.updated })
        loadProviders()
      }, 'danger')
      const group = el('span', 'chips')
      group.append(counts, wrap, button)
      return group
    })(),
  )
  head.append(actions)
  details.append(head)

  const models = provider.Models || []
  if (!models.length) {
    details.append(el('p', 'empty', t('providers.noModels')))
    return details
  }
  const wrap = el('div', 'table-wrap')
  const table = grid([
    t('models.model'), t('models.alias'), t('models.modality'),
    t('models.input'), t('models.output'), t('models.currency'), t('models.context'), t('models.state'), t('common.actions'),
  ])
  table.classList.add('compact')
  const body = el('tbody')
  for (const model of models) {
    const row = el('tr', 'model-row')
    const state = badge(t(model.Enabled ? 'status.enabled' : 'status.off'), model.Enabled ? 'status-ok' : 'status-muted')
    const effectiveCurrency = model.EffectiveCurrency || model.Currency || '-'
    const currencyLabel = effectiveCurrency + (model.Currency ? ' *' : '')
    const currencyCell = cell(currencyLabel)
    if (model.Currency) currencyCell.title = t('providers.currencyExplicit')
    const actionsCellNode = el('td')
    actionsCellNode.append(actionMenu([
      { label: t('common.edit'), action: () => openModelDrawer(provider, model) },
      {
        label: t('providers.deleteModel'),
        confirmLabel: t('providers.deleteModelConfirm'),
        danger: true,
        action: async () => {
          const result = await api('/admin/providers/' + provider.ID + '/models/' + model.ID, { method: 'DELETE' })
          if (!result.ok) {
            showApiNotice('providers', result)
            return
          }
          loadProviders()
        },
      },
    ]))
    row.append(
      cell(model.ModelID),
      cell(model.Alias || '-'),
      cellNode(modalityIcons(modelModalities(model))),
      cell(formatDecimal(model.InputPrice, 2) + ' ' + effectiveCurrency),
      cell(formatDecimal(model.OutputPrice, 2) + ' ' + effectiveCurrency),
      currencyCell,
      cell(model.ContextLength || '-'),
      cellNode(state),
      actionsCellNode,
    )
    body.append(row)
  }
  table.append(body)
  wrap.append(table)
  details.append(wrap)
  return details
}

setReloadProviders(loadProviders)
