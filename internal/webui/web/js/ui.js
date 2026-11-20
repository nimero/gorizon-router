import { t } from './i18n.js'
import { $, el, cell, badge, chip, formatDuration, formatClock, formatDateTime, formatNumber, formatDecimal, remaining, detailValue, nameWithID, statusClass, tokenSummary, latencySummary, cost, grid } from './utils.js'
import { api } from './api.js'
import { sectionBoxes, sectionData, sectionMatchers, sectionRenderers } from './state.js'

export let drawerReturnFocus = null

export let drawerOnClose = null

export const noticeTimers = {}

export function setSectionState(name, state) {
  const loading = $(name + '-loading')
  const error = $(name + '-error')
  const empty = $(name + '-empty')
  const target = sectionBoxes[name]
  const panel = target && $(target.panel)
  if (loading) loading.hidden = state !== 'loading'
  if (error) error.hidden = state !== 'error'
  if (empty) empty.hidden = state !== 'empty'
  if (panel) panel.hidden = state !== 'ready'
}

export async function loadSection(name, path, render, match) {
  setSectionState(name, 'loading')
  const result = await api(path)
  if (!result.ok) {
    if (!result.unauthorized) setSectionState(name, 'error')
    return
  }
  sectionData[name] = result.data.data || []
  sectionRenderers[name] = render
  sectionMatchers[name] = match
  renderStoredSection(name)
}

export function searchValue(name) {
  const input = $(name + '-search')
  return input ? input.value.trim().toLowerCase() : ''
}

export function renderStoredSection(name) {
  const target = sectionBoxes[name]
  if (!target) return
  const rows = $(target.rows)
  if (!rows) return
  const data = sectionData[name] || []
  const term = searchValue(name)
  const match = sectionMatchers[name]
  const items = term && match ? data.filter((item) => match(item, term)) : data
  rows.textContent = ''
  for (const item of items) rows.append(sectionRenderers[name](item))
  const empty = $(name + '-empty')
  if (empty) {
    if (data.length && term && items.length === 0) {
      empty.textContent = t('common.noMatches')
    } else if (empty.dataset.i18n) {
      empty.textContent = t(empty.dataset.i18n)
    }
  }
  setSectionState(name, items.length ? 'ready' : 'empty')
}

export function openDrawer(title, build, onClose, returnFocus) {
  const active = document.activeElement
  drawerReturnFocus = returnFocus || (active && !$('drawer').contains(active) ? active : null)
  drawerOnClose = onClose || null
  $('drawer-title').textContent = title
  const body = $('drawer-body')
  body.textContent = ''
  build(body)
  $('drawer').hidden = false
  $('drawer-scrim').hidden = false
  $('drawer').setAttribute('aria-hidden', 'false')
  const focusable = body.querySelector('input:not([disabled]), select:not([disabled]), textarea:not([disabled]), button:not([disabled])')
  if (focusable) focusable.focus()
  else $('drawer-close').focus()
}

export function closeDrawer() {
  if ($('drawer').hidden) return
  $('drawer').hidden = true
  $('drawer-scrim').hidden = true
  $('drawer').setAttribute('aria-hidden', 'true')
  $('drawer-body').textContent = ''
  const callback = drawerOnClose
  drawerOnClose = null
  if (callback) callback()
  if (drawerReturnFocus && typeof drawerReturnFocus.focus === 'function') drawerReturnFocus.focus()
  drawerReturnFocus = null
}

export function rememberDrawerFocus() {
  if (!drawerReturnFocus) drawerReturnFocus = document.activeElement
}

export function keyStatus(status) {
  switch (status) {
    case 'active':
      return badge(t('status.active'), 'status-ok')
    case 'cooldown':
      return badge(t('status.cooldown'), 'status-warn')
    case 'exhausted':
      return badge(t('status.exhausted'), 'status-bad')
    case 'disabled':
      return badge(t('status.disabled'), 'status-muted')
    default:
      return badge(t('status.unknown') + ' ' + String(status || '').toUpperCase(), 'status-muted')
  }
}

export function formField(label, control, wide) {
  const field = el('div', 'form-field' + (wide ? ' wide' : ''))
  field.append(el('label', '', label), control)
  return field
}

