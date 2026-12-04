import { t } from '../i18n.js'
import { el, cell, chip, formatDateTime } from '../utils.js'
import { api } from '../api.js'
import { loadSection, openDrawer, closeDrawer, requestCloseDrawer, drawerForm, formField, makeInput, makeSelect, smallButton, actionMenu, showApiNotice, showApiDrawerError, showDrawerError, showNotice, dataTable, statusBadge, cellNode, formatMs, armConfirm, makeButton } from '../ui.js'

function confirmForceUnbind(path, done) {
  openDrawer(t('proxies.proxyDelete'), (body) => {
    body.append(el('p', 'notice-line', t('proxies.proxyForceUnbind')))
    const actions = el('div', 'form-actions')
    const force = makeButton(t('proxies.forceUnbind'), { variant: 'danger' })
    armConfirm(force, { labelKey: 'proxies.forceUnbind', confirmKey: 'common.confirmDelete' })
    force.addEventListener('click', async () => {
      const result = await api(path + '?force=true', { method: 'DELETE' })
      if (!result.ok) {
        showApiDrawerError(result)
        return
      }
      closeDrawer()
      done()
    })
    actions.append(force, smallButton(t('common.cancel'), requestCloseDrawer))
    body.append(actions)
  })
}

export const defaultHealthCheckURL = 'https://www.gstatic.com/generate_204'

export function matchProxies(pool, term) {
  const parts = [pool.Name, pool.Strategy, pool.HealthCheckURL]
  for (const proxy of pool.Proxies || []) parts.push(proxy.URL, proxy.Protocol)
  return parts.join(' ').toLowerCase().includes(term)
}

export const loadProxies = () => loadSection('proxies', '/admin/proxies', renderPool, matchProxies)

export function proxyStrategyLabel(value) {
  const key = 'proxies.strategy.' + value
  const label = t(key)
  return label === key ? String(value || '').toUpperCase() : label
}

export function renderPool(pool) {
  const card = el('article', 'panel')
  const head = el('header', 'panel-head')
  const titleBlock = el('div')
  titleBlock.append(el('h2', 'provider-name', pool.Name))
  titleBlock.append(el('p', 'note mono', pool.HealthCheckURL || t('proxies.noHealthUrl')))
  const chips = el('div', 'chips mono')
  chips.append(chip(t('proxies.strategy', { value: proxyStrategyLabel(pool.Strategy) })))
  chips.append(chip(t('proxies.interval', { value: pool.CheckIntervalSec })))
  chips.append(smallButton(t('proxies.ping'), () => pingPool(pool)))
  chips.append(smallButton(t('proxies.addProxy'), () => openProxyDrawer(pool, null)))
  chips.append(actionMenu([
    { label: t('common.edit'), action: () => openProxyPoolDrawer(pool) },
    {
      label: t('common.delete'),
      confirmLabel: t('common.confirmDelete'),
      danger: true,
      action: async () => {
        const result = await api('/admin/proxy-pools/' + pool.ID, { method: 'DELETE' })
        if (!result.ok) {
          showApiNotice('proxies', result)
          return
        }
        showNotice('proxies', 'common.deleted', false)
        loadProxies()
      },
    },
  ]))
  head.append(titleBlock, chips)
  card.append(head)

  if (!pool.Proxies || !pool.Proxies.length) {
    card.append(el('p', 'empty', t('proxies.noProxies')))
    return card
  }
  const wrap = el('div', 'table-wrap')
  const table = dataTable([
    t('proxies.id'), t('proxies.protocol'), t('proxies.endpoint'),
    t('proxies.lastCheck'), t('proxies.latency'), t('proxies.live'), t('common.actions'),
  ], { compact: true })
  const body = el('tbody')
  for (const proxy of pool.Proxies) {
    const row = el('tr')
    const actions = el('td')
    actions.append(actionMenu([
      { label: t('proxies.proxyEdit'), action: () => openProxyDrawer(pool, proxy) },
      {
        label: t('common.delete'),
        confirmLabel: t('common.confirmDelete'),
        danger: true,
        action: async () => {
          const path = '/admin/proxy-pools/' + pool.ID + '/proxies/' + proxy.ID
          const result = await api(path, { method: 'DELETE' })
          if (!result.ok && result.error && result.error.code === 'proxy_in_use_by_sticky_key') {
            confirmForceUnbind(path, () => loadProxies())
            return
          }
          if (!result.ok) {
            showApiNotice('proxies', result)
            return
          }
          showNotice('proxies', 'common.deleted', false)
          loadProxies()
        },
      },
    ]))
    const endpoint = el('td', 'proxy-endpoint')
    endpoint.append(el('span', 'mono', proxy.URL || '-'))
    if (proxy.Username) endpoint.append(el('span', 'note mono', t('proxies.userLabel') + ': ' + proxy.Username))
    endpoint.append(el('span', 'note mono', proxy.HasPassword ? t('proxies.passwordSet') : t('proxies.passwordNone')))
    row.append(
      cell(proxy.ID),
      cell(String(proxy.Protocol || '').toUpperCase()),
      endpoint,
      cell(formatDateTime(proxy.LastCheckedAt)),
      cell(proxy.Alive ? formatMs(proxy.LatencyMs) : '-', 'num'),
      healthCell(proxy),
      actions,
    )
    body.append(row)
  }
  table.append(body)
  wrap.append(table)
  card.append(wrap)
  return card
}

