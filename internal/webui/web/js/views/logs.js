import { loadUsage } from './usage.js'
import { t } from '../i18n.js'
import { $, el, cell, badge, formatClock, formatDateTime, formatNumber, detailValue, nameWithID, tokenSummary, latencySummary, cost } from '../utils.js'
import { api } from '../api.js'
import { openDrawer, smallButton, statusCodeBadge, formatMs, formatMoney, cellNode } from '../ui.js'

export let liveSeeding = false

export let liveEvents = []

let journalLive = true

let journalPending = 0

let journalLoaded = false

let journalFiltered = false

export function syncJournalLive() {
  const button = $('journal-live')
  if (!button) return
  button.textContent = t(journalLive ? 'logs.liveOn' : 'logs.liveOff')
  button.classList.toggle('on', journalLive)
  button.setAttribute('aria-pressed', String(journalLive))
  const pending = $('journal-new')
  pending.hidden = journalPending === 0
  pending.textContent = t('logs.newRequests', { count: journalPending })
}

export function toggleJournalLive() {
  journalLive = !journalLive
  syncJournalLive()
  if (journalLive && journalPending) loadHistory()
}

export function sameLiveEvent(a, b) {
  if (a.ID && b.ID) return a.ID === b.ID
  const at = a.CreatedAt ? Math.floor(new Date(a.CreatedAt).getTime() / 1000) : 0
  const bt = b.CreatedAt ? Math.floor(new Date(b.CreatedAt).getTime() / 1000) : 0
  return (
    at === bt &&
    a.ClientKeyID === b.ClientKeyID &&
    a.ModelRequested === b.ModelRequested &&
    a.StatusCode === b.StatusCode &&
    a.DurationMs === b.DurationMs &&
    (a.RequestID || '') === (b.RequestID || '')
  )
}

export function addRow(entry) {
  if (liveEvents.some((existing) => sameLiveEvent(existing, entry))) return
  liveEvents.unshift(entry)
  if (liveEvents.length > 200) liveEvents.pop()
  announceLiveChange()
  addJournalRow(entry)
}

function addJournalRow(entry) {
  if (!journalLoaded || $('logs').hidden || $('history-view').hidden) return
  if (!journalLive || journalFiltered) {
    journalPending++
    syncJournalLive()
    return
  }
  const rows = $('history-rows')
  rows.insertBefore(renderRow(entry, true), rows.firstChild)
  const limit = Number($('filter-limit').value) || 200
  while (rows.children.length > limit) rows.lastChild.remove()
  $('history-table').hidden = false
  $('history-empty').hidden = true
}

export async function seedLiveRows() {
  if (liveSeeding) return
  liveSeeding = true
  try {
    const result = await api('/admin/logs?limit=50')
    if (!result.ok) return
    let changed = false
    for (const row of result.data.data || []) {
      const index = liveEvents.findIndex((existing) => sameLiveEvent(existing, row))
      if (index >= 0) {
        if (!liveEvents[index].ID && row.ID) {
          liveEvents[index] = row
          changed = true
        }
        continue
      }
      liveEvents.push(row)
      changed = true
    }
    if (!changed) return
    liveEvents.sort((a, b) => {
      const at = a.CreatedAt ? new Date(a.CreatedAt).getTime() : 0
      const bt = b.CreatedAt ? new Date(b.CreatedAt).getTime() : 0
      return bt - at || (b.ID || 0) - (a.ID || 0)
    })
    if (liveEvents.length > 200) liveEvents.length = 200
    announceLiveChange()
  } finally {
    liveSeeding = false
  }
}

function announceLiveChange() {
  window.dispatchEvent(new CustomEvent('gorizon:live-changed'))
}

function modelCell(entry) {
  const node = cellNode(el('span', '', entry.ModelRequested || '-'))
  if (entry.FallbackTrail) node.append(' ', badge(t('logs.fallback'), 'warn'))
  return node
}

function fallbackTrailNode(trail) {
  const list = el('div', 'fallback-trail')
  for (const step of trail.split('; ')) list.append(el('div', '', step))
  return list
}

export function renderRow(entry, withDetails) {
  const row = document.createElement('tr')
  const time = formatClock(entry.CreatedAt)
  row.title = entry.CreatedAt ? formatDateTime(entry.CreatedAt) : time

  const statusCell = cellNode(statusCodeBadge(entry.StatusCode))
  if (entry.CacheHit) statusCell.append(' ', badge(t('logs.cacheHit'), 'cache'))

  row.append(
    cell(time),
    statusCell,
    cell(entry.RequestID || '-'),
    cell(entry.ClientKeyName || '-'),
    cell(entry.ClientIP || '-'),
    modelCell(entry),
    cell(entry.ProviderKeyName || '-'),
    cell(entry.Modality || '-'),
    cell(latencySummary(entry)),
    cell(tokenSummary(entry)),
    cell(cost(entry), entry.CacheHit ? 'status-ok' : ''),
  )
  if (entry.ErrorMessage) row.title = entry.ErrorMessage
  if (withDetails) {
    const details = el('td')
    const open = smallButton(t('logs.open'), () => openLogDetail(entry, open))
    open.setAttribute('aria-label', t('logs.openAria', { id: entry.ID || entry.RequestID || '-' }))
    details.append(open)
    row.append(details)
    row.classList.add('log-row')
    row.addEventListener('click', (event) => {
      if (event.target.closest('button, a')) return
      openLogDetail(entry, open)
    })
  }
  return row
}