export function makeInput(type, value, placeholder) {
  const input = el('input')
  input.type = type || 'text'
  input.value = value === undefined || value === null ? '' : String(value)
  if (placeholder) input.placeholder = placeholder
  return input
}

export function makeTextarea(value, placeholder) {
  const area = el('textarea')
  area.value = value === undefined || value === null ? '' : String(value)
  area.rows = 3
  if (placeholder) area.placeholder = placeholder
  return area
}

export function makeSelect(rawOptions, value) {
  const wrap = el('div', 'tselect')
  const toggle = el('button', 'tselect-toggle')
  toggle.type = 'button'
  toggle.setAttribute('aria-haspopup', 'listbox')
  toggle.setAttribute('aria-expanded', 'false')
  const label = el('span', 'tselect-label')
  toggle.append(label, el('span', 'tselect-caret', '▾'))

  const menu = el('div', 'tselect-menu')
  menu.hidden = true
  menu.setAttribute('role', 'listbox')
  wrap.append(toggle, menu)

  let options = rawOptions.map((option) => ({ value: String(option.value), label: String(option.label) }))
  let current = value === undefined || value === null ? '' : String(value)
  let items = []

  const match = () => options.find((option) => option.value === current)

  function sync() {
    const selected = match()
    label.textContent = selected ? selected.label : ''
    for (const item of items) item.node.setAttribute('aria-selected', String(item.value === current))
  }

  function renderMenu() {
    menu.textContent = ''
    items = options.map((option) => {
      const node = el('button', 'tselect-option')
      node.type = 'button'
      node.setAttribute('role', 'option')
      node.dataset.value = option.value
      node.textContent = option.label
      node.addEventListener('click', () => {
        setValue(option.value, true)
        close()
      })
      menu.append(node)
      return { value: option.value, node }
    })
    sync()
  }

  function setValue(next, emit) {
    current = String(next)
    sync()
    if (emit) wrap.dispatchEvent(new Event('change'))
  }

  function open() {
    document.dispatchEvent(new CustomEvent('tselect-open', { detail: wrap }))
    menu.hidden = false
    toggle.setAttribute('aria-expanded', 'true')
    wrap.classList.add('open')
    const rect = toggle.getBoundingClientRect()
    const width = Math.max(rect.width, 160)
    menu.style.minWidth = width + 'px'
    menu.style.left = Math.min(rect.left, window.innerWidth - width - 8) + 'px'
    const estimated = Math.min(items.length, 8) * 33 + 8
    const below = rect.bottom + 2
    menu.style.top = (below + estimated > window.innerHeight ? Math.max(8, rect.top - estimated - 2) : below) + 'px'
    const selected = items.find((item) => item.value === current)
    if (selected) selected.node.focus()
    else if (items[0]) items[0].node.focus()
  }

  function close() {
    menu.hidden = true
    toggle.setAttribute('aria-expanded', 'false')
    wrap.classList.remove('open')
  }

  toggle.addEventListener('click', () => (menu.hidden ? open() : close()))
  toggle.addEventListener('keydown', (event) => {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      open()
    }
  })
  menu.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      close()
      toggle.focus()
      return
    }
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return
    event.preventDefault()
    const index = items.findIndex((item) => item.node === document.activeElement)
    const next = event.key === 'ArrowDown' ? index + 1 : index - 1
    if (next >= 0 && next < items.length) items[next].node.focus()
  })
  document.addEventListener('tselect-open', (event) => {
    if (event.detail !== wrap) close()
  })
  document.addEventListener('click', (event) => {
    if (!wrap.contains(event.target)) close()
  })
  window.addEventListener('scroll', () => close(), true)
  window.addEventListener('resize', () => close())

  Object.defineProperty(wrap, 'value', {
    get: () => current,
    set: (next) => setValue(next, false),
  })
  wrap.setOptions = (nextOptions, nextValue) => {
    options = nextOptions.map((option) => ({ value: String(option.value), label: String(option.label) }))
    renderMenu()
    setValue(nextValue === undefined ? current : nextValue, false)
  }
  wrap.addOption = (option) => {
    const next = String(option.value)
    if (options.some((item) => item.value === next)) return
    options.push({ value: next, label: String(option.label) })
    renderMenu()
  }
  wrap.focus = () => toggle.focus()

  renderMenu()
  return wrap
}