// A dead proxy says why, so a wrong protocol or password is visible at once.
function healthCell(proxy) {
  const td = cellNode(statusBadge(proxy.Alive ? 'ok' : 'bad', proxy.Alive ? 'proxies.alive' : 'proxies.dead'))
  if (!proxy.Alive && proxy.DownReason) td.append(el('span', 'note proxy-reason', t('proxies.down.' + proxy.DownReason)))
  return td
}

export async function pingPool(pool) {
  const result = await api('/admin/proxy-pools/' + pool.ID + '/ping', { method: 'POST' })
  if (!result.ok) {
    showApiNotice('proxies', result)
    return
  }
  showNotice('proxies', 'proxies.pingDone', false)
  loadProxies()
}

export function proxyDefaults(proxy) {
  const protocol = proxy && proxy.Protocol ? proxy.Protocol : 'http'
  let host = ''
  let port = protocol === 'https' ? '443' : protocol === 'socks5' ? '1080' : '8080'
  if (proxy && proxy.URL) {
    try {
      const parsed = new URL(proxy.URL)
      host = parsed.hostname
      port = parsed.port || port
    } catch {
      // A stored URL that the browser cannot parse keeps the defaults.
    }
    // The URL API drops a default port such as https:443, so read it from
    // the stored text when present.
    const match = proxy.URL.match(/^[a-z0-9]+:\/\/(?:[^@/]+@)?(\[[^\]]+\]|[^:/]+):(\d+)/i)
    if (match) port = match[2]
  }
  return { protocol, host, port, username: proxy && proxy.Username ? proxy.Username : '' }
}

export function buildProxyURL(protocol, host, port, username, password) {
  const clean = host.trim().replace(/^\[|\]$/g, '')
  const hostPart = clean.includes(':') ? '[' + clean + ']' : clean
  let userinfo = ''
  if (username) {
    userinfo = encodeURIComponent(username)
    if (password) userinfo += ':' + encodeURIComponent(password)
    userinfo += '@'
  }
  return protocol + '://' + userinfo + hostPart + ':' + port
}

