import { t } from '../i18n.js'
import { el, formatNumber, formatDateTime, remaining } from '../utils.js'
import { loadSection, keyStatus, usageBar, formatMoney, formatPercent, joinParts } from '../ui.js'

export const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderQuota)

export function renderQuota(quota) {
  const card = el('article', 'panel quota-card')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  const title = el('h2', 'provider-name')
  title.append(el('span', '', quota.key_name), keyStatus(quota.key_status))
  const meta = quota.provider_type && quota.provider_type !== quota.provider_name
    ? joinParts([quota.provider_name, quota.provider_type], ' / ')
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
      value: formatMoney(quota.balance),
      currency: quota.currency || '',
    })))
    if (quota.balance_base !== null && quota.balance_base !== undefined) {
      upstream.append(el('span', 'note', t('quotas.balanceBase', {
        value: formatMoney(quota.balance_base),
        currency: quota.base_currency || '',
      })))
    }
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
