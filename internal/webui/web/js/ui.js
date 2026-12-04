import { t } from './i18n.js'
import { $, el, badge, grid } from './utils.js'
import { api } from './api.js'
import { sectionBoxes, sectionData, sectionMatchers, sectionRenderers } from './state.js'

let drawerReturnFocus = null

let drawerOnClose = null

let drawerBaseline = ''
let drawerHasForm = false
let drawerGuard = null
let drawerGuardWarning = 'drawer.unsaved'
let drawerCloseArmed = false

const noticeTimers = {}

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

const sectionLoads = {}

// refreshSection runs one load of a section at a time. A call that arrives
// while a load is running queues a single extra pass, so a burst of actions
// costs at most two fetches and the last change is still picked up. Only the
// first load shows the loading state; later ones swap the rows in place.
export function refreshSection(name, load) {
  const slot = sectionLoads[name] || (sectionLoads[name] = { running: null, again: false })
  if (slot.running) {
    slot.again = true
    return slot.running
  }
  if (sectionData[name] === undefined) setSectionState(name, 'loading')
  slot.running = (async () => {
    try {
      do {
        slot.again = false
        await load()
      } while (slot.again)
    } finally {
      slot.running = null
    }
  })()
  return slot.running
}

export function showSectionLoadError(name) {
  if (sectionData[name] === undefined) {
    setSectionState(name, 'error')
    return
  }
  const error = $(name + '-error')
  if (error) error.hidden = false
}

// loadSection fetches a list and renders it through the section's state
// machine. shape regroups the rows first when one card covers several of them.
export function loadSection(name, path, render, match, shape) {
  return refreshSection(name, async () => {
    const result = await api(path)
    if (!result.ok) {
      if (!result.unauthorized) showSectionLoadError(name)
      return
    }
    const rows = result.data.data || []
    sectionData[name] = shape ? shape(rows) : rows
    sectionRenderers[name] = render
    sectionMatchers[name] = match
    renderStoredSection(name)
  })
}

function searchValue(name) {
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
  const expanded = new Set([...rows.querySelectorAll('details[data-keep][open]')].map((node) => node.dataset.keep))
  rows.textContent = ''
  for (const item of items) rows.append(sectionRenderers[name](item))
  labelStackedCells($(target.panel))
  if (expanded.size) {
    for (const node of rows.querySelectorAll('details[data-keep]')) {
      if (expanded.has(node.dataset.keep)) node.open = true
    }
  }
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

// labelStackedCells copies each column header onto its cells, so a stacked
// table on a phone can print the column name beside every value.
function labelStackedCells(root) {
  if (!root) return
  for (const table of root.querySelectorAll('table.stackable')) {
    const headers = [...table.querySelectorAll('thead th')].map((th) => th.textContent.trim())
    for (const row of table.querySelectorAll('tbody tr')) {
      let column = 0
      for (const td of row.children) {
        if (td.colSpan > 1) {
          td.removeAttribute('data-label')
        } else {
          td.dataset.label = headers[column] || ''
        }
        column += td.colSpan || 1
      }
    }
  }
}

export function openDrawer(title, build, onClose, returnFocus) {
  const active = document.activeElement
  drawerReturnFocus = returnFocus || (active && !$('drawer').contains(active) ? active : null)
  drawerOnClose = onClose || null
  $('drawer-title').textContent = title
  const body = $('drawer-body')
  body.textContent = ''
  build(body)
  drawerBaseline = drawerFormState()
  drawerHasForm = body.querySelector('input, textarea, select, [data-select]') !== null
  drawerGuard = null
  drawerGuardWarning = 'drawer.unsaved'
  drawerCloseArmed = false
  $('drawer').hidden = false
  $('drawer-scrim').hidden = false
  $('drawer').setAttribute('aria-hidden', 'false')
  const focusable = body.querySelector('input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [data-select]:not([aria-disabled="true"]), button:not([disabled])')
  if (focusable) focusable.focus()
  else $('drawer-close').focus()
}

// requestCloseDrawer needs a second attempt when the drawer has unsaved edits.
export function requestCloseDrawer() {
  if ($('drawer').hidden) return
  const dirty = (drawerGuard && drawerGuard()) || (drawerHasForm && drawerFormState() !== drawerBaseline)
  if (dirty && !drawerCloseArmed) {
    drawerCloseArmed = true
    showDrawerError(t(drawerGuardWarning))
    setTimeout(() => {
      drawerCloseArmed = false
    }, 4000)
    return
  }
  closeDrawer()
}

// setDrawerGuard clears the form baseline: guard-only drawers have no fields.
export function setDrawerGuard(guard, warningKey = 'drawer.unsaved') {
  drawerGuard = guard
  drawerGuardWarning = warningKey
  drawerBaseline = ''
  drawerHasForm = false
}

function drawerFormState() {
  // A picker owns the value of its controls and publishes it through
  // [data-select]; the controls themselves are skipped, so a re-render does
  // not look like an edit.
  const nodes = $('drawer-body').querySelectorAll('input, textarea, select, [data-select]')
  return Array.from(nodes)
    .filter((node) => !node.hasAttribute('data-dirty-ignore'))
    .map((node) => {
      if (node.matches('[data-select]')) return node.value
      return node.type === 'checkbox' || node.type === 'radio' ? (node.checked ? '1' : '0') : node.value
    })
    .join('\u0000')
}

export function closeDrawer() {
  if ($('drawer').hidden) return
  $('drawer').hidden = true
  $('drawer-scrim').hidden = true
  $('drawer').setAttribute('aria-hidden', 'true')
  $('drawer-body').textContent = ''
  drawerBaseline = ''
  drawerHasForm = false
  drawerGuard = null
  drawerCloseArmed = false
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
      return statusBadge('ok', 'status.active')
    case 'cooldown':
      return statusBadge('warn', 'status.cooldown')
    case 'exhausted':
      return statusBadge('bad', 'status.exhausted')
    case 'disabled':
      return statusBadge('muted', 'status.disabled')
    default:
      return badge(t('status.unknown') + ' ' + String(status || '').toUpperCase(), 'status-muted')
  }
}