export function openLogDetail(entry, trigger) {
  openDrawer(t('logs.detailTitle', { id: entry.ID || entry.RequestID || '-' }), (body) => {
    const status = el('span', 'detail-status')
    status.append(statusCodeBadge(entry.StatusCode))
    if (entry.CacheHit) status.append(' ', badge(t('logs.cacheHit'), 'cache'))

    const addSection = (titleKey, rows) => {
      const section = el('section', 'detail-section')
      section.append(el('h2', '', t(titleKey)))
      const list = el('dl', 'detail-list')
      for (const [label, value] of rows) {
        const row = el('div', 'detail-row')
        row.append(el('dt', '', label), detailValue(value))
        list.append(row)
      }
      section.append(list)
      body.append(section)
    }

    addSection('logs.sectionRequest', [
      [t('logs.traceId'), entry.RequestID || '-'],
      [t('logs.requestId'), entry.ID ? '#' + entry.ID : '-'],
      [t('logs.time'), formatDateTime(entry.CreatedAt)],
      [t('logs.status'), status],
      [t('logs.clientKey'), nameWithID(entry.ClientKeyName, entry.ClientKeyID)],
      [t('logs.clientIp'), entry.ClientIP || '-'],
      [t('logs.modality'), entry.Modality || '-'],
      [t('logs.stream'), entry.Stream ? t('common.on') : t('common.off')],
    ])
    addSection('logs.sectionRouting', [
      [t('logs.provider'), nameWithID(entry.ProviderName, entry.ProviderID)],
      [t('logs.subProvider'), entry.SubProvider || '-'],
      [t('logs.providerKey'), nameWithID(entry.ProviderKeyName, entry.ProviderKeyID)],
      [t('logs.modelRequested'), entry.ModelRequested || '-'],
      [t('logs.modelUsed'), entry.ModelUsed || '-'],
      [t('logs.routeReason'), entry.RouteReason || '-'],
      ...(entry.FallbackTrail ? [[t('logs.fallbackTrail'), fallbackTrailNode(entry.FallbackTrail)]] : []),
      [t('logs.proxyUsed'), entry.ProxyUsed || '-'],
    ])
    addSection('logs.sectionUsage', [
      [t('logs.ttft'), entry.TTFTms ? formatMs(entry.TTFTms) : '-'],
      [t('logs.duration'), formatMs(entry.DurationMs)],
      [t('logs.promptTokens'), formatNumber(entry.PromptTokens || 0)],
      [t('logs.completionTokens'), formatNumber(entry.CompletionTokens || 0)],
      [t('logs.savedTokens'), formatNumber(entry.SavedTokens || 0)],
      [t('logs.cost'), formatMoney(entry.Cost, '', 6)],
    ])
    if (entry.ErrorMessage) {
      const section = el('section', 'detail-section')
      section.append(el('h2', '', t('logs.error')), el('p', 'detail-error', entry.ErrorMessage))
      body.append(section)
    }
  }, null, trigger)
}

export function setHistoryState(state) {
  $('history-loading').hidden = state !== 'loading'
  $('history-error').hidden = state !== 'error'
  if (state === 'loading') {
    $('history-table').hidden = true
    $('history-empty').hidden = true
  }
}

export function historyParams() {
  const params = new URLSearchParams()
  const model = $('filter-model').value.trim()
  const requestId = $('filter-request-id').value.trim()
  const ip = $('filter-ip').value.trim()
  const status = $('filter-status').value.trim()
  const clientKey = $('filter-client-key').value.trim()
  const providerKey = $('filter-provider-key').value.trim()
  if (model) params.set('model', model)
  if (requestId) params.set('request_id', requestId)
  if (ip) params.set('client_ip', ip)
  if (status) params.set('status', status)
  if (clientKey) params.set('client_key_id', clientKey)
  if (providerKey) params.set('provider_key_id', providerKey)
  if ($('filter-cache').checked) params.set('cache', '1')
  params.set('limit', $('filter-limit').value)
  return params
}

function historyFiltered(params) {
  return ['model', 'request_id', 'client_ip', 'status', 'client_key_id', 'provider_key_id', 'cache'].some((key) => params.has(key))
}

export async function loadHistory() {
  setHistoryState('loading')
  const params = historyParams()
  const result = await api('/admin/logs?' + params.toString())
  if (!result.ok) {
    if (!result.unauthorized) setHistoryState('error')
    return
  }
  const rows = $('history-rows')
  rows.textContent = ''
  for (const entry of result.data.data || []) rows.append(renderRow(entry, true))
  journalLoaded = true
  journalFiltered = historyFiltered(params)
  journalPending = 0
  syncJournalLive()

  const hasRows = rows.children.length > 0
  $('history-table').hidden = !hasRows
  $('history-empty').hidden = hasRows
  $('history-empty').textContent = journalFiltered ? t('logs.historyFilteredEmpty') : t('logs.historyEmpty')
  setHistoryState(hasRows ? 'ready' : 'empty')
}

export function showLogsView(view) {
  for (const name of ['history', 'usage']) {
    const active = name === view
    $('tab-' + name).classList.toggle('active', active)
    $('tab-' + name).setAttribute('aria-pressed', String(active))
    $(name + '-view').hidden = !active
  }
  $('journal-tools').hidden = view !== 'history'
  if (view === 'history') loadHistory()
  else loadUsage()
}

window.addEventListener('gorizon:stream-open', () => {
  seedLiveRows()
  if (journalLoaded && !$('logs').hidden && !$('history-view').hidden) loadHistory()
})

window.addEventListener('gorizon:stream-event', (event) => {
  addRow(event.detail)
})
