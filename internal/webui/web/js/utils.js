import { t, locale } from './i18n.js'

export const $ = (id) => document.getElementById(id)

export function formatMegabytes(bytes) {
  return ((Number(bytes) || 0) / (1024 * 1024)).toFixed(1) + ' MB'
}

export function formatDuration(seconds) {
  const s = Math.max(0, Math.floor(seconds))
  if (s < 60) return s + t('time.sec')
  const m = Math.floor(s / 60)
  if (m < 60) return m + t('time.min') + ' ' + (s % 60) + t('time.sec')
  const h = Math.floor(m / 60)
  return h + t('time.hour') + ' ' + (m % 60) + t('time.min')
}

export function formatClock(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleTimeString(locale(), { hour12: false })
}

export function formatDateTime(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (isNaN(date.getTime())) return '-'
  return date.toLocaleString(locale(), { hour12: false })
}

export function formatNumber(value) {
  return Number(value).toLocaleString(locale())
}

export function formatDecimal(value, digits) {
  return Number(value).toLocaleString(locale(), {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })
}

export function remaining(value) {
  if (!value) return '-'
  const ms = new Date(value).getTime() - Date.now()
  if (isNaN(ms)) return '-'
  if (ms <= 0) return t('time.ready')
  return formatDuration(ms / 1000)
}

export function detailValue(value) {
  const dd = el('dd')
  if (value instanceof Node) dd.append(value)
  else dd.textContent = value === undefined || value === null || value === '' ? '-' : String(value)
  return dd
}

export function nameWithID(name, id) {
  if (name && id) return name + ' #' + id
  if (name) return name
  if (id) return '#' + id
  return '-'
}

export function cell(value, className) {
  const td = document.createElement('td')
  td.textContent = value === 0 ? '0' : value || '-'
  if (className) td.className = className
  return td
}

export function el(tag, className, text) {
  const node = document.createElement(tag)
  if (className) node.className = className
  if (text !== undefined && text !== null) node.textContent = String(text)
  return node
}

export function badge(text, className) {
  return el('span', 'badge ' + (className || ''), text)
}

export function chip(text, extra) {
  return el('span', 'chip ' + (extra || ''), text)
}

export function statusClass(code) {
  if (!code) return ''
  if (code < 300) return 'status-ok'
  if (code < 500) return 'status-warn'
  return 'status-bad'
}

export function tokenSummary(entry) {
  const prompt = entry.PromptTokens || 0
  const completion = entry.CompletionTokens || 0
  if (prompt === 0 && completion === 0) return '-'
  return formatNumber(prompt) + ' / ' + formatNumber(completion)
}

export function latencySummary(entry) {
  const ttft = entry.TTFTms ? entry.TTFTms + t('time.ms') : '-'
  const total = (entry.DurationMs || 0) + t('time.ms')
  return ttft + ' / ' + total
}

export function cost(entry) {
  if (entry.CacheHit) return formatDecimal(0, 2)
  if (!entry.Cost) return formatDecimal(0, 2)
  return formatDecimal(entry.Cost, 6)
}

export function grid(headers) {
  const table = el('table', 'grid mono')
  const thead = el('thead')
  const row = el('tr')
  for (const header of headers) row.append(el('th', '', header))
  thead.append(row)
  table.append(thead)
  return table
}