// statusBadge is the only way a table shows a state. Tones are fixed so the
// same condition never appears in two colours.
const STATUS_TONES = new Set(['ok', 'warn', 'bad', 'muted'])

export function statusBadge(tone, labelKey) {
  return badge(t(labelKey), 'status-' + (STATUS_TONES.has(tone) ? tone : 'muted'))
}

// flashLabel shows a confirmation label for a moment and restores the button
// text, so a view never needs its own timer.
export function flashLabel(button, textKey, ms = 2000) {
  const previous = button.textContent
  button.textContent = t(textKey)
  setTimeout(() => {
    button.textContent = previous
  }, ms)
}

// statusPill renders already-translated text in the status family, for labels
// that carry a value such as a retry countdown.
export function statusPill(tone, text) {
  return badge(String(text), 'status-' + (STATUS_TONES.has(tone) ? tone : 'muted'))
}

// statusCodeBadge renders an HTTP status in the same badge family as the entity
// states, so the logs table does not invent its own colour language.
export function statusCodeBadge(code) {
  const value = Number(code)
  let tone = 'muted'
  if (value >= 500) tone = 'bad'
  else if (value >= 400) tone = 'warn'
  else if (value >= 200 && value < 300) tone = 'ok'
  return badge(value ? String(value) : '-', 'status-' + tone)
}

export function makeButton(label, opts = {}) {
  const classes = ['btn']
  if (opts.size === 'mini') classes.push('mini')
  if (opts.variant) classes.push(opts.variant)
  if (opts.className) classes.push(...String(opts.className).split(/\s+/).filter(Boolean))
  const button = el('button', classes.join(' '), label)
  button.type = 'button'
  if (opts.title) button.title = opts.title
  if (opts.ariaLabel) button.setAttribute('aria-label', opts.ariaLabel)
  if (opts.disabled) button.disabled = true
  if (opts.onClick) button.addEventListener('click', busyWhile(button, opts.onClick))
  return button
}

