import { t } from '../i18n.js'
import { el, cell, badge, formatClock, formatDateTime, formatDecimal, formatDuration, remaining } from '../utils.js'
import { api } from '../api.js'
import { adminProviders, setAdminProviders, sectionData, sectionMatchers, sectionRenderers } from '../state.js'
import { refreshSection, showSectionLoadError, renderStoredSection, makeInput, makeSelect, smallButton, actionMenu, toggleSwitch, statusBadge, statusPill, dataTable, formatMs, showApiNotice, showDrawerError, showApiDrawerError, closeDrawer, formField, drawerForm, openDrawer, keyStatus, cellNode, showNotice } from '../ui.js'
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

function matchProviderOwn(provider, term) {
  const parts = [provider.Name, provider.Type, provider.BaseURL, provider.KeyRotation, provider.AuthScheme]
  for (const key of provider.Keys || []) parts.push(key.Name, key.KeyHint)
  return parts.join(' ').toLowerCase().includes(term)
}

function matchModel(model, term) {
  return [model.ModelID, model.Alias].join(' ').toLowerCase().includes(term)
}

export function matchProviders(provider, term) {
  return matchProviderOwn(provider, term) || (provider.Models || []).some((model) => matchModel(model, term))
}

export const loadProviders = () => refreshSection('providers', fetchProviders)

