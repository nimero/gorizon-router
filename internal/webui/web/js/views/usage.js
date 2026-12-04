import { t } from '../i18n.js'
import { $, el, cell, formatNumber, formatDecimal } from '../utils.js'
import { api } from '../api.js'
import { dataTable, apiErrorText } from '../ui.js'

function usageTable(title, label, rows, currency, emptyName) {
  const block = el('section', 'usage-block')
  const wrap = el('div', 'table-wrap')
  const table = dataTable([
    label, t('usage.requests'), t('usage.promptTokens'), t('usage.completionTokens'), t('usage.cost', { currency }),
  ], { compact: true, align: ['', 'num', 'num', 'num', 'num'] })
  const body = el('tbody')
  for (const row of rows) {
    const line = el('tr')
    line.append(
      cell(row.Name || emptyName),
      cell(formatNumber(row.Requests), 'num'),
      cell(formatNumber(row.PromptTokens), 'num'),
      cell(formatNumber(row.CompletionTokens), 'num'),
      cell(formatDecimal(row.Cost, 4), 'num'),
    )
    for (const [index, header] of [...table.querySelectorAll('thead th')].entries()) {
      line.children[index].dataset.label = header.textContent
    }
    body.append(line)
  }
  table.append(body)
  wrap.append(table)
  block.append(el('h2', '', title), wrap)
  return block
}

let latest = 0

export async function loadUsage() {
  const target = $('usage-tables')
  const status = $('usage-status')
  const run = ++latest
  status.textContent = t('usage.loading')
  status.className = 'empty'
  status.hidden = false
  const result = await api('/admin/usage?days=' + encodeURIComponent($('usage-days').value))
  if (run !== latest || result.unauthorized) return
  target.textContent = ''
  if (!result.ok) {
    status.textContent = apiErrorText(result, 'usage.error')
    status.className = 'empty error-state'
    return
  }
  const { keys, models, currency } = result.data
  if (!keys.length && !models.length) {
    status.textContent = t('usage.empty')
    return
  }
  status.hidden = true
  target.append(
    usageTable(t('usage.byKey'), t('logs.clientKey'), keys, currency, t('usage.noKey')),
    usageTable(t('usage.byModel'), t('logs.model'), models, currency, t('usage.noModel')),
  )
}