// busyWhile wraps a click handler so the button stays disabled until the
// promise the handler returns settles, which stops a double click from
// sending the same request twice.
export function busyWhile(button, handler) {
  return async (event) => {
    const pending = handler(event)
    if (!pending || typeof pending.then !== 'function') return
    button.disabled = true
    button.setAttribute('aria-busy', 'true')
    try {
      await pending
    } finally {
      button.disabled = false
      button.removeAttribute('aria-busy')
    }
  }
}

// drawerForm returns the nodes; callers decide where to append them. The submit
// label follows from the mode, so a create form cannot say SAVE and an edit
// form cannot say CREATE.
export function drawerForm(options = {}) {
  const object = typeof options === 'object' && options !== null
  const editing = object ? !!options.editing : options === 'common.save'
  const saveLabelKey = object ? (editing ? 'common.save' : 'common.create') : options
  const form = el('div', 'form-grid')
  const actions = el('div', 'form-actions')
  const save = makeButton(t(saveLabelKey || 'common.save'), { variant: 'accent' })
  const cancel = makeButton(t('common.cancel'), { onClick: requestCloseDrawer })
  actions.append(save, cancel)
  return { form, actions, save, cancel }
}

export function usageBar(used, limit, label) {
  const percent = Math.min(100, Math.max(0, Math.round((Number(used) / Number(limit)) * 100)))
  const bar = el('div', 'bar')
  bar.setAttribute('role', 'progressbar')
  bar.setAttribute('aria-label', label || '')
  bar.setAttribute('aria-valuemin', '0')
  bar.setAttribute('aria-valuemax', String(limit))
  bar.setAttribute('aria-valuenow', String(used))
  const fill = el('span', percent >= 95 ? 'bad' : percent >= 75 ? 'warn' : '')
  fill.style.width = percent + '%'
  bar.append(fill)
  return { bar, percent }
}

let fieldSeq = 0