async function fetchProviders() {
  const [providersResult, poolsResult] = await Promise.all([
    api('/admin/providers'),
    api('/admin/proxies'),
  ])
  if (!providersResult.ok) {
    if (!providersResult.unauthorized) showSectionLoadError('providers')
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

export function renderProvider(provider, term) {
  const card = el('article', provider.Enabled ? 'panel provider-card' : 'panel provider-card provider-off')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  const title = el('h2', 'provider-name')
  title.append(el('span', '', provider.Name))
  title.append(toggleSwitch(provider.Enabled, (on) => patchProvider(provider, { enabled: on })))
  if (provider.KillSwitch) title.append(statusPill('bad', t('providers.killSwitch')))
  if (provider.BreakerState && provider.BreakerState !== 'closed') {
    const why = provider.BreakerReason
      ? ' \u00b7 ' + t('providers.breakerWhy', {
        reason: t('providers.reason.' + provider.BreakerReason),
        count: provider.BreakerFailures,
        window: provider.BreakerWindow,
      })
      : ''
    const label = provider.BreakerState === 'open'
      ? t('providers.breakerOpen', { value: formatDuration(provider.BreakerRetryAfter) }) + why
      : t('providers.breakerProbing') + why
    title.append(statusPill(provider.BreakerState === 'open' ? 'bad' : 'warn', label))
  }
  titleBlock.append(title, providerMeta(provider))

  const tools = el('div', 'chips mono')
  if (provider.BreakerState && provider.BreakerState !== 'closed') {
    tools.append(smallButton(t('providers.breakerReset'), async () => {
      const result = await api('/admin/providers/' + provider.ID + '/breaker/reset', { method: 'POST' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      loadProviders()
    }))
  }
  tools.append(actionMenu([
    { label: t('common.edit'), action: () => openProviderDrawer(provider) },
    { label: t('providers.addKey'), action: () => openProviderKeyDrawer(provider, null) },
    killSwitchItem(provider),
  ]))
  head.append(titleBlock, tools)
  card.append(head)

  card.append(renderProviderKeys(provider.Keys || [], provider))
  const modelTerm = term && !matchProviderOwn(provider, term) ? term : ''
  card.append(renderModels(provider, modelTerm))
  return card
}

function providerMeta(provider) {
  const rotation = rotationOptions().find((option) => option.value === provider.KeyRotation)
  const pool = poolOptions(provider.ProxyPoolID).find((option) => Number(option.value) === Number(provider.ProxyPoolID || 0))
  const meta = el('p', 'note mono provider-meta')
  meta.append(
    el('span', '', provider.Type),
    el('span', '', provider.BaseURL),
    el('span', '', t('providers.rotationLabel') + ': ' + (rotation ? rotation.label : provider.KeyRotation)),
    el('span', '', t('providers.proxyPool') + ': ' + (pool ? pool.label : '-')),
  )
  return meta
}

function killSwitchItem(provider) {
  return {
    label: t(provider.KillSwitch ? 'providers.killSwitchDisable' : 'providers.killSwitchEnable'),
    confirmLabel: t(provider.KillSwitch ? 'providers.killSwitchResumeConfirm' : 'providers.killSwitchConfirm'),
    action: () => {
      if (!provider.KillSwitch && !provider.ProxyPoolID) {
        openProviderDrawer(provider)
        showDrawerError(t('providers.killSwitchNeedsPool'))
        return
      }
      return patchProvider(provider, { kill_switch: !provider.KillSwitch })
    },
  }
}

const keyColumns = ['key-name', 'key-hint', 'key-weight', 'key-status', 'key-used', 'key-actions']

export function renderProviderKeys(keys, provider) {
  const wrap = el('div', 'table-wrap provider-keys')
  const table = dataTable([
    t('providers.key'), t('providers.hint'), t('providers.weight'), t('common.status'),
    t('providers.lastUsed'), '',
  ])
  table.classList.add('compact', 'fixed-cols')
  const columns = el('colgroup')
  for (const name of keyColumns) columns.append(el('col', name))
  table.prepend(columns)
  const body = el('tbody')
  for (const key of keys) {
    const row = el('tr')
    const nameCell = el('td')
    nameCell.append(el('span', 'key-label', key.Name))
    if (key.StickyProxyID) nameCell.append(el('span', 'note key-sub', t('providers.stickyProxy') + ': ' + stickyLabel(key.StickyProxyID)))
    const statusCell = el('td')
    statusCell.append(keyStatus(key.Status))
    const outcome = keyOutcome(key)
    if (key.Status === 'cooldown') {
      statusCell.append(el('span', 'note key-sub', [outcome, remaining(key.CooldownUntil)].filter(Boolean).join(' \u00b7 ')))
    } else if (outcome && !/^2/.test(key.LastResult)) {
      statusCell.append(el('span', 'note key-sub', outcome + ' ' + formatClock(key.LastResultAt)))
    }
    row.append(
      nameCell,
      cell(key.KeyHint),
      cell(key.Weight),
      statusCell,
      cell(formatDateTime(key.LastUsedAt)),
      keyActionsCell(key, provider),
    )
    body.append(row)
  }
  if (!keys.length) {
    const row = el('tr')
    const td = cell(t('providers.noKeys'))
    td.colSpan = keyColumns.length
    td.className = 'note'
    row.append(td)
    body.append(row)
  }
  table.append(body)
  wrap.append(table)
  return wrap
}

function keyOutcome(key) {
  const result = key.LastResult
  if (!result) return ''
  return /^\d+$/.test(result) ? 'HTTP ' + result : t('providers.reason.' + result)
}

function stickyLabel(id) {
  const proxy = adminProxies.find((item) => item.ID === id)
  return proxy ? proxy.poolName + ' #' + id : '#' + id
}

export function keyActionsCell(key, provider) {
  const td = el('td', 'cell-actions')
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
    label: t('common.edit'),
    action: () => openProviderKeyDrawer(provider, key),
  })
  items.push({
    label: t(key.Status === 'disabled' ? 'common.enable' : 'common.disable'),
    action: () => patchKeyActive(provider.ID, key.ID, key.Status === 'disabled'),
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
      showNotice('providers', 'common.deleted', false)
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

export function openProviderKeyDrawer(provider, key) {
  const editing = !!key
  openDrawer(t(editing ? 'providers.keyEditTitle' : 'providers.keyAddTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const name = makeInput('text', key ? key.Name : '')
    const secret = makeInput('password', '')
    secret.placeholder = editing ? t('providers.keySecretKeep') : t('providers.keySecret')
    const weight = makeInput('number', key ? key.Weight : '1', '1')
    weight.min = '1'
    const sticky = makeSelect(proxyOptions(), key ? (key.StickyProxyID || 0) : 0)
    const requests = makeInput('number', key && key.QuotaRequests ? key.QuotaRequests : '', '0')
    requests.min = '0'
    const tokens = makeInput('number', key && key.QuotaTokens ? key.QuotaTokens : '', '0')
    tokens.min = '0'
    const hours = makeInput('number', key && key.QuotaWindow ? Math.round(key.QuotaWindow / 3600) : '5', '5')
    hours.min = '1'
    form.append(
      formField(t('providers.keyName'), name),
      formField(t('providers.keySecret'), secret, { hint: editing ? t('providers.keySecretKeep') : '' }),
      formField(t('providers.keyWeight'), weight),
      formField(t('providers.keySticky'), sticky),
      formField(t('quotas.requests'), requests),
      formField(t('quotas.tokens'), tokens),
      formField(t('providers.keyQuotaWindow'), hours),
    )
    body.append(form, actions)
    name.focus()
    save.addEventListener('click', async () => {
      const apiKey = secret.value.trim()
      if (!editing && !apiKey) {
        showDrawerError(t('providers.keySecret'))
        return
      }
      save.disabled = true
      const quotaRequests = Number(requests.value) || 0
      const quotaTokens = Number(tokens.value) || 0
      const payload = {
        name: name.value.trim(),
        api_key: apiKey,
        weight: Number(weight.value) || 1,
        sticky_proxy_id: Number(sticky.value) || null,
        quota_requests: quotaRequests,
        quota_tokens: quotaTokens,
        quota_window_seconds: quotaRequests || quotaTokens ? (Number(hours.value) || 5) * 3600 : 0,
      }
      const result = editing
        ? await api('/admin/providers/' + provider.ID + '/keys/' + key.ID, { method: 'PUT', body: JSON.stringify(payload) })
        : await api('/admin/providers/' + provider.ID + '/keys', { method: 'POST', body: JSON.stringify(payload) })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      closeDrawer()
      showNotice('providers', editing ? 'providers.keySaved' : 'providers.keyCreated', false)
      loadProviders()
    })
  })
}
function resetCurrencyItem(provider) {
  return {
    label: t('providers.resetCurrencyAll'),
    confirmLabel: t('common.confirmOverwrite'),
    action: async () => {
      const result = await api('/admin/providers/' + provider.ID + '/models/reset-currency', {
        method: 'POST',
        body: JSON.stringify({ scope: 'all' }),
      })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      showNotice('providers', 'providers.currencyResetDone', false, { updated: result.data.updated })
      loadProviders()
    },
  }
}

function deleteModelsItem(provider, scope, labelKey) {
  return {
    label: t(labelKey),
    confirmLabel: t('common.confirmDelete'),
    danger: true,
    action: async () => {
      const result = await api('/admin/providers/' + provider.ID + '/models?scope=' + scope, { method: 'DELETE' })
      if (!result.ok) {
        showApiNotice('providers', result)
        return
      }
      showNotice('providers', 'providers.modelsDeleted', false, { deleted: result.data.deleted })
      loadProviders()
    },
  }
}

function missingNames(missing) {
  const shown = missing.slice(0, 3).join(', ')
  return missing.length > 3 ? shown + '...' : shown
}

function modalityKinds(names) {
  const kinds = []
  for (const name of names || []) {
    const kind = name.includes('/') ? (name.startsWith('application/') ? name.split('/')[1] : name.split('/')[0]) : name
    if (!kinds.includes(kind)) kinds.push(kind)
  }
  return kinds.length > 4 ? kinds.slice(0, 4).join(', ') + ' +' + (kinds.length - 4) : kinds.join(', ')
}

function modelIO(model) {
  const io = model.UpstreamIO || {}
  if (!io.in?.length && !io.out?.length) return ''
  return modalityKinds(io.in) + ' \u2192 ' + modalityKinds(io.out)
}

function modelNameCell(model) {
  const node = el('td')
  node.append(el('span', '', model.ModelID))
  if (model.UpstreamMissing) node.append(el('span', 'model-flag', t('providers.modelMissing')))
  const io = modelIO(model)
  if (io) node.append(el('small', 'model-io', io))
  return node
}

export function renderModels(provider, term) {
  const details = el('details', 'models-toggle fold')
  const allModels = provider.Models || []
  if (term) {
    details.open = true
    details.append(el('summary', '', t('providers.modelsFound', {
      found: allModels.filter((model) => matchModel(model, term)).length,
      count: allModels.length,
    })))
  } else {
    details.dataset.keep = 'models-' + provider.ID
    details.append(el('summary', '', t('providers.modelsCount', { count: allModels.length })))
  }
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
      const missing = result.data.missing || []
      showNotice('providers', missing.length ? 'providers.syncDoneMissing' : 'providers.syncDone', false, {
        added: result.data.added,
        total: result.data.total,
        missing: missing.length,
        names: missingNames(missing),
      })
      loadProviders()
    }),
    el('span', 'note model-sources', t('providers.modelSources', {
      sync: provider.SyncModelCount || 0,
      manual: provider.ManualModelCount || 0,
    })),
    actionMenu([
      {
        label: t('providers.fullSync'),
        confirmLabel: t('common.confirmOverwrite'),
        action: async () => {
          const result = await api('/admin/providers/' + provider.ID + '/models/sync?full=1', { method: 'POST' })
          if (!result.ok) {
            showApiNotice('providers', result)
            return
          }
          const missing = result.data.missing || []
          showNotice('providers', missing.length ? 'providers.fullSyncDoneMissing' : 'providers.fullSyncDone', false, {
            added: result.data.added,
            updated: result.data.updated,
            total: result.data.total,
            missing: missing.length,
            names: missingNames(missing),
          })
          loadProviders()
        },
      },
      resetCurrencyItem(provider),
      ...(allModels.some((model) => model.UpstreamMissing)
        ? [deleteModelsItem(provider, 'missing', 'providers.deleteMissing')]
        : []),
      ...(allModels.length ? [deleteModelsItem(provider, 'all', 'providers.deleteAllModels')] : []),
    ]),
  )
  head.append(actions)
  details.append(head)

  const models = term ? allModels.filter((model) => matchModel(model, term)) : allModels
  if (!models.length) {
    details.append(el('p', 'empty', t('providers.noModels')))
    return details
  }
  const wrap = el('div', 'table-wrap')
  const table = dataTable([
    t('models.model'), t('models.alias'), t('models.modality'),
    t('models.input'), t('models.output'), t('models.currency'), t('models.context'), t('models.state'), t('common.actions'),
  ])
  table.classList.add('compact')
  const body = el('tbody')
  for (const model of models) {
    const row = el('tr', 'model-row')
    const state = statusBadge(model.Enabled ? 'ok' : 'muted', model.Enabled ? 'status.enabled' : 'status.off')
    const effectiveCurrency = model.EffectiveCurrency || model.Currency || '-'
    const currencyLabel = effectiveCurrency + (model.Currency ? ' *' : '')
    const currencyCell = cell(currencyLabel)
    if (model.Currency) currencyCell.title = t('providers.currencyExplicit')
    const actionsCellNode = el('td')
    actionsCellNode.append(actionMenu([
      { label: t('common.edit'), action: () => openModelDrawer(provider, model) },
      ...(model.Enabled && provider.Enabled && modelModalities(model).includes('chat')
        ? [{ label: t('providers.checkModel'), action: () => checkModel(provider, model) }]
        : []),
      {
        label: t('providers.deleteModel'),
        confirmLabel: t('common.confirmDelete'),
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
      modelNameCell(model),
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

// checkModel spends a real request, so it runs only on an explicit click.
async function checkModel(provider, model) {
  showNotice('providers', 'providers.checking', false, { model: model.ModelID })
  const result = await api('/admin/providers/' + provider.ID + '/models/' + model.ID + '/check', { method: 'POST' })
  if (!result.ok) {
    showApiNotice('providers', result)
    return
  }
  const answer = result.data
  const vars = { model: model.ModelID, status: answer.status, ms: answer.duration_ms, key: answer.key || '-', detail: answer.detail }
  showNotice('providers', answer.ok ? 'providers.checkPassed' : 'providers.checkFailed', !answer.ok, vars)
}

setReloadProviders(loadProviders)