export function makeCheckbox(label, checked) {
  const wrap = el('label', 'check mono')
  const input = el('input')
  input.type = 'checkbox'
  input.checked = !!checked
  wrap.append(input, el('span', '', label))
  wrap.input = input
  return wrap
}

export function smallButton(label, action, className) {
  const button = el('button', 'btn mini ' + (className || ''), label)
  button.type = 'button'
  button.addEventListener('click', action)
  return button
}

export function twoStepButton(labelKey, confirmKey, action, className) {
  const button = el('button', 'btn mini ' + (className || ''), t(labelKey))
  button.type = 'button'
  let armed = false
  let timer = null
  const reset = () => {
    armed = false
    button.textContent = t(labelKey)
    button.classList.remove('danger')
  }
  button.addEventListener('click', async () => {
    if (!armed) {
      armed = true
      button.textContent = t(confirmKey)
      button.classList.add('danger')
      timer = setTimeout(reset, 3000)
      return
    }
    clearTimeout(timer)
    button.disabled = true
    await action()
    button.disabled = false
    reset()
  })
  return button
}

export let mountedActionMenu = null

export let mountedActionMenuToggle = null

export function actionMenu(items) {
  const wrap = el('div', 'action-menu-wrap')
  const toggle = el('button', 'action-menu-toggle')
  toggle.type = 'button'
  toggle.setAttribute('aria-haspopup', 'menu')
  toggle.setAttribute('aria-expanded', 'false')
  toggle.setAttribute('aria-label', t('common.actions'))
  toggle.title = t('common.actions')
  for (let i = 0; i < 3; i++) toggle.append(el('span', 'action-menu-dot'))
  toggle.addEventListener('click', (event) => {
    event.stopPropagation()
    if (mountedActionMenuToggle === toggle) {
      closeActionMenu(true)
      return
    }
    openActionMenu(toggle, items)
  })
  wrap.append(toggle)
  return wrap
}

export function openActionMenu(toggle, items) {
  closeActionMenu(false)
  const visible = (items || []).filter(Boolean)
  if (!visible.length) return

  const menu = el('div', 'action-menu')
  menu.setAttribute('role', 'menu')
  menu.setAttribute('aria-label', t('common.actions'))

  for (const item of visible) {
    const button = el('button', 'action-menu-item' + (item.danger ? ' danger' : ''))
    button.type = 'button'
    button.setAttribute('role', 'menuitem')
    button.textContent = item.label
    button.disabled = !!item.disabled
    let armed = false
    let timer = null
    const reset = () => {
      armed = false
      button.textContent = item.label
      button.classList.remove('armed')
    }
    button.addEventListener('click', async (event) => {
      event.stopPropagation()
      if (item.confirmLabel && !armed) {
        armed = true
        button.textContent = item.confirmLabel
        button.classList.add('armed')
        if (timer) clearTimeout(timer)
        timer = setTimeout(reset, 3000)
        return
      }
      if (timer) clearTimeout(timer)
      button.disabled = true
      const returnFocus = mountedActionMenuToggle
      closeActionMenu(false)
      if (returnFocus && returnFocus.isConnected) returnFocus.focus()
      try {
        await item.action()
      } catch {
        // The action owns its error UI; keep the menu from leaking a rejection.
      }
    })
    menu.append(button)
  }

  document.body.append(menu)
  mountedActionMenu = menu
  mountedActionMenuToggle = toggle
  toggle.setAttribute('aria-expanded', 'true')
  positionActionMenu(menu, toggle)
  const first = menu.querySelector('.action-menu-item:not(:disabled)')
  if (first) first.focus()

  document.addEventListener('mousedown', onActionMenuOutside, true)
  document.addEventListener('keydown', onActionMenuKey, true)
  window.addEventListener('resize', onActionMenuClose)
  window.addEventListener('scroll', onActionMenuClose, true)
}

export function closeActionMenu(refocus) {
  if (!mountedActionMenu) return
  const menu = mountedActionMenu
  const toggle = mountedActionMenuToggle
  mountedActionMenu = null
  mountedActionMenuToggle = null
  if (toggle) toggle.setAttribute('aria-expanded', 'false')
  menu.remove()
  document.removeEventListener('mousedown', onActionMenuOutside, true)
  document.removeEventListener('keydown', onActionMenuKey, true)
  window.removeEventListener('resize', onActionMenuClose)
  window.removeEventListener('scroll', onActionMenuClose, true)
  if (refocus && toggle) toggle.focus()
}