export function formField(label, control, options = {}) {
  const opts = typeof options === 'object' && options !== null ? options : { wide: !!options }
  const field = el('div', 'form-field' + (opts.wide ? ' wide' : ''))
  const controls = control.matches('input, select, textarea, [data-select]')
    ? [control]
    : [...control.querySelectorAll('input, select, textarea, [data-select]')]
  const target = controls.length === 1 ? controls[0] : null
  if (target && target.matches('[data-select]')) {
    if (!target.id) target.id = 'field-' + (++fieldSeq)
    const caption = el('span', '', label)
    caption.id = 'field-label-' + (++fieldSeq)
    target.setAttribute('aria-labelledby', caption.id)
    field.append(caption, control)
    return field
  }
  let caption
  if (target) {
    if (!target.id) target.id = 'field-' + (++fieldSeq)
    caption = el('label', '', label)
    caption.htmlFor = target.id
  } else {
    caption = el('span', '', label)
  }
  field.append(caption, control)
  if (opts.hint) field.append(el('span', 'note', opts.hint))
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

let selectSeq = 0
let mountedSelectControl = null
let mountedSelectClose = null

// makeSelect renders the app's listbox. Native select popups cannot use the
// theme tokens and are clipped by the table and drawer scrollers.
export function makeSelect(rawOptions, value, opts = {}) {
  const control = el('span', 'tselect')
  control.dataset.select = ''
  control.tabIndex = 0
  control.id = 'select-' + (++selectSeq)
  control.setAttribute('role', 'combobox')
  control.setAttribute('aria-haspopup', 'listbox')
  control.setAttribute('aria-expanded', 'false')
  if (opts.label) control.setAttribute('aria-label', opts.label)
  if (opts.className) control.classList.add(...String(opts.className).split(/\s+/).filter(Boolean))
  const valueNode = el('span', 'tselect-value')
  const arrow = el('span', 'tselect-arrow')
  arrow.setAttribute('aria-hidden', 'true')
  control.append(valueNode, arrow)

  let options = normalizeOptions(rawOptions)
  let current = initialSelectValue(options, value)
  let menu = null
  let active = -1
  let typed = ''
  let typedTimer = null

  const labelFor = (option) => option.i18n ? t(option.i18n) : option.label
  const render = () => {
    const selected = options.find((option) => option.value === current)
    valueNode.textContent = selected ? labelFor(selected) : ''
    control.title = selected ? labelFor(selected) : ''
  }
  const selectedIndex = () => options.findIndex((option) => option.value === current)
  const choose = (next, notify) => {
    const text = next === undefined || next === null ? '' : String(next)
    const found = options.find((option) => option.value === text)
    const resolved = found ? found.value : ''
    if (resolved === current) {
      render()
      return false
    }
    current = resolved
    render()
    if (notify) {
      control.dispatchEvent(new Event('input', { bubbles: true }))
      control.dispatchEvent(new Event('change', { bubbles: true }))
    }
    return true
  }
  const updateActive = () => {
    if (!menu) return
    const nodes = [...menu.querySelectorAll('.tselect-option')]
    nodes.forEach((node, index) => node.classList.toggle('active', index === active))
    const node = nodes[active]
    if (node) {
      control.setAttribute('aria-activedescendant', node.id)
      node.scrollIntoView({ block: 'nearest' })
    } else {
      control.removeAttribute('aria-activedescendant')
    }
  }
  const move = (delta) => {
    if (!menu) return
    active = (active + delta + options.length) % options.length
    updateActive()
  }
  const selectActive = () => {
    if (!menu || active < 0 || active >= options.length) return
    choose(options[active].value, true)
    close(true)
  }
  const typeahead = (key) => {
    typed += key.toLowerCase()
    if (typedTimer) clearTimeout(typedTimer)
    typedTimer = setTimeout(() => {
      typed = ''
    }, 600)
    const index = options.findIndex((option) => labelFor(option).toLowerCase().startsWith(typed))
    if (index >= 0) {
      active = index
      updateActive()
    }
  }

  const onOutside = (event) => {
    if (!menu) return
    if (menu.contains(event.target) || control.contains(event.target)) return
    close(false)
  }
  const closeOnWindow = (event) => {
    if (event && event.type === 'scroll' && menu && (event.target === menu || menu.contains(event.target))) return
    close(false)
  }

  const close = (refocus) => {
    if (!menu) return
    const node = menu
    menu = null
    node.remove()
    control.setAttribute('aria-expanded', 'false')
    control.removeAttribute('aria-controls')
    control.removeAttribute('aria-activedescendant')
    document.removeEventListener('mousedown', onOutside, true)
    window.removeEventListener('resize', closeOnWindow)
    window.removeEventListener('scroll', closeOnWindow, true)
    if (mountedSelectControl === control) {
      mountedSelectControl = null
      mountedSelectClose = null
    }
    if (refocus && control.isConnected) control.focus()
  }

  const isDisabled = () => control.getAttribute('aria-disabled') === 'true'
  const open = () => {
    if (isDisabled() || menu || !options.length) return
    if (mountedSelectControl && mountedSelectControl !== control) mountedSelectClose(false)
    active = Math.max(0, selectedIndex())
    menu = el('div', 'tselect-menu')
    menu.id = control.id + '-menu'
    menu.setAttribute('role', 'listbox')
    for (let index = 0; index < options.length; index++) {
      const option = options[index]
      const node = el('div', 'tselect-option')
      node.id = control.id + '-opt-' + index
      node.setAttribute('role', 'option')
      node.setAttribute('aria-selected', String(option.value === current))
      node.textContent = labelFor(option)
      node.addEventListener('mousedown', (event) => event.preventDefault())
      node.addEventListener('click', (event) => {
        event.stopPropagation()
        choose(option.value, true)
        close(true)
      })
      menu.append(node)
    }
    control.setAttribute('aria-expanded', 'true')
    control.setAttribute('aria-controls', menu.id)
    document.body.append(menu)
    menu.style.minWidth = control.getBoundingClientRect().width + 'px'
    positionSelectMenu(menu, control)
    updateActive()
    mountedSelectControl = control
    mountedSelectClose = close
    document.addEventListener('mousedown', onOutside, true)
    window.addEventListener('resize', closeOnWindow)
    window.addEventListener('scroll', closeOnWindow, true)
  }

  const onKeyDown = (event) => {
    if (event.key === 'Escape' && menu) {
      event.preventDefault()
      event.stopPropagation()
      close(true)
      return
    }
    if (!menu) {
      if (['Enter', ' ', 'ArrowDown', 'ArrowUp'].includes(event.key)) {
        event.preventDefault()
        open()
        if (event.key === 'ArrowUp' && menu) {
          active = options.length - 1
          updateActive()
        }
      }
      return
    }
    if (event.key === 'Tab') {
      close(false)
      return
    }
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      move(event.key === 'ArrowDown' ? 1 : -1)
      return
    }
    if (event.key === 'Home' || event.key === 'End') {
      event.preventDefault()
      active = event.key === 'Home' ? 0 : options.length - 1
      updateActive()
      return
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      event.stopPropagation()
      selectActive()
      return
    }
    if (event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey) typeahead(event.key)
  }

  control.addEventListener('click', (event) => {
    event.stopPropagation()
    if (isDisabled()) return
    if (menu) close(false)
    else open()
  })
  control.addEventListener('keydown', (event) => {
    if (isDisabled()) return
    onKeyDown(event)
  })

  Object.defineProperty(control, 'value', {
    get: () => current,
    set: (next) => {
      current = initialSelectValue(options, next)
      render()
    },
  })
  Object.defineProperty(control, 'options', {
    get: () => options.map(({ value: optionValue, label }) => ({ value: optionValue, label })),
  })
  control.setOptions = (nextOptions, nextValue) => {
    const keep = nextValue === undefined ? current : nextValue
    options = normalizeOptions(nextOptions)
    current = initialSelectValue(options, keep)
    render()
    if (menu) {
      close(false)
      open()
    }
  }
  control.addOption = (option) => {
    const next = { value: String(option.value), label: String(option.label), i18n: option.i18n || '' }
    if (options.some((item) => item.value === next.value)) return
    options.push(next)
    if (menu) {
      close(false)
      open()
    }
  }
  control.refreshLabels = () => {
    render()
    if (menu) {
      close(false)
      open()
    }
  }

  render()
  return control
}

