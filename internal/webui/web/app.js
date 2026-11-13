(() => {
  'use strict'

  const messages = {
    en: {
      'app.title': 'GORIZON ADMIN',
      'auth.password': 'ADMIN PASSWORD',
      'auth.signIn': 'SIGN IN',
      'auth.invalid': 'INVALID PASSWORD',
      'auth.tooMany': 'TOO MANY ATTEMPTS. WAIT AND RETRY.',
      'auth.disabled': 'ADMIN LOGIN IS DISABLED IN SETTINGS',
      'auth.requestFailed': 'LOGIN REQUEST FAILED. CHECK THE ROUTER AND RETRY.',
      'auth.hint': 'Credentials live in settings: admin_password_hash, admin_jwt_secret.',
      'top.stream': 'STREAM',
      'top.proxies': 'PROXIES',
      'top.models': 'MODELS',
      'top.uptime': 'UPTIME',
      'top.live': 'LIVE',
      'top.offline': 'OFFLINE',
      'top.light': 'LIGHT',
      'top.dark': 'DARK',
      'top.exit': 'EXIT',
      'nav.ariaLabel': 'Sections',
      'nav.overview': '01. OVERVIEW & QUOTAS',
      'nav.logs': '02. LIVE LOGS & HISTORY',
      'nav.providers': '03. PROVIDERS & KEYS',
      'nav.combos': '04. SMART COMBOS',
      'nav.clientKeys': '05. CLIENT KEYS',
      'nav.proxies': '06. PROXY POOLS',
      'nav.settings': '07. SETTINGS',
      'common.refresh': 'REFRESH',
      'common.apply': 'APPLY',
      'common.reset': 'RESET',
      'common.resetShort': 'RESET',
      'common.retry': 'RETRY',
      'common.unlimited': 'UNLIMITED',
      'common.actions': 'ACTIONS',
      'common.status': 'STATUS',
      'common.runtime': 'RUNTIME',
      'status.active': 'ACTIVE [OK]',
      'status.cooldown': 'COOLDOWN [429]',
      'status.exhausted': 'EXHAUSTED [DEAD]',
      'status.disabled': 'DISABLED [OFF]',
      'status.enabled': 'ENABLED',
      'status.off': 'DISABLED',
      'status.clientActive': 'ACTIVE',
      'status.clientDisabled': 'DISABLED',
      'status.unknown': 'UNKNOWN',
      'status.cacheOn': 'CACHE ON',
      'status.cacheOff': 'CACHE OFF',
      'reset.never': 'NEVER',
      'reset.daily': 'DAILY',
      'reset.monthly': 'MONTHLY',
      'overview.title': 'OVERVIEW & QUOTAS',
      'overview.modelsCache': 'MODELS CACHE',
      'overview.modelsCacheNote': 'Loaded from the in-memory snapshot.',
      'overview.combos': 'COMBOS',
      'overview.combosNote': 'Virtual models routed across providers.',
      'overview.activeProxies': 'ACTIVE PROXIES',
      'overview.activeProxiesNote': 'Live TCP health checks, not configured rows.',
      'overview.processRss': 'PROCESS RSS',
      'overview.processRssNote': 'Go process memory, live.',
      'overview.quotasTitle': 'RUNTIME QUOTAS',
      'overview.quotasNote': 'Rolling windows and upstream readings from memory. Values reset on restart.',
      'overview.quotasLoading': 'Loading runtime quotas...',
      'overview.quotasError': 'Could not load runtime quotas. Check the router logs and refresh again.',
      'overview.quotasEmpty': 'No provider keys configured. Add a key to see its quota window here.',
      'overview.telemetryError': 'Telemetry unavailable. The router did not answer /admin/status; retrying every 5 seconds.',
      'logs.title': 'LIVE LOGS & HISTORY',
      'logs.live': 'LIVE',
      'logs.history': 'HISTORY',
      'logs.liveNote': 'Newest first. The stream keeps the last 200 rows in this view.',
      'logs.historyNote': 'Newest first from request_logs. Retention: 7 days.',
      'logs.time': 'TIME',
      'logs.status': 'STATUS',
      'logs.clientKey': 'CLIENT KEY',
      'logs.model': 'MODEL',
      'logs.providerKey': 'PROVIDER KEY',
      'logs.modality': 'MODALITY',
      'logs.ttftTotal': 'TTFT / TOTAL',
      'logs.tokens': 'TOKENS',
      'logs.cost': 'COST',
      'logs.cacheHit': 'CACHE HIT',
      'logs.liveEmpty': 'No requests yet. Send a request through the router to see it here.',
      'logs.historyLoading': 'Loading request history...',
      'logs.historyError': 'Could not load request history. Check the router logs and apply again.',
      'logs.historyEmpty': 'No logs yet. Requests appear here after the writer flushes them.',
      'logs.historyFilteredEmpty': 'No requests match these filters. Clear one and apply again.',
      'filters.model': 'MODEL',
      'filters.status': 'STATUS',
      'filters.clientKey': 'CLIENT KEY ID',
      'filters.providerKey': 'PROVIDER KEY ID',
      'filters.cacheOnly': 'CACHE HIT ONLY',
      'filters.limit': 'LIMIT',
      'providers.title': 'PROVIDERS & KEYS',
      'providers.note': 'Read-only view. Key reset is live; full CRUD comes next.',
      'providers.loading': 'Loading providers and key pools...',
      'providers.error': 'Could not load providers. Check the router logs and open the section again.',
      'providers.empty': 'No providers configured. Add rows to the providers table to see them here.',
      'providers.strictIpLock': 'STRICT IP LOCK',
      'providers.rotation': 'ROTATION: {value}',
      'providers.models': 'MODELS: {value}',
      'providers.pool': 'POOL: {value}',
      'providers.direct': 'DIRECT',
      'providers.noKeys': 'No keys configured for this provider.',
      'providers.key': 'KEY',
      'providers.hint': 'HINT',
      'providers.weight': 'WEIGHT',
      'providers.cooldown': 'COOLDOWN',
      'providers.stickyProxy': 'STICKY',
      'providers.lastUsed': 'LAST USED',
      'providers.modelsCount': 'MODELS [{count}]',
      'providers.noModels': 'No models configured for this provider.',
      'models.model': 'MODEL',
      'models.alias': 'ALIAS',
      'models.modality': 'MODALITY',
      'models.input': 'INPUT',
      'models.output': 'OUTPUT',
      'models.context': 'CONTEXT',
      'models.state': 'STATE',
      'combos.title': 'SMART COMBOS',
      'combos.note': 'Read-only pipeline view. Reordering and weights arrive with the write API.',
      'combos.loading': 'Loading combo pipelines...',
      'combos.error': 'Could not load combos. Check the router logs and open the section again.',
      'combos.empty': 'No combos configured. Create a combo row to route one model across providers.',
      'combos.targets': '{count} TARGET(S)',
      'combos.context': 'CONTEXT > {value}',
      'combos.long': 'LONG: {value}',
      'combos.image': 'IMAGE: {value}',
      'combos.noTargets': 'This combo has no targets. Add targets_json rows to route it.',
      'combos.weight': 'WEIGHT {value}',
      'combos.nextOn': 'NEXT ON 5xx / TIMEOUT > 3s',
      'combos.strategy.fallback': 'FALLBACK',
      'combos.strategy.weighted_round_robin': 'WEIGHTED RR',
      'combos.strategy.least_latency': 'LEAST LATENCY',
      'combos.strategy.cheapest_first': 'CHEAPEST FIRST',
      'combos.strategy.conditional': 'CONDITIONAL',
      'clientKeys.title': 'CLIENT KEYS',
      'clientKeys.note': 'Read-only. New sk-grzn keys and budget edits use the admin API added next.',
      'clientKeys.loading': 'Loading client keys...',
      'clientKeys.error': 'Could not load client keys. Check the router logs and open the section again.',
      'clientKeys.empty': 'No client keys configured. Create one to let a client call the router.',
      'clientKeys.client': 'CLIENT',
      'clientKeys.limits': 'RPM / TPM',
      'clientKeys.budget': 'BUDGET',
      'clientKeys.reset': 'RESET',
      'clientKeys.models': 'MODELS',
      'clientKeys.flags': 'FLAGS',
      'clientKeys.allModels': 'ALL',
      'clientKeys.modelsCount': 'MODELS: {count}',
      'clientKeys.budgetLabel': '{used} / {limit} ({percent}%)',
      'clientKeys.budgetAria': 'Budget used for {name}',
      'proxies.title': 'PROXY POOLS',
      'proxies.note': 'Health is a live TCP dial. Pool health_check_url is not used yet.',
      'proxies.loading': 'Loading proxy pools...',
      'proxies.error': 'Could not load proxy pools. Check the router logs and open the section again.',
      'proxies.empty': 'No proxy pools configured. Add a pool and proxies to route traffic through fixed IPs.',
      'proxies.id': 'ID',
      'proxies.protocol': 'PROTOCOL',
      'proxies.endpoint': 'ENDPOINT',
      'proxies.live': 'LIVE',
      'proxies.latency': 'LATENCY',
      'proxies.lastCheck': 'LAST CHECK',
      'proxies.alive': 'ALIVE',
      'proxies.dead': 'DEAD',
      'proxies.noHealthUrl': 'NO HEALTH CHECK URL',
      'proxies.strategy': 'STRATEGY: {value}',
      'proxies.interval': 'INTERVAL: {value}s',
      'proxies.noProxies': 'No proxies in this pool. Add rows to the proxies table.',
      'settings.title': 'SETTINGS',
      'settings.note': 'Secrets are redacted on the server before they reach this page.',
      'settings.loading': 'Loading settings...',
      'settings.error': 'Could not load settings. Check the router logs and open the section again.',
      'settings.empty': 'No settings rows yet. Admin login and currency stay disabled until configured.',
      'settings.key': 'KEY',
      'settings.value': 'VALUE',
      'settings.redacted': '[redacted]',
      'settings.languageTitle': 'INTERFACE LANGUAGE',
      'settings.languageNote': 'Stored in settings["ui_language"] and applied to every admin session.',
      'settings.languageSaved': 'Language saved.',
      'settings.languageError': 'Could not save the language. Check the router logs.',
      'quotas.requests': 'REQUESTS',
      'quotas.tokens': 'TOKENS',
      'quotas.windowResets': 'WINDOW RESETS IN {value}',
      'quotas.windowEmpty': 'WINDOW EMPTY',
      'quotas.noRule': 'NO LOCAL WINDOW RULE',
      'quotas.balance': 'BALANCE {value} {currency}',
      'quotas.requestsLeft': 'REQUESTS LEFT: {value}',
      'quotas.requestsLeftLimit': 'REQUESTS LEFT: {value} / {limit}',
      'quotas.tokensLeft': 'TOKENS LEFT: {value}',
      'quotas.tokensLeftLimit': 'TOKENS LEFT: {value} / {limit}',
      'quotas.upstreamReset': 'UPSTREAM RESET IN {value}',
      'quotas.noUpstream': 'NO UPSTREAM READING',
      'quotas.observed': 'OBSERVED {value}',
      'quotas.ariaUsed': '{label} used',
      'time.ready': 'READY',
      'time.sec': 's',
      'time.min': 'm',
      'time.hour': 'h',
      'time.ms': 'ms',
      'footer.stream': 'STREAM',
      'footer.uptime': 'UPTIME',
    },
    ru: {
      'app.title': 'GORIZON АДМИН',
      'auth.password': 'ПАРОЛЬ АДМИНИСТРАТОРА',
      'auth.signIn': 'ВОЙТИ',
      'auth.invalid': 'НЕВЕРНЫЙ ПАРОЛЬ',
      'auth.tooMany': 'СЛИШКОМ МНОГО ПОПЫТОК. ПОДОЖДИТЕ И ПОВТОРИТЕ.',
      'auth.disabled': 'ВХОД ОТКЛЮЧЕН В НАСТРОЙКАХ',
      'auth.requestFailed': 'НЕ УДАЛОСЬ ВЫПОЛНИТЬ ВХОД. ПРОВЕРЬТЕ РОУТЕР И ПОВТОРИТЕ.',
      'auth.hint': 'Данные входа: admin_password_hash, admin_jwt_secret.',
      'top.stream': 'ПОТОК',
      'top.proxies': 'ПРОКСИ',
      'top.models': 'МОДЕЛИ',
      'top.uptime': 'АПТАЙМ',
      'top.live': 'АКТИВЕН',
      'top.offline': 'НЕТ СВЯЗИ',
      'top.light': 'СВЕТЛАЯ',
      'top.dark': 'ТЁМНАЯ',
      'top.exit': 'ВЫХОД',
      'nav.ariaLabel': 'Разделы',
      'nav.overview': '01. ОБЗОР И КВОТЫ',
      'nav.logs': '02. ЛОГИ И ИСТОРИЯ',
      'nav.providers': '03. ПРОВАЙДЕРЫ И КЛЮЧИ',
      'nav.combos': '04. УМНЫЕ КОМБО',
      'nav.clientKeys': '05. КЛИЕНТСКИЕ КЛЮЧИ',
      'nav.proxies': '06. ПРОКСИ-ПУЛЫ',
      'nav.settings': '07. НАСТРОЙКИ',
      'common.refresh': 'ОБНОВИТЬ',
      'common.apply': 'ПРИМЕНИТЬ',
      'common.reset': 'СБРОСИТЬ',
      'common.resetShort': 'СБРОС',
      'common.retry': 'ПОВТОР',
      'common.unlimited': 'БЕЗ ЛИМИТА',
      'common.actions': 'ДЕЙСТВИЯ',
      'common.status': 'СТАТУС',
      'common.runtime': 'RUNTIME',
      'status.active': 'АКТИВЕН [OK]',
      'status.cooldown': 'ПАУЗА [429]',
      'status.exhausted': 'МЁРТВ [DEAD]',
      'status.disabled': 'ВЫКЛ [OFF]',
      'status.enabled': 'ВКЛЮЧЕН',
      'status.off': 'ОТКЛЮЧЕН',
      'status.clientActive': 'АКТИВЕН',
      'status.clientDisabled': 'ОТКЛЮЧЕН',
      'status.unknown': 'НЕИЗВЕСТНО',
      'status.cacheOn': 'КЭШ ВКЛ',
      'status.cacheOff': 'КЭШ ВЫКЛ',
      'reset.never': 'НИКОГДА',
      'reset.daily': 'ЕЖЕДНЕВНО',
      'reset.monthly': 'ЕЖЕМЕСЯЧНО',
      'overview.title': 'ОБЗОР И КВОТЫ',
      'overview.modelsCache': 'КЭШ МОДЕЛЕЙ',
      'overview.modelsCacheNote': 'Загружен из снимка в памяти.',
      'overview.combos': 'КОМБО',
      'overview.combosNote': 'Виртуальные модели с маршрутизацией по провайдерам.',
      'overview.activeProxies': 'АКТИВНЫЕ ПРОКСИ',
      'overview.activeProxiesNote': 'Живые TCP-проверки, а не строки конфигурации.',
      'overview.processRss': 'ПАМЯТЬ ПРОЦЕССА',
      'overview.processRssNote': 'Память Go-процесса в реальном времени.',
      'overview.quotasTitle': 'КВОТЫ RUNTIME',
      'overview.quotasNote': 'Окна и upstream из памяти. Сброс при рестарте.',
      'overview.quotasLoading': 'Загрузка квот runtime...',
      'overview.quotasError': 'Не удалось загрузить квоты. Проверьте логи и обновите снова.',
      'overview.quotasEmpty': 'Нет ключей провайдеров. Добавьте ключ.',
      'overview.telemetryError': 'Телеметрия недоступна. /admin/status не ответил; повтор через 5 секунд.',
      'logs.title': 'ЛОГИ И ИСТОРИЯ',
      'logs.live': 'ОНЛАЙН',
      'logs.history': 'ИСТОРИЯ',
      'logs.liveNote': 'Новые сверху. В потоке последние 200 строк.',
      'logs.historyNote': 'Новые сверху из request_logs. Хранение: 7 дней.',
      'logs.time': 'ВРЕМЯ',
      'logs.status': 'СТАТУС',
      'logs.clientKey': 'КЛИЕНТСКИЙ КЛЮЧ',
      'logs.model': 'МОДЕЛЬ',
      'logs.providerKey': 'КЛЮЧ ПРОВАЙДЕРА',
      'logs.modality': 'МОДАЛЬНОСТЬ',
      'logs.ttftTotal': 'TTFT / ВСЕГО',
      'logs.tokens': 'ТОКЕНЫ',
      'logs.cost': 'СТОИМОСТЬ',
      'logs.cacheHit': 'ИЗ КЭША',
      'logs.liveEmpty': 'Запросов пока нет. Отправьте запрос через роутер.',
      'logs.historyLoading': 'Загрузка истории запросов...',
      'logs.historyError': 'Не удалось загрузить историю. Проверьте логи и примените снова.',
      'logs.historyEmpty': 'Логов пока нет. Запросы появятся после записи в БД.',
      'logs.historyFilteredEmpty': 'Нет запросов по этим фильтрам. Сбросьте фильтр и примените снова.',
      'filters.model': 'МОДЕЛЬ',
      'filters.status': 'СТАТУС',
      'filters.clientKey': 'ID КЛИЕНТСКОГО КЛЮЧА',
      'filters.providerKey': 'ID КЛЮЧА ПРОВАЙДЕРА',
      'filters.cacheOnly': 'ТОЛЬКО ИЗ КЭША',
      'filters.limit': 'ЛИМИТ',
      'providers.title': 'ПРОВАЙДЕРЫ И КЛЮЧИ',
      'providers.note': 'Просмотр. Сброс ключа работает; полный CRUD дальше.',
      'providers.loading': 'Загрузка провайдеров и пулов ключей...',
      'providers.error': 'Не удалось загрузить провайдеров. Проверьте логи и откройте снова.',
      'providers.empty': 'Провайдеры не настроены. Добавьте строки в providers.',
      'providers.strictIpLock': 'СТРОГИЙ IP LOCK',
      'providers.rotation': 'РОТАЦИЯ: {value}',
      'providers.models': 'МОДЕЛИ: {value}',
      'providers.pool': 'ПУЛ: {value}',
      'providers.direct': 'НАПРЯМУЮ',
      'providers.noKeys': 'У провайдера нет ключей.',
      'providers.key': 'КЛЮЧ',
      'providers.hint': 'МАСКА',
      'providers.weight': 'ВЕС',
      'providers.cooldown': 'ПАУЗА',
      'providers.stickyProxy': 'STICKY',
      'providers.lastUsed': 'ИСПОЛЬЗОВАН',
      'providers.modelsCount': 'МОДЕЛИ [{count}]',
      'providers.noModels': 'У провайдера нет моделей.',
      'models.model': 'МОДЕЛЬ',
      'models.alias': 'АЛИАС',
      'models.modality': 'МОДАЛЬНОСТЬ',
      'models.input': 'ВХОД',
      'models.output': 'ВЫХОД',
      'models.context': 'КОНТЕКСТ',
      'models.state': 'СОСТОЯНИЕ',
      'combos.title': 'УМНЫЕ КОМБО',
      'combos.note': 'Просмотр pipeline. Перестановка и веса дальше.',
      'combos.loading': 'Загрузка комбо...',
      'combos.error': 'Не удалось загрузить комбо. Проверьте логи и откройте снова.',
      'combos.empty': 'Комбо не настроены. Создайте строку combo.',
      'combos.targets': 'ЦЕЛЕЙ: {count}',
      'combos.context': 'КОНТЕКСТ > {value}',
      'combos.long': 'ДЛИННЫЙ: {value}',
      'combos.image': 'ИЗОБРАЖЕНИЕ: {value}',
      'combos.noTargets': 'У комбо нет целей. Добавьте строки targets_json.',
      'combos.weight': 'ВЕС {value}',
      'combos.nextOn': 'ДАЛЕЕ ПРИ 5xx / ТАЙМАУТ > 3с',
      'combos.strategy.fallback': 'ФОЛЛБЭК',
      'combos.strategy.weighted_round_robin': 'ВЗВЕШЕННЫЙ RR',
      'combos.strategy.least_latency': 'МИН. ЗАДЕРЖКА',
      'combos.strategy.cheapest_first': 'СНАЧАЛА ДЕШЁВЫЕ',
      'combos.strategy.conditional': 'УСЛОВНЫЙ',
      'clientKeys.title': 'КЛИЕНТСКИЕ КЛЮЧИ',
      'clientKeys.note': 'Просмотр. Создание sk-grzn и бюджеты дальше.',
      'clientKeys.loading': 'Загрузка клиентских ключей...',
      'clientKeys.error': 'Не удалось загрузить клиентские ключи. Проверьте логи и откройте снова.',
      'clientKeys.empty': 'Клиентские ключи не настроены. Создайте ключ.',
      'clientKeys.client': 'КЛИЕНТ',
      'clientKeys.limits': 'RPM / TPM',
      'clientKeys.budget': 'БЮДЖЕТ',
      'clientKeys.reset': 'СБРОС',
      'clientKeys.models': 'МОДЕЛИ',
      'clientKeys.flags': 'ФЛАГИ',
      'clientKeys.allModels': 'ВСЕ',
      'clientKeys.modelsCount': 'МОДЕЛЕЙ: {count}',
      'clientKeys.budgetLabel': '{used} / {limit} ({percent}%)',
      'clientKeys.budgetAria': 'Использовано бюджета для {name}',
      'proxies.title': 'ПРОКСИ-ПУЛЫ',
      'proxies.note': 'Health: живой TCP-диал. health_check_url пока не используется.',
      'proxies.loading': 'Загрузка прокси-пулов...',
      'proxies.error': 'Не удалось загрузить прокси-пулы. Проверьте логи и откройте снова.',
      'proxies.empty': 'Прокси-пулы не настроены. Добавьте пул и прокси.',
      'proxies.id': 'ID',
      'proxies.protocol': 'ПРОТОКОЛ',
      'proxies.endpoint': 'АДРЕС',
      'proxies.live': 'ЖИВОЙ',
      'proxies.latency': 'ЗАДЕРЖКА',
      'proxies.lastCheck': 'ПРОВЕРКА',
      'proxies.alive': 'ЖИВОЙ',
      'proxies.dead': 'МЁРТВЫЙ',
      'proxies.noHealthUrl': 'НЕТ URL ПРОВЕРКИ',
      'proxies.strategy': 'СТРАТЕГИЯ: {value}',
      'proxies.interval': 'ИНТЕРВАЛ: {value}с',
      'proxies.noProxies': 'В пуле нет прокси. Добавьте строки в proxies.',
      'settings.title': 'НАСТРОЙКИ',
      'settings.note': 'Секреты скрываются на сервере.',
      'settings.loading': 'Загрузка настроек...',
      'settings.error': 'Не удалось загрузить настройки. Проверьте логи и откройте снова.',
      'settings.empty': 'Настроек пока нет. Вход и валюта отключены, пока не заданы.',
      'settings.key': 'КЛЮЧ',
      'settings.value': 'ЗНАЧЕНИЕ',
      'settings.redacted': '[скрыто]',
      'settings.languageTitle': 'ЯЗЫК ИНТЕРФЕЙСА',
      'settings.languageNote': 'Хранится в settings["ui_language"] и применяется ко всем сессиям.',
      'settings.languageSaved': 'Язык сохранён.',
      'settings.languageError': 'Не удалось сохранить язык. Проверьте логи.',
      'quotas.requests': 'ЗАПРОСЫ',
      'quotas.tokens': 'ТОКЕНЫ',
      'quotas.windowResets': 'ОКНО СБРОСИТСЯ ЧЕРЕЗ {value}',
      'quotas.windowEmpty': 'ОКНО ПУСТО',
      'quotas.noRule': 'НЕТ ПРАВИЛА ОКНА',
      'quotas.balance': 'БАЛАНС {value} {currency}',
      'quotas.requestsLeft': 'ОСТАЛОСЬ ЗАПРОСОВ: {value}',
      'quotas.requestsLeftLimit': 'ОСТАЛОСЬ ЗАПРОСОВ: {value} / {limit}',
      'quotas.tokensLeft': 'ОСТАЛОСЬ ТОКЕНОВ: {value}',
      'quotas.tokensLeftLimit': 'ОСТАЛОСЬ ТОКЕНОВ: {value} / {limit}',
      'quotas.upstreamReset': 'СБРОС UPSTREAM ЧЕРЕЗ {value}',
      'quotas.noUpstream': 'НЕТ ДАННЫХ ОТ UPSTREAM',
      'quotas.observed': 'ИЗМЕРЕНО {value}',
      'quotas.ariaUsed': 'Использовано: {label}',
      'time.ready': 'ГОТОВ',
      'time.sec': 'с',
      'time.min': 'м',
      'time.hour': 'ч',
      'time.ms': 'мс',
      'footer.stream': 'ПОТОК',
      'footer.uptime': 'АПТАЙМ',
    },
  }

  const $ = (id) => document.getElementById(id)
  const login = $('login')
  const app = $('app')

  let lang = initialLanguage()
  let stream = null
  let statusTimer = null
  let currentSection = 'overview'
  let liveEvents = []
  let streamLive = false
  let loginErrorKey = 'auth.invalid'
  let languageStatusKey = ''
  let languageStatusError = false
  let languageStatusTimer = null

  const root = document.documentElement
  const savedMode = localStorage.getItem('gorizon-theme')
  if (savedMode === 'light' || savedMode === 'dark') root.dataset.mode = savedMode
  $('theme').addEventListener('click', () => {
    root.dataset.mode = root.dataset.mode === 'dark' ? 'light' : 'dark'
    localStorage.setItem('gorizon-theme', root.dataset.mode)
    updateThemeLabel()
  })

  const sectionBoxes = {
    quotas: { panel: 'quotas-list', rows: 'quotas-list' },
    providers: { panel: 'providers-list', rows: 'providers-list' },
    combos: { panel: 'combos-list', rows: 'combos-list' },
    'client-keys': { panel: 'client-keys-table', rows: 'client-keys-rows' },
    proxies: { panel: 'proxies-list', rows: 'proxies-list' },
    settings: { panel: 'settings-table', rows: 'settings-rows' },
  }

  function initialLanguage() {
    const saved = localStorage.getItem('gorizon-lang')
    if (saved === 'en' || saved === 'ru') return saved
    return (navigator.language || 'en').toLowerCase().startsWith('ru') ? 'ru' : 'en'
  }

  function locale() {
    return lang === 'ru' ? 'ru-RU' : 'en-US'
  }

  function t(key, vars) {
    const dict = messages[lang] || messages.en
    let text = dict[key]
    if (text === undefined) text = messages.en[key]
    if (text === undefined) return key
    if (vars) {
      for (const [name, value] of Object.entries(vars)) {
        text = text.split('{' + name + '}').join(String(value))
      }
    }
    return text
  }

  function applyLanguage(next, options) {
    if (next !== 'en' && next !== 'ru') return
    lang = next
    localStorage.setItem('gorizon-lang', lang)
    document.documentElement.lang = lang
    document.title = t('app.title')
    document.querySelectorAll('[data-i18n]').forEach((element) => {
      element.textContent = t(element.dataset.i18n)
    })
    document.querySelectorAll('[data-i18n-placeholder]').forEach((element) => {
      element.placeholder = t(element.dataset.i18nPlaceholder)
    })
    document.querySelectorAll('[data-i18n-aria-label]').forEach((element) => {
      element.setAttribute('aria-label', t(element.dataset.i18nAriaLabel))
    })
    updateLanguageButtons()
    updateDynamicLabels()
    if (!options || options.rerender !== false) rerenderCurrentSection()
  }

  function updateLanguageButtons() {
    document.querySelectorAll('[data-lang]').forEach((button) => {
      const active = button.dataset.lang === lang
      button.classList.toggle('accent', active)
      button.setAttribute('aria-pressed', String(active))
    })
  }

  function updateThemeLabel() {
    $('theme').textContent = root.dataset.mode === 'dark' ? t('top.light') : t('top.dark')
  }

  function updateDynamicLabels() {
    updateThemeLabel()
    setStreamState(streamLive)
    if (!$('login-error').hidden) showLoginError(loginErrorKey)
    if (!$('language-status').hidden && languageStatusKey) {
      $('language-status').textContent = t(languageStatusKey)
      $('language-status').classList.toggle('error', languageStatusError)
    }
  }

  function rerenderCurrentSection() {
    if (currentSection === 'overview') {
      refreshStatus()
      loadQuotas()
      return
    }
    if (currentSection === 'logs') {
      rerenderLiveRows()
      if (!$('history-view').hidden) loadHistory()
      return
    }
    const loader = loaders[currentSection]
    if (loader) loader()
  }

  function showLogin() {
    login.hidden = false
    app.hidden = true
    if (stream) {
      stream.close()
      stream = null
    }
    if (statusTimer) {
      clearInterval(statusTimer)
      statusTimer = null
    }
  }

  function showApp() {
    login.hidden = true
    app.hidden = false
    if (!stream) startStream()
    if (!statusTimer) statusTimer = setInterval(refreshStatus, 5000)
  }

  async function api(path, options) {
    const init = Object.assign({ credentials: 'same-origin' }, options || {})
    if (init.body && !init.headers) init.headers = { 'Content-Type': 'application/json' }
    let response
    try {
      response = await fetch(path, init)
    } catch {
      return { ok: false, network: true }
    }
    if (response.status === 401) {
      showLogin()
      return { ok: false, unauthorized: true }
    }
    if (!response.ok) return { ok: false, status: response.status }
    try {
      return { ok: true, data: await response.json() }
    } catch {
      return { ok: false, parse: true }
    }
  }

  async function refreshStatus() {
    const result = await api('/admin/status')
    if (!result.ok) {
      if (!result.unauthorized) $('overview-error').hidden = false
      return
    }
    $('overview-error').hidden = true
    const status = result.data
    showApp()

    const proxies = (status.proxies_alive || 0) + '/' + (status.proxies_total || 0)
    $('models').textContent = status.models
    $('proxies').textContent = proxies
    $('card-models').textContent = status.models
    $('card-combos').textContent = status.combos
    $('card-proxies').textContent = proxies

    const mb = (status.rss_bytes / (1024 * 1024)).toFixed(1) + ' MB'
    $('card-rss').textContent = mb
    $('foot-rss').textContent = mb

    const uptime = formatDuration(status.uptime_seconds)
    $('uptime').textContent = uptime
    $('foot-uptime').textContent = uptime
  }

  async function bootstrap() {
    const result = await api('/admin/session')
    if (!result.ok) {
      showLogin()
      return
    }
    if (result.data.authenticated) {
      if (result.data.language === 'en' || result.data.language === 'ru') {
        applyLanguage(result.data.language, { rerender: false })
      }
      showApp()
      refreshStatus()
      loadQuotas()
      return
    }
    showLogin()
    if (!result.data.login_enabled) {
      showLoginError('auth.disabled')
    }
  }

  function showLoginError(key) {
    loginErrorKey = key
    $('login-error').textContent = t(key)
    $('login-error').hidden = false
  }

  function loginErrorKeyFor(status) {
    if (status === 429) return 'auth.tooMany'
    if (status === 503) return 'auth.disabled'
    return 'auth.invalid'
  }

  function formatDuration(seconds) {
    const s = Math.max(0, Math.floor(seconds))
    if (s < 60) return s + t('time.sec')
    const m = Math.floor(s / 60)
    if (m < 60) return m + t('time.min') + ' ' + (s % 60) + t('time.sec')
    const h = Math.floor(m / 60)
    return h + t('time.hour') + ' ' + (m % 60) + t('time.min')
  }

  function formatClock(value) {
    if (!value) return '-'
    const date = new Date(value)
    if (isNaN(date.getTime())) return '-'
    return date.toLocaleTimeString(locale(), { hour12: false })
  }

  function formatDateTime(value) {
    if (!value) return '-'
    const date = new Date(value)
    if (isNaN(date.getTime())) return '-'
    return date.toLocaleString(locale(), { hour12: false })
  }

  function formatNumber(value) {
    return Number(value).toLocaleString(locale())
  }

  function formatDecimal(value, digits) {
    return Number(value).toLocaleString(locale(), {
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    })
  }

  function remaining(value) {
    if (!value) return '-'
    const ms = new Date(value).getTime() - Date.now()
    if (isNaN(ms)) return '-'
    if (ms <= 0) return t('time.ready')
    return formatDuration(ms / 1000)
  }

  function setStreamState(live) {
    streamLive = live
    $('stream-state').textContent = live ? t('top.live') : t('top.offline')
    $('stream-state').classList.toggle('live', live)
    $('foot-stream').textContent = live ? t('top.live') : t('top.offline')
  }

  function startStream() {
    stream = new EventSource('/admin/logs/stream', { withCredentials: true })
    stream.onopen = () => setStreamState(true)
    stream.onerror = () => {
      setStreamState(false)
      if (stream && stream.readyState === EventSource.CLOSED) stream = null
    }
    stream.onmessage = (event) => {
      try {
        addRow(JSON.parse(event.data))
      } catch {
        // The hub only sends JSON; ignore a partial frame instead of breaking the stream.
      }
    }
  }

  function addRow(entry) {
    liveEvents.unshift(entry)
    if (liveEvents.length > 200) liveEvents.pop()
    rerenderLiveRows()
  }

  function rerenderLiveRows() {
    const rows = $('rows')
    rows.textContent = ''
    for (const entry of liveEvents) rows.append(renderRow(entry))
    $('empty').hidden = rows.children.length > 0
  }

  function renderRow(entry) {
    const row = document.createElement('tr')
    const time = formatClock(entry.CreatedAt)
    row.title = entry.CreatedAt ? formatDateTime(entry.CreatedAt) : time

    const statusCell = cell(entry.StatusCode, statusClass(entry.StatusCode))
    if (entry.CacheHit) statusCell.append(' ', badge(t('logs.cacheHit'), 'cache'))

    row.append(
      cell(time),
      statusCell,
      cell(entry.ClientKeyName || '-'),
      cell(entry.ModelRequested || '-'),
      cell(entry.ProviderKeyName || '-'),
      cell(entry.Modality || '-'),
      cell(latencySummary(entry)),
      cell(tokenSummary(entry)),
      cell(cost(entry), entry.CacheHit ? 'status-ok' : ''),
    )
    if (entry.ErrorMessage) row.title = entry.ErrorMessage
    return row
  }

  function cell(value, className) {
    const td = document.createElement('td')
    td.textContent = value === 0 ? '0' : value || '-'
    if (className) td.className = className
    return td
  }

  function el(tag, className, text) {
    const node = document.createElement(tag)
    if (className) node.className = className
    if (text !== undefined && text !== null) node.textContent = String(text)
    return node
  }

  function badge(text, className) {
    return el('span', 'badge ' + (className || ''), text)
  }

  function chip(text, extra) {
    return el('span', 'chip ' + (extra || ''), text)
  }

  function statusClass(code) {
    if (!code) return ''
    if (code < 300) return 'status-ok'
    if (code < 500) return 'status-warn'
    return 'status-bad'
  }

  function tokenSummary(entry) {
    const prompt = entry.PromptTokens || 0
    const completion = entry.CompletionTokens || 0
    if (prompt === 0 && completion === 0) return '-'
    return formatNumber(prompt) + ' / ' + formatNumber(completion)
  }

  function latencySummary(entry) {
    const ttft = entry.TTFTms ? entry.TTFTms + t('time.ms') : '-'
    const total = (entry.DurationMs || 0) + t('time.ms')
    return ttft + ' / ' + total
  }

  function cost(entry) {
    if (entry.CacheHit) return formatDecimal(0, 2)
    if (!entry.Cost) return formatDecimal(0, 2)
    return formatDecimal(entry.Cost, 6)
  }

  function grid(headers) {
    const table = el('table', 'grid mono')
    const thead = el('thead')
    const row = el('tr')
    for (const header of headers) row.append(el('th', '', header))
    thead.append(row)
    table.append(thead)
    return table
  }

  function setSectionState(name, state) {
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

  async function loadSection(name, path, render) {
    setSectionState(name, 'loading')
    const result = await api(path)
    if (!result.ok) {
      if (!result.unauthorized) setSectionState(name, 'error')
      return
    }
    const items = result.data.data || []
    const target = sectionBoxes[name]
    const rows = $(target.rows)
    rows.textContent = ''
    for (const item of items) rows.append(render(item))
    setSectionState(name, items.length ? 'ready' : 'empty')
  }

  const loadProviders = () => loadSection('providers', '/admin/providers', renderProvider)
  const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderQuota)
  const loadCombos = () => loadSection('combos', '/admin/combos', renderCombo)
  const loadClientKeys = () => loadSection('client-keys', '/admin/client-keys', renderClientKey)
  const loadProxies = () => loadSection('proxies', '/admin/proxies', renderPool)
  const loadSettings = () => loadSection('settings', '/admin/settings', renderSetting)

  function renderProvider(provider) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', provider.Name))
    title.append(badge(provider.Enabled ? t('status.enabled') : t('status.off'), provider.Enabled ? 'status-ok' : 'status-muted'))
    if (provider.KillSwitch) title.append(badge(t('providers.strictIpLock'), 'status-bad'))
    titleBlock.append(title, el('p', 'note mono', provider.Type + ' // ' + provider.BaseURL))

    const chips = el('div', 'chips mono')
    chips.append(chip(t('providers.rotation', { value: provider.KeyRotation })))
    chips.append(chip(t('providers.models', { value: provider.ModelCount })))
    chips.append(chip(provider.ProxyPoolID ? t('providers.pool', { value: provider.ProxyPoolID }) : t('providers.direct'), provider.ProxyPoolID ? '' : 'muted'))
    head.append(titleBlock, chips)
    card.append(head)

    if (provider.Keys && provider.Keys.length) {
      card.append(renderProviderKeys(provider.Keys, provider.ID))
    } else {
      card.append(el('p', 'empty', t('providers.noKeys')))
    }
    card.append(renderModels(provider.Models || []))
    return card
  }

  function renderProviderKeys(keys, providerID) {
    const wrap = el('div', 'table-wrap')
    const table = grid([
      t('providers.key'), t('providers.hint'), t('providers.weight'), t('common.status'),
      t('providers.cooldown'), t('providers.stickyProxy'), t('providers.lastUsed'), t('common.actions'),
    ])
    table.classList.add('compact')
    const body = el('tbody')
    for (const key of keys) {
      const row = el('tr')
      row.append(
        cell(key.Name),
        cell(key.KeyHint),
        cell(key.Weight),
        cellNode(keyStatus(key.Status)),
        cell(key.Status === 'cooldown' ? remaining(key.CooldownUntil) : '-'),
        cell(key.StickyProxyID ? key.StickyProxyID : '-'),
        cell(formatDateTime(key.LastUsedAt)),
        actionsCell(key, providerID),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    return wrap
  }

  function actionsCell(key, providerID) {
    const td = el('td')
    if (key.Status === 'active') {
      td.textContent = '-'
      return td
    }
    const button = el('button', 'btn', t('common.resetShort'))
    button.type = 'button'
    button.addEventListener('click', async () => {
      button.disabled = true
      let response
      try {
        response = await fetch('/admin/providers/' + providerID + '/keys/' + key.ID + '/reset', {
          method: 'POST',
          credentials: 'same-origin',
        })
      } catch {
        button.disabled = false
        button.textContent = t('common.retry')
        return
      }
      if (response.status === 401) {
        showLogin()
        return
      }
      if (!response.ok) {
        button.disabled = false
        button.textContent = t('common.retry')
        return
      }
      loadProviders()
    })
    td.append(button)
    return td
  }

  function keyStatus(status) {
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

  function renderModels(models) {
    const details = el('details', 'models-toggle')
    details.append(el('summary', '', t('providers.modelsCount', { count: models.length })))
    if (!models.length) {
      details.append(el('p', 'empty', t('providers.noModels')))
      return details
    }
    const wrap = el('div', 'table-wrap')
    const table = grid([
      t('models.model'), t('models.alias'), t('models.modality'),
      t('models.input'), t('models.output'), t('models.context'), t('models.state'),
    ])
    const body = el('tbody')
    for (const model of models) {
      const row = el('tr')
      row.append(
        cell(model.ModelID),
        cell(model.Alias || '-'),
        cell(model.Modality),
        cell(model.InputPrice + ' ' + model.Currency),
        cell(model.OutputPrice + ' ' + model.Currency),
        cell(model.ContextLength || '-'),
        cellNode(badge(model.Enabled ? t('status.enabled') : t('status.off'), model.Enabled ? 'status-ok' : 'status-muted')),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    details.append(wrap)
    return details
  }

  function renderQuota(quota) {
    const card = el('article', 'panel quota-card')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', quota.key_name), keyStatus(quota.key_status))
    const meta = quota.provider_type && quota.provider_type !== quota.provider_name
      ? quota.provider_name + ' // ' + quota.provider_type
      : quota.provider_name
    titleBlock.append(title, el('p', 'note mono', meta))

    const chips = el('div', 'chips mono')
    chips.append(chip(t('common.runtime')))
    head.append(titleBlock, chips)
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

  function quotaRow(labelKey, used, limit) {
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

  function comboStrategy(strategy) {
    const key = 'combos.strategy.' + strategy
    const label = t(key)
    return label === key ? String(strategy || '').toUpperCase() : label
  }

  function renderCombo(combo) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', combo.Name))
    title.append(badge(comboStrategy(combo.Strategy), 'status-warn'))
    const targets = combo.Targets || []
    titleBlock.append(title, el('p', 'note mono', t('combos.targets', { count: targets.length })))

    const chips = el('div', 'chips mono')
    if (combo.Config && combo.Config.context_threshold) {
      chips.append(chip(t('combos.context', { value: combo.Config.context_threshold })))
    }
    if (combo.Config && combo.Config.long_context_model) {
      chips.append(chip(t('combos.long', { value: combo.Config.long_context_model })))
    }
    if (combo.Config && combo.Config.image_model) {
      chips.append(chip(t('combos.image', { value: combo.Config.image_model })))
    }
    head.append(titleBlock, chips)
    card.append(head)

    if (!targets.length) {
      card.append(el('p', 'empty', t('combos.noTargets')))
      return card
    }
    const pipeline = el('ol', 'pipeline')
    targets.forEach((target, index) => {
      const step = el('li', 'pipeline-step')
      step.append(
        el('span', 'pipeline-index mono', String(index + 1).padStart(2, '0')),
        el('span', 'pipeline-model mono', target.Model),
        el('span', 'note mono', t('combos.weight', { value: target.Weight })),
      )
      pipeline.append(step)
      if (combo.Strategy === 'fallback' && index < targets.length - 1) {
        pipeline.append(el('li', 'pipeline-cond mono', t('combos.nextOn')))
      }
    })
    card.append(pipeline)
    return card
  }

  function renderClientKey(key) {
    const row = el('tr')
    row.append(
      clientCell(key),
      limitsCell(key),
      budgetCell(key),
      cell(resetLabel(key.ResetPeriod)),
      modelsCell(key.AllowedModels || []),
      flagsCell(key),
    )
    return row
  }

  function clientCell(key) {
    const td = el('td', 'client-cell')
    td.append(el('span', 'client-name', key.Name), el('span', 'note mono', key.KeyPrefix))
    return td
  }

  function limitsCell(key) {
    const td = el('td', 'limits-cell')
    td.append(
      el('span', 'mono', 'RPM ' + (key.RPMLimit || t('common.unlimited'))),
      el('span', 'mono', 'TPM ' + (key.TPMLimit || t('common.unlimited'))),
    )
    return td
  }

  function flagsCell(key) {
    const td = el('td')
    const stack = el('div', 'flag-stack')
    stack.append(
      badge(key.Active ? t('status.clientActive') : t('status.clientDisabled'), key.Active ? 'status-ok' : 'status-muted'),
      badge(key.CacheEnabled ? t('status.cacheOn') : t('status.cacheOff'), key.CacheEnabled ? 'status-ok' : 'status-muted'),
    )
    td.append(stack)
    return td
  }

  function resetLabel(period) {
    const key = 'reset.' + period
    const label = t(key)
    return label === key ? String(period || '').toUpperCase() : label
  }

  function budgetCell(key) {
    const td = el('td')
    if (!key.BudgetLimit) {
      td.append(el('span', 'note mono', t('common.unlimited')))
      return td
    }
    const percent = Math.min(100, Math.round((key.BudgetUsed / key.BudgetLimit) * 100))
    const box = el('div', 'budget')
    box.append(el('span', 'budget-label mono', t('clientKeys.budgetLabel', {
      used: formatDecimal(key.BudgetUsed, 2),
      limit: formatDecimal(key.BudgetLimit, 2),
      percent,
    })))
    const bar = el('div', 'bar')
    bar.setAttribute('role', 'progressbar')
    bar.setAttribute('aria-label', t('clientKeys.budgetAria', { name: key.Name }))
    bar.setAttribute('aria-valuemin', '0')
    bar.setAttribute('aria-valuemax', String(key.BudgetLimit))
    bar.setAttribute('aria-valuenow', String(key.BudgetUsed))
    const fill = el('span', percent >= 95 ? 'bad' : percent >= 75 ? 'warn' : '')
    fill.style.width = percent + '%'
    bar.append(fill)
    box.append(bar)
    td.append(box)
    return td
  }

  function modelsCell(models) {
    const td = el('td', 'models-cell')
    if (!models.length) {
      td.append(el('span', 'note mono', t('clientKeys.allModels')))
      return td
    }
    if (models.length <= 2) {
      td.textContent = models.join(', ')
      return td
    }
    td.textContent = t('clientKeys.modelsCount', { count: models.length })
    td.title = models.join(', ')
    return td
  }

  function renderPool(pool) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    titleBlock.append(el('h2', 'provider-name', pool.Name))
    titleBlock.append(el('p', 'note mono', pool.HealthCheckURL || t('proxies.noHealthUrl')))
    const chips = el('div', 'chips mono')
    chips.append(chip(t('proxies.strategy', { value: pool.Strategy })))
    chips.append(chip(t('proxies.interval', { value: pool.CheckIntervalSec })))
    head.append(titleBlock, chips)
    card.append(head)

    if (!pool.Proxies || !pool.Proxies.length) {
      card.append(el('p', 'empty', t('proxies.noProxies')))
      return card
    }
    const wrap = el('div', 'table-wrap')
    const table = grid([
      t('proxies.id'), t('proxies.protocol'), t('proxies.endpoint'),
      t('proxies.live'), t('proxies.latency'), t('proxies.lastCheck'),
    ])
    const body = el('tbody')
    for (const proxy of pool.Proxies) {
      const row = el('tr')
      row.append(
        cell(proxy.ID),
        cell(String(proxy.Protocol || '').toUpperCase()),
        cell(proxy.URL),
        cellNode(badge(proxy.Alive ? t('proxies.alive') : t('proxies.dead'), proxy.Alive ? 'status-ok' : 'status-bad')),
        cell(proxy.Alive ? (proxy.LatencyMs || 0) + t('time.ms') : '-'),
        cell(formatDateTime(proxy.LastCheckedAt)),
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    card.append(wrap)
    return card
  }

  function renderSetting(setting) {
    const row = el('tr')
    const value = setting.Value === '[redacted]' ? t('settings.redacted') : setting.Value
    row.append(cell(setting.Key), cell(value, 'setting-value'))
    return row
  }

  function cellNode(node) {
    const td = el('td')
    td.append(node)
    return td
  }

  function setHistoryState(state) {
    $('history-loading').hidden = state !== 'loading'
    $('history-error').hidden = state !== 'error'
    if (state === 'loading') {
      $('history-table').hidden = true
      $('history-empty').hidden = true
    }
  }

  function historyParams() {
    const params = new URLSearchParams()
    const model = $('filter-model').value.trim()
    const status = $('filter-status').value.trim()
    const clientKey = $('filter-client-key').value.trim()
    const providerKey = $('filter-provider-key').value.trim()
    if (model) params.set('model', model)
    if (status) params.set('status', status)
    if (clientKey) params.set('client_key_id', clientKey)
    if (providerKey) params.set('provider_key_id', providerKey)
    if ($('filter-cache').checked) params.set('cache', '1')
    params.set('limit', $('filter-limit').value)
    return params
  }

  async function loadHistory() {
    setHistoryState('loading')
    const params = historyParams()
    const result = await api('/admin/logs?' + params.toString())
    if (!result.ok) {
      if (!result.unauthorized) setHistoryState('error')
      return
    }
    const rows = $('history-rows')
    rows.textContent = ''
    for (const entry of result.data.data || []) rows.append(renderRow(entry))

    const hasRows = rows.children.length > 0
    $('history-table').hidden = !hasRows
    $('history-empty').hidden = hasRows
    const filtered = ['model', 'status', 'client_key_id', 'provider_key_id', 'cache'].some((key) => params.has(key))
    $('history-empty').textContent = filtered ? t('logs.historyFilteredEmpty') : t('logs.historyEmpty')
    setHistoryState(hasRows ? 'ready' : 'empty')
  }

  function showLogsView(view) {
    const live = view === 'live'
    $('tab-live').classList.toggle('active', live)
    $('tab-history').classList.toggle('active', !live)
    $('tab-live').setAttribute('aria-pressed', String(live))
    $('tab-history').setAttribute('aria-pressed', String(!live))
    $('live-view').hidden = !live
    $('history-view').hidden = live
    $('live-note').hidden = !live
    $('history-note').hidden = live
    if (!live) loadHistory()
  }

  function showLanguageStatus(key, isError) {
    languageStatusKey = key
    languageStatusError = isError
    const status = $('language-status')
    status.textContent = t(key)
    status.hidden = false
    status.classList.toggle('error', isError)
    if (languageStatusTimer) clearTimeout(languageStatusTimer)
    languageStatusTimer = setTimeout(() => {
      status.hidden = true
    }, 4000)
  }

  async function chooseLanguage(next) {
    if (next !== 'en' && next !== 'ru') return
    applyLanguage(next)
    const result = await api('/admin/settings/ui_language', {
      method: 'PUT',
      body: JSON.stringify({ value: next }),
    })
    if (!result.ok) {
      if (!result.unauthorized) showLanguageStatus('settings.languageError', true)
      return
    }
    showLanguageStatus('settings.languageSaved', false)
  }

  $('tab-live').addEventListener('click', () => showLogsView('live'))
  $('tab-history').addEventListener('click', () => showLogsView('history'))
  $('quotas-refresh').addEventListener('click', loadQuotas)
  document.querySelectorAll('[data-lang]').forEach((button) => {
    button.addEventListener('click', () => chooseLanguage(button.dataset.lang))
  })
  $('history-filters').addEventListener('submit', (event) => {
    event.preventDefault()
    loadHistory()
  })
  $('history-reset').addEventListener('click', () => {
    setTimeout(loadHistory, 0)
  })

  $('login-form').addEventListener('submit', async (event) => {
    event.preventDefault()
    loginErrorKey = 'auth.invalid'
    $('login-error').hidden = true
    let response
    try {
      response = await fetch('/admin/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'same-origin',
        body: JSON.stringify({ password: $('password').value }),
      })
    } catch {
      showLoginError('auth.requestFailed')
      return
    }
    if (!response.ok) {
      showLoginError(loginErrorKeyFor(response.status))
      return
    }
    $('password').value = ''
    refreshStatus()
  })

  $('logout').addEventListener('click', () => {
    document.cookie = 'gorizon_admin=; Path=/admin; Max-Age=0'
    showLogin()
  })

  const loaders = {
    providers: loadProviders,
    combos: loadCombos,
    'client-keys': loadClientKeys,
    proxies: loadProxies,
    settings: loadSettings,
  }

  document.querySelectorAll('.nav[data-section]').forEach((button) => {
    button.addEventListener('click', () => {
      currentSection = button.dataset.section
      document.querySelectorAll('.nav[data-section]').forEach((other) => other.classList.toggle('active', other === button))
      document.querySelectorAll('.section').forEach((section) => {
        section.hidden = section.id !== button.dataset.section
      })
      if (button.dataset.section === 'overview') {
        refreshStatus()
        loadQuotas()
      }
      if (button.dataset.section === 'logs' && !$('history-view').hidden) loadHistory()
      const loader = loaders[button.dataset.section]
      if (loader) loader()
    })
  })

  applyLanguage(lang, { rerender: false })
  bootstrap()
})()
