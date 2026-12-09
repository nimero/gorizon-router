const lang = () => (document.documentElement.lang === 'en' ? 'en' : 'ru')
const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)')

// The hero diagram replays how one combo reacts to real events. Provider names
// and quota counts are illustrative; the behaviour matches the router.
const topology = [
  {
    mode: { ru: 'баланс квот', en: 'quota balance' }, tone: 'ok',
    n1: { box: 'ok', status: 'ACTIVE', statusTone: 'ok', quota: '5h: 12 / 45', bar: 0.27, barTone: '', pulse: 1 },
    n2: { pulse: 1 },
    n3: { box: '', status: 'STANDBY', statusTone: 'warn', pulse: 0.15 },
    event: { ru: 'ROUTE /v1/chat → CLAUDE SUB #1 · ключ по кругу, прокси закреплён', en: 'ROUTE /v1/chat → CLAUDE SUB #1 · round robin key, pinned proxy' },
  },
  {
    mode: { ru: '429 · пауза', en: '429 · cooldown' }, tone: 'warn',
    n1: { box: 'bad', status: 'COOLDOWN', statusTone: 'bad', quota: 'Retry-After 14m', bar: 1, barTone: 'bad', pulse: 0 },
    n2: { pulse: 1 },
    n3: { box: 'ok', status: 'FALLBACK', statusTone: 'ok', pulse: 1 },
    event: { ru: '429 от CLAUDE SUB #1 → ключ на паузе до Retry-After, запрос ушёл дальше по комбо', en: '429 from CLAUDE SUB #1 → key paused until Retry-After, request moved down the combo' },
  },
  {
    mode: { ru: 'кэш', en: 'cache hit' }, tone: 'accent',
    n1: { box: 'bad', status: 'COOLDOWN', statusTone: 'bad', quota: 'reset in 13m', bar: 1, barTone: 'bad', pulse: 0 },
    n2: { pulse: 0.15 },
    n3: { box: '', status: 'STANDBY', statusTone: 'warn', pulse: 0.15 },
    event: { ru: 'CACHE HIT · тот же запрос при temperature 0 → ответ из SQLite, провайдер не вызывался', en: 'CACHE HIT · same request at temperature 0 → answer from SQLite, no provider call' },
  },
  {
    mode: { ru: 'окно сброшено', en: 'window reset' }, tone: 'ok',
    n1: { box: 'ok', status: 'ACTIVE', statusTone: 'ok', quota: '5h: 0 / 45', bar: 0.02, barTone: '', pulse: 1 },
    n2: { pulse: 1 },
    n3: { box: '', status: 'STANDBY', statusTone: 'warn', pulse: 0.15 },
    event: { ru: 'Пауза истекла → CLAUDE SUB #1 вернулся в ротацию', en: 'Cooldown over → CLAUDE SUB #1 is back in rotation' },
  },
]

let topoStep = 0
function paintTopology(log = true) {
  const state = topology[topoStep % topology.length]
  const $ = (id) => document.getElementById(id)
  if (!$('topo-mode')) return
  $('topo-mode').textContent = state.mode[lang()]
  $('topo-mode').className = 'chip ' + state.tone
  $('n1-box').setAttribute('class', 'box ' + state.n1.box)
  $('n1-status').textContent = state.n1.status
  $('n1-status').setAttribute('class', 't ' + state.n1.statusTone)
  $('n1-quota').textContent = state.n1.quota
  $('n1-bar').setAttribute('width', String(Math.round(138 * state.n1.bar)))
  $('n1-bar').setAttribute('class', 'bar ' + state.n1.barTone)
  $('n3-box').setAttribute('class', 'box ' + state.n3.box)
  $('n3-status').textContent = state.n3.status
  $('n3-status').setAttribute('class', 't ' + state.n3.statusTone)
  $('p1').style.opacity = state.n1.pulse
  $('p2').style.opacity = state.n2.pulse
  $('p3').style.opacity = state.n3.pulse
  showEvent(state, log)
}