export function refreshSelectLabels() {
  document.querySelectorAll('[data-select]').forEach((control) => control.refreshLabels?.())
}

function normalizeOptions(options) {
  return (options || []).map((option) => ({
    value: String(option.value),
    label: String(option.label),
    i18n: option.i18n || '',
  }))
}

function initialSelectValue(options, value) {
  const text = value === undefined || value === null ? '' : String(value)
  if (options.some((option) => option.value === text)) return text
  if (text === '' && options.length) return options[0].value
  return ''
}

function positionSelectMenu(menu, control) {
  const rect = control.getBoundingClientRect()
  const bounds = menu.getBoundingClientRect()
  const gap = 4
  const edge = 8
  let left = rect.left
  if (left + bounds.width > window.innerWidth - edge) left = Math.max(edge, rect.right - bounds.width)
  let top = rect.bottom + gap
  if (top + bounds.height > window.innerHeight - edge) top = Math.max(edge, rect.top - bounds.height - gap)
  menu.style.left = left + 'px'
  menu.style.top = top + 'px'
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
  return makeButton(label, { size: 'mini', className, onClick: action })
}

// toggleSwitch turns an entity on or off. The aria state and the label move
// together, so no view has to render its own on/off pair.
export function toggleSwitch(checked, onChange) {
  const button = el('button', 'toggle')
  button.type = 'button'
  let on = !!checked
  const paint = () => {
    button.textContent = on ? t('common.on') : t('common.off')
    button.classList.toggle('on', on)
    button.setAttribute('aria-pressed', on ? 'true' : 'false')
  }
  button.addEventListener('click', () => {
    on = !on
    paint()
    if (onChange) onChange(on)
  })
  button.set = (value) => {
    on = !!value
    paint()
  }
  paint()
  return button
}

// dataTable is the only table builder. compact trims the row height, align
// marks column indexes that hold numbers.
export function dataTable(headers, { compact = false, align = [] } = {}) {
  const table = grid(headers)
  table.classList.add('stackable')
  if (compact) table.classList.add('compact')
  const head = table.querySelector('thead tr')
  if (head) {
    align.forEach((mode, index) => {
      if (mode === 'num' && head.children[index]) head.children[index].classList.add('num')
    })
  }
  return table
}