export function onActionMenuOutside(event) {
  if (!mountedActionMenu) return
  if (mountedActionMenu.contains(event.target)) return
  if (mountedActionMenuToggle && mountedActionMenuToggle.contains(event.target)) return
  closeActionMenu(false)
}

export function onActionMenuKey(event) {
  if (!mountedActionMenu) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeActionMenu(true)
    return
  }
  if (event.key === 'Tab') {
    closeActionMenu(false)
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  const buttons = Array.from(mountedActionMenu.querySelectorAll('.action-menu-item:not(:disabled)'))
  if (!buttons.length) return
  event.preventDefault()
  const current = buttons.indexOf(document.activeElement)
  let next = 0
  if (event.key === 'ArrowDown') next = current < 0 ? 0 : (current + 1) % buttons.length
  else if (event.key === 'ArrowUp') next = current <= 0 ? buttons.length - 1 : current - 1
  else if (event.key === 'End') next = buttons.length - 1
  buttons[next].focus()
}

export function onActionMenuClose() {
  closeActionMenu(false)
}

export function positionActionMenu(menu, toggle) {
  const rect = toggle.getBoundingClientRect()
  const bounds = menu.getBoundingClientRect()
  const gap = 4
  const edge = 8
  let top = rect.bottom + gap
  let left = rect.right - bounds.width
  if (top + bounds.height > window.innerHeight - edge) top = rect.top - bounds.height - gap
  top = Math.max(edge, top)
  left = Math.max(edge, Math.min(left, window.innerWidth - bounds.width - edge))
  menu.style.top = top + 'px'
  menu.style.left = left + 'px'
}

export async function copyToClipboard(text) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    // Fall back to the selection API when the clipboard permission is absent.
  }
  const area = el('textarea')
  area.value = text
  area.style.position = 'fixed'
  area.style.opacity = '0'
  document.body.append(area)
  area.select()
  const ok = document.execCommand('copy')
  area.remove()
  return ok
}

export function showNotice(section, key, isError, vars) {
  showNoticeMessage(section, t(key, vars), isError)
}

export function showNoticeMessage(section, message, isError) {
  let node = $('notice-' + section)
  if (!node) {
    node = el('p', 'notice-line mono')
    node.id = 'notice-' + section
    const head = document.querySelector('#' + section + ' .section-head')
    if (!head) return
    head.after(node)
  }
  node.textContent = message
  node.classList.toggle('error', !!isError)
  node.hidden = false
  if (noticeTimers[section]) clearTimeout(noticeTimers[section])
  if (!isError) {
    noticeTimers[section] = setTimeout(() => {
      node.hidden = true
    }, 4000)
  }
}

// apiErrorText prefers a translated code, then the server message, then the
// generic fallback. Store prefixes are stripped so the text stays readable.

// apiErrorText prefers a translated code, then the server message, then the
// generic fallback. Store prefixes are stripped so the text stays readable.
export function apiErrorText(result, fallbackKey) {
  const code = result && result.error && result.error.code
  if (code) {
    const key = 'serverErrors.' + code
    const translated = t(key)
    if (translated !== key) return translated
  }
  const message = result && result.error && result.error.message
  if (message) return String(message).replace(/^store:\s*[^:]+:\s*/, '')
  return t(fallbackKey || 'common.failed')
}

export function showApiNotice(section, result, fallbackKey) {
  if (result && result.unauthorized) return
  showNoticeMessage(section, apiErrorText(result, fallbackKey), true)
}

export function showApiDrawerError(result, fallbackKey) {
  if (result && result.unauthorized) return
  showDrawerError(apiErrorText(result, fallbackKey))
}

export function showDrawerError(message) {
  let node = $('drawer-error')
  if (!node) {
    node = el('p', 'form-error')
    node.id = 'drawer-error'
    $('drawer-body').prepend(node)
  }
  node.textContent = message
  node.hidden = false
}

export function cellNode(node) {
  const td = el('td')
  td.append(node)
  return td
}