let shownState = null
function showEvent(state, animate) {
  shownState = state
  const line = document.getElementById('topo-event')
  if (!line) return
  const write = () => {
    const clock = new Intl.DateTimeFormat(lang() === 'ru' ? 'ru-RU' : 'en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    document.getElementById('topo-time').textContent = clock.format(new Date())
    document.getElementById('topo-text').textContent = state.event[lang()]
    line.className = 'event-line ' + (state.tone === 'accent' ? 'ok' : state.tone)
  }
  if (!animate || reduceMotion.matches) {
    write()
    return
  }
  line.classList.add('swap')
  setTimeout(write, 250)
}

let topoTimer = null
function startTopology() {
  paintTopology()
  clearInterval(topoTimer)
  if (reduceMotion.matches) return
  topoTimer = setInterval(() => { topoStep++; paintTopology() }, 3400)
}

// Simulator steps describe what the router does for each case; the numbers
// in the headline are measured (docs/BENCHMARK.md) or come from the request itself.
const scenarios = {
  normal: {
    headline: { ru: 'накладные расходы Gorizon: 0.03 мс p50', en: 'Gorizon overhead: 0.03 ms p50' },
    badge: { text: 'PROXY: NL-SOCKS5 OK', tone: 'ok' },
    acc: [['12 / 45', 27, ''], ['31 / 45', 69, ''], ['$14.20', 100, 'accent']],
    steps: [
      ['ok', { ru: '[AUTH] ключ <code>sk-grzn-…</code> найден по хешу, модель разрешена, бюджет есть', en: '[AUTH] key <code>sk-grzn-…</code> found by hash, model allowed, budget left' }],
      ['ok', { ru: '[COMBO] <code>coding</code> → цель 1 из 3, стратегия fallback', en: '[COMBO] <code>coding</code> → target 1 of 3, fallback strategy' }],
      ['ok', { ru: '[KEY] круговая ротация выбрала <code>acc-01</code>, в окне 5 часов осталось 33 запроса', en: '[KEY] round robin picked <code>acc-01</code>, 33 requests left in the 5h window' }],
      ['ok', { ru: '[PROXY] закреплённый прокси <code>socks5://nl-04</code> жив', en: '[PROXY] pinned proxy <code>socks5://nl-04</code> is alive' }],
      ['result ok', { ru: '[RESULT] 200 · поток идёт клиенту чанк за чанком, токены и стоимость пишутся в фоне', en: '[RESULT] 200 · the stream reaches the client chunk by chunk, tokens and cost are logged in the background' }],
    ],
  },
  rate_limit: {
    headline: { ru: 'X-Gorizon-Attempts: 3', en: 'X-Gorizon-Attempts: 3' },
    badge: { text: 'PROXY: NL-SOCKS5 OK', tone: 'ok' },
    acc: [['COOLDOWN 14m', 100, 'bad'], ['COOLDOWN 28m', 100, 'bad'], ['$14.18', 98, '']],
    steps: [
      ['warn', { ru: '[KEY] <code>acc-01</code> → 429, <code>Retry-After: 840</code>', en: '[KEY] <code>acc-01</code> → 429, <code>Retry-After: 840</code>' }],
      ['bad', { ru: '[COOLDOWN] <code>acc-01</code> на паузе 14 минут, повтор с <code>acc-02</code> → тоже 429', en: '[COOLDOWN] <code>acc-01</code> paused for 14 minutes, retry with <code>acc-02</code> → also 429' }],
      ['warn', { ru: '[COMBO] у провайдера не осталось готовых ключей → цель 2: <code>deepseek-chat</code>', en: '[COMBO] no ready keys left at the provider → target 2: <code>deepseek-chat</code>' }],
      ['ok', { ru: '[UPSTREAM] DeepSeek ответил 200, клиентское соединение не рвалось', en: '[UPSTREAM] DeepSeek answered 200; the client connection never dropped' }],
      ['result ok', { ru: '[RESULT] клиент получил один ответ 200 и не видел ни одного 429', en: '[RESULT] the client got one 200 and saw no 429 at all' }],
    ],
  },
  cache_hit: {
    headline: { ru: 'X-Gorizon-Cache: hit · стоимость 0', en: 'X-Gorizon-Cache: hit · cost 0' },
    badge: { text: 'UPSTREAM: SKIPPED', tone: 'warn' },
    acc: [['12 / 45', 27, ''], ['31 / 45', 69, ''], ['$14.20', 100, 'accent']],
    steps: [
      ['ok', { ru: '[CACHE] temperature 0 и без <code>stream</code> → ответ можно кэшировать', en: '[CACHE] temperature 0 and no <code>stream</code> → the answer is cacheable' }],
      ['ok', { ru: '[CACHE] SHA-256 нормализованного тела найден в <code>response_cache</code>', en: '[CACHE] SHA-256 of the normalized body found in <code>response_cache</code>' }],
      ['ok', { ru: '[QUOTA] ни провайдер, ни окна подписок не тронуты', en: '[QUOTA] neither the provider nor any subscription window was touched' }],
      ['warn', { ru: '[NOTE] потоковые запросы идут мимо кэша', en: '[NOTE] streamed requests always bypass the cache' }],
      ['result ok', { ru: '[RESULT] 200 из SQLite, в заголовке <code>X-Gorizon-Cache: hit</code>', en: '[RESULT] 200 from SQLite, marked <code>X-Gorizon-Cache: hit</code>' }],
    ],
  },
  kill_switch: {
    headline: { ru: 'прямой выход заблокирован', en: 'direct exit blocked' },
    badge: { text: 'PROXIES: 0 / 4 ALIVE', tone: 'bad' },
    acc: [['LOCKED', 27, 'warn'], ['LOCKED', 69, 'warn'], ['$14.20', 100, 'accent']],
    steps: [
      ['bad', { ru: '[HEALTH] проверка пула <code>eu-residential</code>: живых прокси 0 из 4', en: '[HEALTH] pool <code>eu-residential</code> check: 0 of 4 proxies alive' }],
      ['warn', { ru: '[POLICY] у провайдера включён kill switch', en: '[POLICY] the provider has the kill switch on' }],
      ['bad', { ru: '[BLOCK] выход с IP сервера запрещён, запрос к провайдеру не отправлен', en: '[BLOCK] leaving from the server IP is forbidden; nothing is sent upstream' }],
      ['ok', { ru: '[SAFE] подписка не увидит смены страны и адреса', en: '[SAFE] the subscription never sees a country or address change' }],
      ['result bad', { ru: '[RESULT] 503 <code>proxy_pool_exhausted</code>', en: '[RESULT] 503 <code>proxy_pool_exhausted</code>' }],
    ],
  },
}

let currentScenario = 'normal'
function runScenario(name) {
  const data = scenarios[name]
  if (!data) return
  currentScenario = name
  for (const btn of document.querySelectorAll('.sim-btn')) btn.setAttribute('aria-pressed', String(btn.dataset.scenario === name))
  document.getElementById('sim-headline').textContent = data.headline[lang()]
  const badge = document.getElementById('sim-badge')
  badge.textContent = data.badge.text
  badge.className = 'chip ' + data.badge.tone
  data.acc.forEach(([label, width, tone], i) => {
    document.getElementById(`acc${i + 1}-label`).textContent = label
    const bar = document.getElementById(`acc${i + 1}-bar`)
    bar.style.width = width + '%'
    bar.className = tone
  })
  const trace = document.getElementById('sim-trace')
  trace.textContent = ''
  data.steps.forEach(([cls, text], i) => {
    const row = document.createElement('div')
    row.className = cls
    row.style.animationDelay = (i * 0.12) + 's'
    const span = document.createElement('span')
    span.innerHTML = text[lang()]
    row.append(span)
    trace.append(row)
  })
}

for (const btn of document.querySelectorAll('.sim-btn')) btn.addEventListener('click', () => runScenario(btn.dataset.scenario))
document.getElementById('sim-reset')?.addEventListener('click', () => runScenario('normal'))
for (const btn of document.querySelectorAll('[data-set-lang]')) btn.addEventListener('click', () => { paintTopology(false); runScenario(currentScenario); renderBench() })
reduceMotion.addEventListener('change', startTopology)

startTopology()
runScenario('normal')

// Numbers from docs/BENCHMARK.md. Lower is better except where 'higher' is set.
const bench = {
  latency: [
    { label: { ru: 'Ответ, один клиент', en: 'Answer, one client' }, base: 2.59, unit: 'ms', values: [2.62, 8.02, 20.35] },
    { label: { ru: 'Первый токен в стриме', en: 'First streamed token' }, base: 2.85, unit: 'ms', values: [3.19, 8.60, 23.03] },
    { label: { ru: 'GET /v1/models', en: 'GET /v1/models' }, base: 0.31, unit: 'ms', values: [0.34, 286, 10.28] },
  ],
  load: [
    { label: { ru: 'RPS без стрима, 50 клиентов', en: 'RPS, non-stream, 50 clients' }, base: 21887, unit: '', values: [13408, 244, 62], higher: true },
    { label: { ru: 'p99 без стрима, 50 клиентов', en: 'p99, non-stream, 50 clients' }, base: 3.18, unit: 'ms', values: [6.52, 291, 866] },
    { label: { ru: 'Первый токен p99, 200 стримов', en: 'First token p99, 200 streams' }, base: 3.39, unit: 'ms', values: [5.58, 683, 9953] },
  ],
  memory: [
    { label: { ru: 'После старта', en: 'After start' }, unit: 'MB', values: [15, 97, 449] },
    { label: { ru: 'Пик под нагрузкой', en: 'Peak under load' }, unit: 'MB', values: [79, 521, 534] },
  ],
}
const gateways = ['Gorizon', '9router', 'LiteLLM']
let benchTab = 'latency'

const fmt = (n) => new Intl.NumberFormat(lang() === 'ru' ? 'ru-RU' : 'en-US', { maximumFractionDigits: n < 10 ? 2 : n < 100 ? 1 : 0 }).format(n)

// Values span four orders of magnitude, so bars use a log scale; otherwise
// Gorizon's bar would be a single invisible pixel next to LiteLLM.
function barWidth(value, row) {
  const max = Math.max(...row.values)
  if (row.higher) return Math.max(2, (value / max) * 100)
  const min = Math.min(...row.values) / 2
  return Math.max(3, (Math.log(value / min) / Math.log(max / min)) * 100)
}

function ratioText(row, index) {
  const ours = row.values[0]
  const other = row.values[index]
  if (index === 0) {
    if (row.base === undefined) return ''
    const diff = ours - row.base
    if (row.higher) return lang() === 'ru' ? 'напрямую ' + fmt(row.base) : 'direct ' + fmt(row.base)
    return (lang() === 'ru' ? '+' + fmt(diff) + ' мс к прямому вызову' : '+' + fmt(diff) + ' ms over a direct call')
  }
  const times = row.higher ? ours / other : other / ours
  const word = row.higher
    ? (lang() === 'ru' ? 'меньше, чем у Gorizon' : 'less than Gorizon')
    : row.unit === 'MB'
      ? (lang() === 'ru' ? 'больше, чем у Gorizon' : 'more than Gorizon')
      : (lang() === 'ru' ? 'медленнее Gorizon' : 'slower than Gorizon')
  return (lang() === 'ru' ? 'в ' + fmt(times) + ' раза ' : fmt(times) + '× ') + word
}

function renderBench() {
  const body = document.getElementById('bench-rows')
  if (!body) return
  body.textContent = ''
  for (const btn of document.querySelectorAll('[data-bench]')) btn.setAttribute('aria-selected', String(btn.dataset.bench === benchTab))
  for (const row of bench[benchTab]) {
    const tr = document.createElement('tr')
    const head = document.createElement('td')
    head.textContent = row.label[lang()]
    const hint = document.createElement('small')
    hint.textContent = row.higher ? (lang() === 'ru' ? 'больше лучше' : 'higher is better') : (lang() === 'ru' ? 'меньше лучше' : 'lower is better')
    head.append(hint)
    tr.append(head)
    row.values.forEach((value, i) => {
      const td = document.createElement('td')
      td.className = 'cell' + (i === 0 ? ' ours' : '')
      td.tabIndex = 0
      const strong = document.createElement('b')
      strong.textContent = fmt(value) + (row.unit ? ' ' + row.unit : '')
      const note = document.createElement('em')
      note.textContent = ratioText(row, i)
      const meter = document.createElement('div')
      meter.className = 'meter'
      const fill = document.createElement('i')
      meter.append(fill)
      td.append(strong, note, meter)
      const describe = () => {
        document.getElementById('bench-hint').innerHTML = '<b>' + gateways[i] + '</b> · ' + row.label[lang()] + ': ' + strong.textContent + (i === 0 ? '' : ' · ' + ratioText(row, i))
      }
      td.addEventListener('mouseenter', describe)
      td.addEventListener('focus', describe)
      tr.append(td)
      requestAnimationFrame(() => requestAnimationFrame(() => { fill.style.width = barWidth(value, row) + '%' }))
    })
    body.append(tr)
  }
  document.getElementById('bench-hint').textContent = lang() === 'ru' ? 'Наведите на значение, чтобы сравнить.' : 'Hover a value to compare.'
}

for (const btn of document.querySelectorAll('[data-bench]')) btn.addEventListener('click', () => { benchTab = btn.dataset.bench; renderBench() })
renderBench()