// armConfirm guards a destructive control with one extra press. The first
// click relabels it, the second lets the caller's handler run. Any other
// action, a blur or Escape disarms it.
export function armConfirm(button, { labelKey, confirmKey, ms = 3000 } = {}) {
  const idle = labelKey ? t(labelKey) : button.textContent
  const confirm = t(confirmKey)
  let timer = null
  let armed = false
  const reset = () => {
    armed = false
    if (timer) {
      clearTimeout(timer)
      timer = null
    }
    button.textContent = idle
    button.classList.remove('armed')
    button.removeAttribute('data-armed')
  }
  button.textContent = idle
  button.addEventListener('click', (event) => {
    if (armed) {
      reset()
      return
    }
    event.preventDefault()
    event.stopImmediatePropagation()
    armed = true
    button.textContent = confirm
    button.classList.add('armed')
    button.dataset.armed = 'true'
    timer = setTimeout(reset, ms)
  }, true)
  button.addEventListener('blur', reset)
  button.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') reset()
  })
  return reset
}

let mountedActionMenu = null

let mountedActionMenuToggle = null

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

function openActionMenu(toggle, items) {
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

function closeActionMenu(refocus) {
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

function onActionMenuOutside(event) {
  if (!mountedActionMenu) return
  if (mountedActionMenu.contains(event.target)) return
  if (mountedActionMenuToggle && mountedActionMenuToggle.contains(event.target)) return
  closeActionMenu(false)
}

function onActionMenuKey(event) {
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

function onActionMenuClose() {
  closeActionMenu(false)
}

function positionActionMenu(menu, toggle) {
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

function showNoticeMessage(section, message, isError) {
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
  node.setAttribute('role', isError ? 'alert' : 'status')
  node.setAttribute('aria-live', isError ? 'assertive' : 'polite')
  node.hidden = false
  if (noticeTimers[section]) clearTimeout(noticeTimers[section])
  if (!isError) {
    noticeTimers[section] = setTimeout(() => {
      node.hidden = true
    }, 4000)
  }
}

// apiErrorText prefers a translated code, then the server message; store
// prefixes are stripped so the text stays readable.
export function apiErrorText(result, fallbackKey) {
  if (result && result.timeout) return t('errors.timeout')
  if (result && result.network) return t('errors.network')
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
    node.setAttribute('aria-live', 'polite')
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

// statusLine reports the outcome of one settings panel. Each panel owns its
// timer, a success clears itself, and an error stays until the next attempt so
// the operator can read it.
const statusLineTimers = new Map()

export function statusLine(id, key, { tone = 'ok', vars } = {}) {
  const node = $(id)
  if (!node) return
  const timer = statusLineTimers.get(id)
  if (timer) {
    clearTimeout(timer)
    statusLineTimers.delete(id)
  }
  if (!key) {
    node.hidden = true
    node.textContent = ''
    return
  }
  node.textContent = t(key, vars)
  node.hidden = false
  node.classList.toggle('error', tone === 'bad')
  node.setAttribute('role', 'status')
  if (!node.hasAttribute('aria-live')) node.setAttribute('aria-live', 'polite')
  if (tone === 'bad') return
  statusLineTimers.set(id, setTimeout(() => {
    node.hidden = true
    statusLineTimers.delete(id)
  }, 4000))
}

// Formatters keep units in one place, so a view never glues them on by hand.

export function formatMoney(value, currency, digits = 2) {
  const amount = Number(value)
  const text = Number.isFinite(amount) ? amount.toFixed(digits) : (0).toFixed(digits)
  return currency ? text + ' ' + currency : text
}

export function formatMs(value) {
  const ms = Number(value)
  if (!Number.isFinite(ms) || ms <= 0) return '0 ms'
  if (ms < 1000) return Math.round(ms) + ' ms'
  return (ms / 1000).toFixed(2) + ' s'
}

export function formatPercent(value, digits = 0) {
  const amount = Number(value)
  if (!Number.isFinite(amount)) return '0%'
  return amount.toFixed(digits) + '%'
}

export function joinParts(parts, separator = ', ') {
  return parts
    .filter((part) => part !== null && part !== undefined && part !== '')
    .join(separator)
}