export function openProxyDrawer(pool, proxy) {
  const editing = !!proxy
  openDrawer(t(editing ? 'proxies.proxyEditTitle' : 'proxies.proxyCreateTitle'), (body) => {
    const defaults = proxyDefaults(proxy)
    const { form, actions, save } = drawerForm({ editing })
    const protocol = makeSelect([
      { value: 'http', label: 'HTTP' },
      { value: 'https', label: 'HTTPS' },
      { value: 'socks5', label: 'SOCKS5' },
    ], defaults.protocol)
    const host = makeInput('text', defaults.host, '10.0.0.1')
    const port = makeInput('number', defaults.port, '8080')
    port.min = '1'
    port.max = '65535'
    const username = makeInput('text', defaults.username)
    const password = makeInput('password', '')
    if (editing && proxy.HasPassword) password.placeholder = t('proxies.passwordHint')
    form.append(
      formField(t('proxies.protocol'), protocol),
      formField(t('proxies.host'), host),
      formField(t('proxies.port'), port),
      formField(t('proxies.username'), username),
      formField(t('proxies.password'), password),
    )
    body.append(form)
    body.append(actions)
    host.focus()
    save.addEventListener('click', async () => {
      const hostValue = host.value.trim()
      const portValue = Number(port.value)
      if (!hostValue || !portValue || portValue < 1 || portValue > 65535) {
        showDrawerError(t('proxies.hostRequired'))
        return
      }
      save.disabled = true
      const url = buildProxyURL(protocol.value, hostValue, portValue, username.value.trim(), password.value)
      let result
      if (editing) {
        result = await api('/admin/proxy-pools/' + pool.ID + '/proxies/' + proxy.ID, {
          method: 'PUT',
          body: JSON.stringify({
            url,
            keep_password: !password.value && proxy.HasPassword,
          }),
        })
      } else {
        result = await api('/admin/proxy-pools/' + pool.ID + '/proxies/import', {
          method: 'POST',
          body: JSON.stringify({ text: url }),
        })
      }
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      if (!editing && (!result.data || result.data.added !== 1)) {
        showDrawerError(t('proxies.hostRequired'))
        save.disabled = false
        return
      }
      closeDrawer()
      loadProxies()
      showNotice('proxies', 'common.saved', false)
    })
  })
}

export function openProxyPoolDrawer(pool) {
  const editing = !!pool
  openDrawer(t(editing ? 'proxies.editTitle' : 'proxies.createTitle'), (body) => {
    const { form, actions, save } = drawerForm({ editing })
    const name = makeInput('text', pool ? pool.Name : '')
    const strategy = makeSelect([
      { value: 'round_robin', label: t('proxies.strategy.round_robin') },
      { value: 'random', label: t('proxies.strategy.random') },
      { value: 'sticky', label: t('proxies.strategy.sticky') },
    ], pool ? pool.Strategy : 'round_robin')
    const health = makeInput('url', pool ? pool.HealthCheckURL : defaultHealthCheckURL)
    health.placeholder = 'TCP'
    const interval = makeInput('number', pool ? pool.CheckIntervalSec : '60')
    interval.min = '1'
    const importArea = el('textarea')
    importArea.placeholder = 'socks5://user:pass@10.0.0.1:1080\nhttp://10.0.0.2:8080\nhttps://user:pass@proxy.example.com:443'
    form.append(
      formField(t('proxies.name'), name),
      formField(t('proxies.strategyLabel'), strategy),
      formField(t('proxies.healthUrl'), health, { wide: true }),
      formField(t('proxies.intervalLabel'), interval),
      formField(t('proxies.import'), importArea, { wide: true }),
    )
    body.append(form)
    body.append(actions)

    save.addEventListener('click', async () => {
      save.disabled = true
      const payload = {
        name: name.value.trim(),
        strategy: strategy.value,
        health_check_url: health.value.trim(),
        check_interval_sec: Number(interval.value) || 60,
      }
      const result = await api('/admin/proxy-pools' + (editing ? '/' + pool.ID : ''), {
        method: editing ? 'PUT' : 'POST',
        body: JSON.stringify(payload),
      })
      if (!result.ok) {
        showApiDrawerError(result)
        save.disabled = false
        return
      }
      const poolID = editing ? pool.ID : result.data.id
      let imported = null
      if (importArea.value.trim()) {
        const importResult = await api('/admin/proxy-pools/' + poolID + '/proxies/import', {
          method: 'POST',
          body: JSON.stringify({ text: importArea.value }),
        })
        if (!importResult.ok) {
          showApiDrawerError(importResult)
          save.disabled = false
          return
        }
        imported = importResult.data
      }
      closeDrawer()
      loadProxies()
      if (imported) {
        showNotice('proxies', 'proxies.imported', false, {
          added: imported.added || 0,
          invalid: (imported.invalid_lines || []).length,
        })
      } else {
        showNotice('proxies', 'proxies.saved', false)
      }
    })
  })
}
