import { t } from '../i18n.js'
import { $, el, cell, badge, formatClock, formatDateTime, formatNumber, remaining, latencySummary, cost } from '../utils.js'
import { loadSection, keyStatus, usageBar, formatMoney, formatPercent, statusCodeBadge, cellNode } from '../ui.js'
import { liveEvents } from './logs.js'

const LIVE_ROWS = 40

export const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderProviderQuotas, undefined, groupByProvider)

function groupByProvider(rows) {
  const providers = new Map()
  for (const row of rows) {
    const id = row.provider_id || row.provider_name
    if (!providers.has(id)) {
      providers.set(id, { name: row.provider_name, type: row.provider_type, keys: [] })
    }
    providers.get(id).keys.push(row)
  }
  return [...providers.values()].sort((a, b) => String(a.name).localeCompare(String(b.name)))
}

function renderProviderQuotas(provider) {
  const card = el('article', 'panel quota-card')
  const head = el('header', 'panel-head')
  const title = el('h3', 'provider-name', provider.name)
  const meta = provider.type && provider.type !== provider.name ? provider.type : ''
  if (meta) title.append(el('span', 'note mono', meta))
  head.append(title, el('span', 'note mono', t('quotas.keyCount', { value: provider.keys.length })))
  card.append(head)
  const list = el('ul', 'quota-keys')
  for (const key of provider.keys) list.append(renderKeyQuota(key))
  card.append(list)
  return card
}

function renderKeyQuota(quota) {
  const item = el('li', 'quota-key')
  const head = el('div', 'quota-key-head')
  head.append(el('span', 'quota-key-name mono', quota.key_name), keyStatus(quota.key_status))
  item.append(head)

  if (quota.rule_requests) item.append(quotaRow('quotas.requests', quota.requests_in_window, quota.rule_requests))
  if (quota.rule_tokens) item.append(quotaRow('quotas.tokens', quota.tokens_in_window, quota.rule_tokens))

  const facts = []
  if ((quota.rule_requests || quota.rule_tokens) && quota.window_resets_at) {
    facts.push(t('quotas.windowResets', { value: remaining(quota.window_resets_at) }))
  }
  if (quota.balance !== null && quota.balance !== undefined) {
    let balance = t('quotas.balance', { value: formatMoney(quota.balance), currency: quota.currency || '' })
    if (quota.balance_base !== null && quota.balance_base !== undefined && quota.base_currency !== quota.currency) {
      balance += ' ' + t('quotas.balanceBase', { value: formatMoney(quota.balance_base), currency: quota.base_currency || '' })
    }
    facts.push(balance)
  }
  if (quota.remaining_requests !== null && quota.remaining_requests !== undefined) {
    facts.push(quota.limit_requests
      ? t('quotas.requestsLeftLimit', { value: formatNumber(quota.remaining_requests), limit: formatNumber(quota.limit_requests) })
      : t('quotas.requestsLeft', { value: formatNumber(quota.remaining_requests) }))
  }
  if (quota.remaining_tokens !== null && quota.remaining_tokens !== undefined) {
    facts.push(quota.limit_tokens
      ? t('quotas.tokensLeftLimit', { value: formatNumber(quota.remaining_tokens), limit: formatNumber(quota.limit_tokens) })
      : t('quotas.tokensLeft', { value: formatNumber(quota.remaining_tokens) }))
  }
  if (quota.resets_at) facts.push(t('quotas.upstreamReset', { value: remaining(quota.resets_at) }))
  if (facts.length) {
    const line = el('div', 'quota-facts mono')
    for (const fact of facts) line.append(el('span', '', fact))
    if (quota.observed_at) line.title = t('quotas.observed', { value: formatDateTime(quota.observed_at) })
    item.append(line)
  }
  return item
}

export function quotaRow(labelKey, used, limit) {
  const label = t(labelKey)
  const box = el('div', 'quota-row')
  const { bar, percent } = usageBar(used, limit, t('quotas.ariaUsed', { label }))
  const head = el('div', 'quota-row-head mono')
  head.append(
    el('span', '', label),
    el('span', '', formatNumber(used) + ' / ' + formatNumber(limit) + ' (' + formatPercent(percent) + ')'),
  )
  box.append(head, bar)
  return box
}

export function renderOverviewLive() {
  const rows = $('overview-live-rows')
  if (!rows) return
  rows.textContent = ''
  for (const entry of liveEvents.slice(0, LIVE_ROWS)) rows.append(liveRow(entry))
  const hasRows = rows.children.length > 0
  $('overview-live-empty').hidden = hasRows
  $('overview-live-table').hidden = !hasRows
}

function liveRow(entry) {
  const row = document.createElement('tr')
  row.title = entry.ErrorMessage || (entry.CreatedAt ? formatDateTime(entry.CreatedAt) : '')
  const status = cellNode(statusCodeBadge(entry.StatusCode))
  if (entry.CacheHit) status.append(' ', badge(t('logs.cacheHit'), 'cache'))
  row.append(
    cell(formatClock(entry.CreatedAt)),
    cell(entry.ModelRequested || '-'),
    cell(entry.ProviderName || entry.ProviderKeyName || '-'),
    cell(latencySummary(entry), 'num'),
    cell(cost(entry), entry.CacheHit ? 'num status-ok' : 'num'),
    status,
  )
  return row
}

export function showOverviewPane(pane) {
  const live = pane !== 'quotas'
  $('overview-live').dataset.paneHidden = String(!live)
  $('overview-quotas').dataset.paneHidden = String(live)
  for (const [id, active] of [['overview-show-live', live], ['overview-show-quotas', !live]]) {
    $(id).classList.toggle('active', active)
    $(id).setAttribute('aria-pressed', String(active))
  }
}

window.addEventListener('gorizon:live-changed', renderOverviewLive)
