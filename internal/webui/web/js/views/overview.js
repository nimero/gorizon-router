import { t } from '../i18n.js'
import { $, el, badge, formatNumber, formatDecimal, formatDuration, formatDateTime, remaining } from '../utils.js'
import { loadSection, keyStatus } from '../ui.js'

export const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderQuota)

export function renderQuota(quota) {
  const card = el('article', 'panel quota-card')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  const title = el('h2', 'provider-name')
  title.append(el('span', '', quota.key_name), keyStatus(quota.key_status))
  const meta = quota.provider_type && quota.provider_type !== quota.provider_name
    ? quota.provider_name + ' // ' + quota.provider_type
    : quota.provider_name
  titleBlock.append(title, el('p', 'note mono', meta))

  head.append(titleBlock)
  card.append(head)

  const body = el('div', 'quota-body')
  if (quota.rule_requests || quota.rule_tokens) {
    if (quota.rule_requests) body.append(quotaRow('quotas.requests', quota.requests_in_window, quota.rule_requests))
    if (quota.rule_tokens) body.append(quotaRow('quotas.tokens', quota.tokens_in_window, quota.rule_tokens))
    body.append(el('p', 'note mono', quota.window_resets_at
      ? t('quotas.windowResets', { value: remaining(quota.window_resets_at) })
      : t('quotas.windowEmpty')))
  } else {
    body.append(el('p', 'quota-line mono', t('quotas.noRule')))
  }

  const upstream = el('div', 'quota-upstream mono')
  if (quota.balance !== null && quota.balance !== undefined) {
    upstream.append(el('span', '', t('quotas.balance', {
      value: formatDecimal(quota.balance, 2),
      currency: quota.currency || '',
    })))
  }
  if (quota.remaining_requests !== null && quota.remaining_requests !== undefined) {
    upstream.append(el('span', '', quota.limit_requests
      ? t('quotas.requestsLeftLimit', { value: formatNumber(quota.remaining_requests), limit: formatNumber(quota.limit_requests) })
      : t('quotas.requestsLeft', { value: formatNumber(quota.remaining_requests) })))
  }
  if (quota.remaining_tokens !== null && quota.remaining_tokens !== undefined) {
    upstream.append(el('span', '', quota.limit_tokens
      ? t('quotas.tokensLeftLimit', { value: formatNumber(quota.remaining_tokens), limit: formatNumber(quota.limit_tokens) })
      : t('quotas.tokensLeft', { value: formatNumber(quota.remaining_tokens) })))
  }
  if (quota.resets_at) upstream.append(el('span', '', t('quotas.upstreamReset', { value: remaining(quota.resets_at) })))
  if (!upstream.children.length) {
    upstream.append(el('span', 'note', t('quotas.noUpstream')))
  } else if (quota.observed_at) {
    upstream.append(el('span', 'note', t('quotas.observed', { value: formatDateTime(quota.observed_at) })))
  }
  body.append(upstream)
  card.append(body)
  return card
}

export function quotaRow(labelKey, used, limit) {
  const percent = Math.min(100, Math.round((used / limit) * 100))
  const label = t(labelKey)
  const box = el('div', 'quota-row')
  const head = el('div', 'quota-row-head mono')
  head.append(
    el('span', '', label),
    el('span', '', formatNumber(used) + ' / ' + formatNumber(limit) + ' (' + percent + '%)'),
  )
  const bar = el('div', 'bar')
  bar.setAttribute('role', 'progressbar')
  bar.setAttribute('aria-label', t('quotas.ariaUsed', { label }))
  bar.setAttribute('aria-valuemin', '0')
  bar.setAttribute('aria-valuemax', String(limit))
  bar.setAttribute('aria-valuenow', String(used))
  const fill = el('span', percent >= 95 ? 'bad' : percent >= 75 ? 'warn' : '')
  fill.style.width = percent + '%'
  bar.append(fill)
  box.append(head, bar)
  return box
}
