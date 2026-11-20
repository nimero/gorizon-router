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
      'auth.requestFailed': 'Could not sign in. Try again.',
      'top.stream': 'STREAM',
      'top.proxies': 'PROXIES',
      'top.models': 'MODELS',
      'top.uptime': 'UPTIME',
      'top.currency': 'CURRENCY',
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
      'overview.combos': 'COMBOS',
      'overview.activeProxies': 'ACTIVE PROXIES',
      'overview.processRss': 'PROCESS RSS',
      'overview.requests': 'REQUESTS (24H / RPM)',
      'overview.cost': 'SPEND (24H / CACHE SAVED)',
      'overview.cacheTtft': 'CACHE HIT RATE / AVG TTFT',
      'overview.activeKeys': 'ACTIVE KEYS / PROXIES',
      'overview.quotasTitle': 'PROVIDER QUOTAS',
      'overview.quotasLoading': 'Loading quotas...',
      'overview.quotasError': 'Could not load quotas. Try again.',
      'overview.quotasEmpty': 'No quota data. Add a provider key.',
      'overview.telemetryError': 'Telemetry unavailable. Retrying every 5 seconds.',
      'logs.title': 'LIVE LOGS & HISTORY',
      'logs.live': 'LIVE',
      'logs.history': 'HISTORY',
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
      'logs.clientIp': 'CLIENT IP',
      'logs.pause': 'PAUSE',
      'logs.resume': 'RESUME',
      'logs.subProvider': 'SUB-PROVIDER',
      'logs.stream': 'STREAM',
      'logs.liveEmpty': 'No requests yet. Send a request through the router to see it here.',
      'logs.historyLoading': 'Loading request history...',
      'logs.historyError': 'Could not load history. Try again.',
      'logs.historyEmpty': 'No requests yet. They will appear after the first call.',
      'logs.historyFilteredEmpty': 'No requests match these filters. Clear a filter and try again.',
      'logs.details': 'DETAILS',
      'logs.open': 'OPEN',
      'logs.openAria': 'Open request #{id}',
      'logs.detailTitle': 'REQUEST #{id}',
      'logs.requestId': 'REQUEST ID',
      'logs.provider': 'PROVIDER',
      'logs.modelRequested': 'REQUESTED MODEL',
      'logs.modelUsed': 'ACTUAL MODEL',
      'logs.ttft': 'TTFT',
      'logs.duration': 'TOTAL DURATION',
      'logs.promptTokens': 'PROMPT TOKENS',
      'logs.completionTokens': 'COMPLETION TOKENS',
      'logs.savedTokens': 'SAVED TOKENS',
      'logs.proxyUsed': 'PROXY USED',
      'logs.error': 'ERROR',
      'logs.sectionRequest': 'REQUEST',
      'logs.sectionRouting': 'ROUTING',
      'logs.sectionUsage': 'TOKENS AND COST',
      'filters.model': 'MODEL',
      'filters.status': 'STATUS',
      'filters.clientKey': 'CLIENT KEY ID',
      'filters.providerKey': 'PROVIDER KEY ID',
      'filters.clientIp': 'CLIENT IP',
      'filters.clientKeyName': 'CLIENT KEY',
      'filters.allKeys': 'ALL KEYS',
      'filters.allStatuses': 'ALL STATUSES',
      'filters.cacheOnly': 'CACHE HIT ONLY',
      'filters.limit': 'LIMIT',
      'providers.title': 'PROVIDERS & KEYS',
      'providers.loading': 'Loading providers and key pools...',
      'providers.error': 'Could not load providers. Try again.',
      'providers.empty': 'No providers configured. Add one to get started.',
      'providers.rotation': 'ROTATION: {value}',
      'providers.models': 'MODELS: {value}',
      'providers.pool': 'POOL: {value}',
      'providers.direct': 'DIRECT',
      'providers.noKeys': 'No keys configured for this provider.',
      'providers.key': 'KEY',
      'providers.hint': 'HINT',
      'providers.weight': 'WEIGHT',
      'providers.cooldown': 'COOLDOWN',      'providers.stickyProxy': 'STICKY',
      'providers.lastUsed': 'LAST USED',
      'providers.modelsCount': 'MODELS [{count}]',
      'providers.noModels': 'No models configured for this provider.',
      'models.model': 'MODEL',
      'models.alias': 'ALIAS',
      'models.modality': 'MODALITIES',
      'models.input': 'INPUT',
      'models.output': 'OUTPUT',
      'models.context': 'CONTEXT',
      'models.state': 'STATE',
      'combos.title': 'SMART COMBOS',
      'combos.loading': 'Loading combo pipelines...',
      'combos.error': 'Could not load combos. Try again.',
      'combos.empty': 'No combos configured. Create one to route across providers.',
      'combos.targets': '{count} TARGET(S)',
      'combos.context': 'CONTEXT > {value}',
      'combos.long': 'LONG: {value}',
      'combos.image': 'IMAGE: {value}',
      'combos.noTargets': 'This combo has no targets. Add a step.',
      'combos.weight': 'WEIGHT {value}',
      'combos.nextOn': 'NEXT ON 5xx / TIMEOUT > 3s',
      'combos.strategy.fallback': 'FALLBACK',
      'combos.strategy.weighted_round_robin': 'WEIGHTED RR',
      'combos.strategy.least_latency': 'LEAST LATENCY',
      'combos.strategy.cheapest_first': 'CHEAPEST FIRST',
      'combos.strategy.conditional': 'CONDITIONAL',
      'clientKeys.title': 'CLIENT KEYS',
      'clientKeys.loading': 'Loading client keys...',
      'clientKeys.error': 'Could not load client keys. Try again.',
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
      'proxies.loading': 'Loading proxy pools...',
      'proxies.error': 'Could not load proxy pools. Try again.',
      'proxies.empty': 'No proxy pools configured. Add a pool and proxies to route traffic through fixed IPs.',
      'proxies.id': 'ID',
      'proxies.protocol': 'PROTOCOL',
      'proxies.endpoint': 'ADDRESS',
      'proxies.live': 'LIVE',
      'proxies.latency': 'LATENCY',
      'proxies.lastCheck': 'LAST CHECK',
      'proxies.alive': 'ALIVE',
      'proxies.dead': 'DEAD',
      'proxies.noHealthUrl': 'NO HEALTH CHECK URL',
      'proxies.strategy': 'STRATEGY: {value}',
      'proxies.interval': 'INTERVAL: {value}s',
      'proxies.noProxies': 'No proxies in this pool. Import one.',
      'settings.title': 'SETTINGS',
      'settings.loading': 'Loading settings...',
      'settings.error': 'Could not load settings. Try again.',
      'settings.empty': 'No settings yet. Add the first one to configure the router.',
      'settings.key': 'KEY',
      'settings.value': 'VALUE',
      'settings.redacted': '[redacted]',
      'settings.languageTitle': 'INTERFACE LANGUAGE',
      'settings.currencyTitle': 'CURRENCY',
      'settings.currencyHint': 'Base currency for billing. Rates are base units per one unit of the listed currency.',
      'settings.baseCurrency': 'BASE CURRENCY',
      'settings.currencyRates': 'RATES (JSON)',
      'settings.currencySaved': 'Currency settings saved.',
      'settings.currencyInvalid': 'Rates must be a JSON object of positive numbers with three-letter codes.',
      'settings.languageSaved': 'Language saved.',
      'settings.languageError': 'Could not save the language. Try again.',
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
      'footer.goroutines': 'GOROUTINES',
      'footer.version': 'VERSION',
      'common.close': 'CLOSE',
      'common.search': 'Search...',
      'common.noMatches': 'No matches for this filter.',
      'common.save': 'SAVE',
      'common.cancel': 'CANCEL',
      'common.create': 'CREATE',
      'common.edit': 'EDIT',
      'common.delete': 'DELETE',
      'common.confirmDelete': 'CONFIRM DELETE?',
      'common.copy': 'COPY',
      'common.copied': 'COPIED',
      'common.done': 'DONE',
      'common.working': 'WORKING...',
      'common.saved': 'Saved.',
      'common.failed': 'The request failed. Try again.',
      'common.none': 'NONE',
      'common.all': 'ALL',
      'common.optional': 'OPTIONAL',
      'common.hours': 'HOURS',
      'common.provider': 'PROVIDER',
      'common.model': 'MODEL',
      'common.locked': 'LOCKED',
      'providers.add': '[ + ADD PROVIDER ]',
      'providers.createTitle': 'NEW PROVIDER',
      'providers.editTitle': 'EDIT PROVIDER',
      'providers.name': 'NAME',
      'providers.type': 'TYPE',
      'providers.baseUrl': 'BASE URL',
      'providers.authScheme': 'AUTH HEADER',
      'providers.proxyPool': 'PROXY POOL',
      'providers.rotationLabel': 'ROTATION',
      'providers.killSwitch': 'STRICT IP LOCK',
      'providers.killSwitchOff': 'IP LOCK OFF',
      'providers.enabledLabel': 'ENABLED',
      'providers.autoSync': 'AUTO SYNC MODELS',
      'providers.apiKeys': 'API KEYS, ONE PER LINE',
      'providers.presets': 'PRESETS',
      'providers.presetHint': 'Verify the connection details with the provider documentation.',
      'providers.compat': 'COMPATIBILITY JSON',
      'providers.compatPreset': 'COMPAT PRESET',
      'providers.compatNone': 'NONE',
      'providers.compatHint': 'Optional. Strip or rename fields, map roles, override auth and endpoints.',
      'providers.compatInvalid': 'Compatibility JSON is invalid.',
      'providers.killSwitchNeedsPool': 'Strict IP lock requires a proxy pool.',
      'providers.addKey': 'ADD KEY',
      'providers.keyName': 'NAME',
      'providers.keySecret': 'API KEY',
      'providers.keyWeight': 'WEIGHT',
      'providers.keySticky': 'STICKY PROXY',
      'providers.keySecretKeep': 'leave empty to keep',
      'providers.keyQuota': 'REQUESTS / 5H',
      'providers.keyQuotaWindow': 'WINDOW HOURS',
      'providers.quotaAction': 'QUOTA',
      'providers.pause': 'PAUSE',
      'providers.activate': 'ACTIVATE',
      'providers.deleteProvider': 'DELETE PROVIDER',
      'providers.deleteConfirm': 'DELETE PROVIDER?',
      'providers.syncModels': 'SYNC FROM API',
      'providers.addModel': '[ + MODEL ]',
      'providers.modelId': 'MODEL ID',
      'providers.modelAlias': 'ALIAS',
      'providers.modelModality': 'MODALITIES',
      'providers.modalityRequired': 'Select at least one modality.',
      'modalities.chat': 'CHAT',
      'modalities.embedding': 'EMBEDDING',
      'modalities.tts': 'TTS',
      'modalities.stt': 'STT',
      'modalities.image': 'IMAGE',
      'modalities.video': 'VIDEO',
      'modalities.rerank': 'RERANK',
      'providers.modelInput': 'INPUT / 1M',
      'providers.modelOutput': 'OUTPUT / 1M',
      'providers.modelCurrency': 'CURRENCY',
      'providers.modelContext': 'CONTEXT',
      'providers.upstreamTitle': 'UPSTREAM ROUTING',
      'providers.upstreamOrder': 'ORDER (SUB-PROVIDERS)',
      'providers.upstreamIgnore': 'IGNORE',
      'providers.upstreamQuant': 'QUANTIZATIONS',
      'providers.upstreamFallbacks': 'ALLOW FALLBACKS',
      'providers.upstreamSort': 'SORT',
      'providers.upstreamExtraBody': 'EXTRA BODY (JSON)',
      'providers.upstreamExtraHeaders': 'EXTRA HEADERS (JSON)',
      'providers.upstreamDefault': 'DEFAULT',
      'providers.upstreamYes': 'YES',
      'providers.upstreamNo': 'NO',
      'providers.upstreamSortPrice': 'PRICE',
      'providers.upstreamSortThroughput': 'THROUGHPUT',
      'providers.upstreamSortLatency': 'LATENCY',
      'providers.upstreamHint': 'Comma separated lists. Extra body and headers must be JSON objects.',
      'providers.upstreamInvalidJson': 'Extra body or headers is not a valid JSON object.',
      'providers.subProvider': 'SUB-PROVIDER: {value}',
      'providers.modelEnabled': 'ENABLED',
      'providers.createModel': 'NEW MODEL',
      'providers.editModel': 'EDIT MODEL',
      'providers.syncDone': 'SYNCED {added} NEW / {total} TOTAL',
      'providers.keyCreated': 'Key added.',
      'providers.providerSaved': 'Provider saved.',
      'providers.modelSaved': 'Model saved.',
      'providers.deleteModel': 'DELETE MODEL',
      'providers.deleteModelConfirm': 'DELETE MODEL?',
      'providers.stickyNone': 'NO STICKY',
      'providers.quotaNone': 'NO LIMIT',
      'providers.rotation.round_robin': 'ROUND ROBIN',
      'providers.rotation.least_used': 'LEAST USED',
      'providers.rotation.failover': 'FAILOVER',
      'providers.auth.bearer': 'BEARER',
      'providers.auth.x-api-key': 'X-API-KEY',
      'providers.auth.x-goog-api-key': 'X-GOOG-API-KEY',
      'providers.auth.none': 'NONE',
      'combos.add': '[ + NEW COMBO ]',
      'combos.createTitle': 'NEW COMBO',
      'combos.editTitle': 'EDIT COMBO',
      'combos.name': 'NAME',
      'combos.strategyLabel': 'STRATEGY',
      'combos.steps': 'STEPS',
      'combos.addStep': '[ + ADD STEP ]',
      'combos.step': 'STEP {n}',
      'combos.provider': 'PROVIDER',
      'combos.model': 'MODEL',
      'combos.condition': 'CONDITION',
      'combos.contextThreshold': 'CONTEXT THRESHOLD',
      'combos.longContextModel': 'LONG CONTEXT MODEL',
      'combos.imageModel': 'IMAGE MODEL',
      'combos.moveUp': 'MOVE UP',
      'combos.moveDown': 'MOVE DOWN',
      'combos.removeStep': 'REMOVE STEP',
      'combos.delete': 'DELETE COMBO',
      'combos.deleteConfirm': 'DELETE COMBO?',
      'combos.needStep': 'Add at least one step.',
      'combos.noModel': 'Choose a model.',
      'clientKeys.add': '[ + ISSUE KEY ]',
      'clientKeys.createTitle': 'ISSUE CLIENT KEY',
      'clientKeys.editTitle': 'EDIT CLIENT KEY',
      'clientKeys.name': 'NAME',
      'clientKeys.allowedModels': 'ALLOWED MODELS',
      'clientKeys.pickerAll': 'ALL MODELS',
      'clientKeys.pickerSelected': '{count} SELECTED',
      'clientKeys.modelsSearch': 'SEARCH MODELS',
      'clientKeys.modelsLoading': 'Loading models...',
      'clientKeys.modelsEmpty': 'No models yet. Add a provider model first.',
      'clientKeys.modelsNoMatch': 'No models match this search.',
      'clientKeys.modelsClear': 'CLEAR SELECTION',
      'clientKeys.revoke': 'REVOKE',
      'clientKeys.activate': 'ACTIVATE',
      'clientKeys.revoked': 'Client key revoked.',
      'clientKeys.activated': 'Client key activated.',
      'clientKeys.reissue': 'REISSUE',
      'clientKeys.reissueConfirm': 'REPLACE SECRET?',
      'clientKeys.reissued': 'Key reissued. The previous secret no longer works.',
      'clientKeys.rpm': 'RPM LIMIT',
      'clientKeys.rpd': 'RPD LIMIT (24H)',
      'clientKeys.allowedIps': 'ALLOWED IPS / CIDR',
      'clientKeys.allowedIpsHint': 'Comma separated. Empty allows every address.',
      'clientKeys.tpm': 'TPM LIMIT',
      'clientKeys.budgetField': 'BUDGET LIMIT',
      'clientKeys.resetPeriod': 'RESET PERIOD',
      'clientKeys.cache': 'RESPONSE CACHE',
      'clientKeys.active': 'ACTIVE',
      'clientKeys.issue': 'ISSUE',
      'clientKeys.issuedTitle': 'KEY ISSUED',
      'clientKeys.issuedHint': 'Copy this key now. It is shown only once.',
      'clientKeys.copy': 'COPY KEY',
      'clientKeys.copied': 'COPIED',
      'clientKeys.delete': 'DELETE',
      'clientKeys.deleteConfirm': 'DELETE KEY?',
      'clientKeys.saved': 'Client key saved.',
      'clientKeys.noLimit': 'UNLIMITED',
      'serverErrors.kill_switch_requires_pool': 'Assign a proxy pool before enabling IP LOCK.',
      'serverErrors.proxy_in_use_by_sticky_key': 'Proxy is pinned by a provider key.',
      'serverErrors.pool_in_use_by_sticky_key': 'A provider key is pinned to a proxy in this pool.',
      'proxies.add': '[ + CREATE POOL ]',
      'proxies.createTitle': 'NEW PROXY POOL',
      'proxies.editTitle': 'EDIT PROXY POOL',
      'proxies.name': 'NAME',
      'proxies.strategyLabel': 'STRATEGY',
      'proxies.healthUrl': 'HEALTH CHECK URL',
      'proxies.intervalLabel': 'CHECK INTERVAL (SEC)',
      'proxies.import': 'BULK IMPORT',
      'proxies.importHint': 'One per line: protocol://user:pass@ip:port',
      'proxies.ping': 'PING',
      'proxies.delete': 'DELETE POOL',
      'proxies.deleteConfirm': 'DELETE POOL?',
      'proxies.proxyEdit': 'EDIT PROXY',
      'proxies.proxyDelete': 'DELETE PROXY',
      'proxies.proxyDeleteConfirm': 'DELETE PROXY?',
      'proxies.proxyForceUnbind': 'PROXY IS PINNED. UNBIND THE KEY AND DELETE IT?',
      'proxies.url': 'PROXY URL',
      'proxies.addProxy': '[ + PROXY ]',
      'proxies.proxyCreateTitle': 'NEW PROXY',
      'proxies.proxyEditTitle': 'EDIT PROXY',
      'proxies.host': 'HOST',
      'proxies.port': 'PORT',
      'proxies.username': 'USERNAME',
      'proxies.password': 'PASSWORD',
      'proxies.passwordHint': 'Empty keeps the current password.',
      'proxies.passwordSet': 'PASSWORD: SET',
      'proxies.passwordNone': 'PASSWORD: NONE',
      'proxies.hostRequired': 'Host and port are required.',
      'proxies.saved': 'Pool saved.',
      'proxies.imported': 'IMPORTED {added}, SKIPPED {invalid}',
      'proxies.pingDone': 'PING COMPLETE',
      'proxies.strategy.round_robin': 'ROUND ROBIN',
      'proxies.strategy.random': 'RANDOM',
      'proxies.strategy.sticky': 'STICKY',
      'settings.add': '[ + ADD SETTING ]',
      'settings.changePassword': '[ CHANGE PASSWORD ]',
      'settings.createTitle': 'NEW SETTING',
      'settings.editTitle': 'EDIT SETTING',
      'settings.delete': 'DELETE',
      'settings.deleteConfirm': 'DELETE SETTING?',
      'settings.passwordTitle': 'CHANGE ADMIN PASSWORD',
      'settings.newPassword': 'NEW PASSWORD',
      'settings.confirmPassword': 'CONFIRM PASSWORD',
      'settings.passwordMismatch': 'Passwords do not match.',
      'settings.passwordChanged': 'Password changed.',
      'settings.passwordWeak': 'At least 8 characters.',
      'settings.saved': 'Setting saved.',
    },
    ru: {
      'app.title': 'GORIZON АДМИН',
      'auth.password': 'ПАРОЛЬ АДМИНИСТРАТОРА',
      'auth.signIn': 'ВОЙТИ',
      'auth.invalid': 'НЕВЕРНЫЙ ПАРОЛЬ',
      'auth.tooMany': 'СЛИШКОМ МНОГО ПОПЫТОК. ПОДОЖДИТЕ И ПОВТОРИТЕ.',
      'auth.disabled': 'ВХОД ОТКЛЮЧЕН В НАСТРОЙКАХ',
      'auth.requestFailed': 'Не удалось войти. Повторите попытку.',
      'top.stream': 'ПОТОК',
      'top.proxies': 'ПРОКСИ',
      'top.models': 'МОДЕЛИ',
      'top.uptime': 'АПТАЙМ',
      'top.currency': 'ВАЛЮТА',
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
      'common.resetShort': 'СБРОСИТЬ',
      'common.retry': 'ПОВТОР',
      'common.unlimited': 'БЕЗ ЛИМИТА',
      'common.actions': 'ДЕЙСТВИЯ',
      'common.status': 'СТАТУС',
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
      'overview.combos': 'КОМБО',
      'overview.activeProxies': 'АКТИВНЫЕ ПРОКСИ',
      'overview.processRss': 'ПАМЯТЬ ПРОЦЕССА',
      'overview.requests': 'ЗАПРОСЫ (24Ч / RPM)',
      'overview.cost': 'РАСХОД (24Ч / КЭШ СБЕРЁГ)',
      'overview.cacheTtft': 'CACHE HIT RATE / СРЕДНИЙ TTFT',
      'overview.activeKeys': 'АКТИВНЫЕ КЛЮЧИ / ПРОКСИ',
      'overview.quotasTitle': 'КВОТЫ ПРОВАЙДЕРОВ',
      'overview.quotasLoading': 'Загрузка квот...',
      'overview.quotasError': 'Не удалось загрузить квоты. Повторите попытку.',
      'overview.quotasEmpty': 'Нет данных о квотах. Добавьте ключ провайдера.',
      'overview.telemetryError': 'Телеметрия недоступна. Повтор через 5 секунд.',
      'logs.title': 'ЛОГИ И ИСТОРИЯ',
      'logs.live': 'ОНЛАЙН',
      'logs.history': 'ИСТОРИЯ',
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
      'logs.clientIp': 'IP КЛИЕНТА',
      'logs.pause': 'ПАУЗА',
      'logs.resume': 'ПРОДОЛЖИТЬ',
      'logs.subProvider': 'СУБ-ПРОВАЙДЕР',
      'logs.stream': 'СТРИМ',
      'logs.liveEmpty': 'Запросов пока нет. Отправьте запрос через роутер.',
      'logs.historyLoading': 'Загрузка истории запросов...',
      'logs.historyError': 'Не удалось загрузить историю. Повторите попытку.',
      'logs.historyEmpty': 'Запросов пока нет. Они появятся после первого вызова.',
      'logs.historyFilteredEmpty': 'Нет запросов по этим фильтрам. Сбросьте фильтр и повторите.',
      'logs.details': 'ПОДРОБНЕЕ',
      'logs.open': 'ОТКРЫТЬ',
      'logs.openAria': 'Открыть запрос #{id}',
      'logs.detailTitle': 'ЗАПРОС #{id}',
      'logs.requestId': 'ID ЗАПРОСА',
      'logs.provider': 'ПРОВАЙДЕР',
      'logs.modelRequested': 'ЗАПРОШЕННАЯ МОДЕЛЬ',
      'logs.modelUsed': 'ФАКТИЧЕСКАЯ МОДЕЛЬ',
      'logs.ttft': 'TTFT',
      'logs.duration': 'ОБЩЕЕ ВРЕМЯ',
      'logs.promptTokens': 'ТОКЕНЫ ПРОМПТА',
      'logs.completionTokens': 'ТОКЕНЫ ОТВЕТА',
      'logs.savedTokens': 'СЭКОНОМЛЕНО ТОКЕНОВ',
      'logs.proxyUsed': 'ИСПОЛЬЗОВАННЫЙ ПРОКСИ',
      'logs.error': 'ОШИБКА',
      'logs.sectionRequest': 'ЗАПРОС',
      'logs.sectionRouting': 'МАРШРУТИЗАЦИЯ',
      'logs.sectionUsage': 'ТОКЕНЫ И СТОИМОСТЬ',
      'filters.model': 'МОДЕЛЬ',
      'filters.status': 'СТАТУС',
      'filters.clientKey': 'ID КЛИЕНТСКОГО КЛЮЧА',
      'filters.providerKey': 'ID КЛЮЧА ПРОВАЙДЕРА',
      'filters.clientIp': 'IP КЛИЕНТА',
      'filters.clientKeyName': 'КЛИЕНТСКИЙ КЛЮЧ',
      'filters.allKeys': 'ВСЕ КЛЮЧИ',
      'filters.allStatuses': 'ВСЕ СТАТУСЫ',
      'filters.cacheOnly': 'ТОЛЬКО ИЗ КЭША',
      'filters.limit': 'ЛИМИТ',
      'providers.title': 'ПРОВАЙДЕРЫ И КЛЮЧИ',
      'providers.loading': 'Загрузка провайдеров и пулов ключей...',
      'providers.error': 'Не удалось загрузить провайдеров. Повторите попытку.',
      'providers.empty': 'Провайдеры не настроены. Добавьте первого.',
      'providers.rotation': 'РОТАЦИЯ: {value}',
      'providers.models': 'МОДЕЛИ: {value}',
      'providers.pool': 'ПУЛ: {value}',
      'providers.direct': 'НАПРЯМУЮ',
      'providers.noKeys': 'У провайдера нет ключей.',
      'providers.key': 'КЛЮЧ',
      'providers.hint': 'МАСКА',
      'providers.weight': 'ВЕС',
      'providers.cooldown': 'ОХЛАЖДЕНИЕ',
      'providers.stickyProxy': 'STICKY',
      'providers.lastUsed': 'ИСПОЛЬЗОВАН',
      'providers.modelsCount': 'МОДЕЛИ [{count}]',
      'providers.noModels': 'У провайдера нет моделей.',
      'models.model': 'МОДЕЛЬ',
      'models.alias': 'АЛИАС',
      'models.modality': 'МОДАЛЬНОСТИ',
      'models.input': 'ВХОД',
      'models.output': 'ВЫХОД',
      'models.context': 'КОНТЕКСТ',
      'models.state': 'СОСТОЯНИЕ',
      'combos.title': 'УМНЫЕ КОМБО',
      'combos.loading': 'Загрузка комбо...',
      'combos.error': 'Не удалось загрузить комбо. Повторите попытку.',
      'combos.empty': 'Комбо не настроены. Создайте первое.',
      'combos.targets': 'ЦЕЛЕЙ: {count}',
      'combos.context': 'КОНТЕКСТ > {value}',
      'combos.long': 'ДЛИННЫЙ: {value}',
      'combos.image': 'ИЗОБРАЖЕНИЕ: {value}',
      'combos.noTargets': 'У комбо нет целей. Добавьте шаг.',
      'combos.weight': 'ВЕС {value}',
      'combos.nextOn': 'ДАЛЕЕ ПРИ 5xx / ТАЙМАУТ > 3с',
      'combos.strategy.fallback': 'ФОЛЛБЭК',
      'combos.strategy.weighted_round_robin': 'ВЗВЕШЕННЫЙ RR',
      'combos.strategy.least_latency': 'МИН. ЗАДЕРЖКА',
      'combos.strategy.cheapest_first': 'СНАЧАЛА ДЕШЁВЫЕ',
      'combos.strategy.conditional': 'УСЛОВНЫЙ',
      'clientKeys.title': 'КЛИЕНТСКИЕ КЛЮЧИ',
      'clientKeys.loading': 'Загрузка клиентских ключей...',
      'clientKeys.error': 'Не удалось загрузить клиентские ключи. Повторите попытку.',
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
      'proxies.loading': 'Загрузка прокси-пулов...',
      'proxies.error': 'Не удалось загрузить прокси-пулы. Повторите попытку.',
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
      'proxies.noProxies': 'В пуле нет прокси. Импортируйте прокси.',
      'settings.title': 'НАСТРОЙКИ',
      'settings.loading': 'Загрузка настроек...',
      'settings.error': 'Не удалось загрузить настройки. Повторите попытку.',
      'settings.empty': 'Настроек пока нет. Добавьте первую для настройки роутера.',
      'settings.key': 'КЛЮЧ',
      'settings.value': 'ЗНАЧЕНИЕ',
      'settings.redacted': '[скрыто]',
      'settings.languageTitle': 'ЯЗЫК ИНТЕРФЕЙСА',
      'settings.currencyTitle': 'ВАЛЮТА',
      'settings.currencyHint': 'Базовая валюта биллинга. Курсы: сколько базовых единиц стоит одна единица указанной валюты.',
      'settings.baseCurrency': 'БАЗОВАЯ ВАЛЮТА',
      'settings.currencyRates': 'КУРСЫ (JSON)',
      'settings.currencySaved': 'Настройки валюты сохранены.',
      'settings.currencyInvalid': 'Курсы должны быть JSON-объектом положительных чисел с трёхбуквенными кодами.',
      'settings.languageSaved': 'Язык сохранён.',
      'settings.languageError': 'Не удалось сохранить язык. Повторите попытку.',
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
      'footer.goroutines': 'ГОРУТИНЫ',
      'footer.version': 'ВЕРСИЯ',
      'common.close': 'ЗАКРЫТЬ',
      'common.search': 'Поиск...',
      'common.noMatches': 'Нет совпадений по фильтру.',
      'common.save': 'СОХРАНИТЬ',
      'common.cancel': 'ОТМЕНА',
      'common.create': 'СОЗДАТЬ',
      'common.edit': 'ИЗМЕНИТЬ',
      'common.delete': 'УДАЛИТЬ',
      'common.confirmDelete': 'ПОДТВЕРДИТЬ УДАЛЕНИЕ?',
      'common.copy': 'КОПИРОВАТЬ',
      'common.copied': 'СКОПИРОВАНО',
      'common.done': 'ГОТОВО',
      'common.working': 'ВЫПОЛНЯЕТСЯ...',
      'common.saved': 'Сохранено.',
      'common.failed': 'Запрос не выполнен. Повторите попытку.',
      'common.none': 'НЕТ',
      'common.all': 'ВСЕ',
      'common.optional': 'ОПЦИОНАЛЬНО',
      'common.hours': 'ЧАСЫ',
      'common.provider': 'ПРОВАЙДЕР',
      'common.model': 'МОДЕЛЬ',
      'common.locked': 'ЗАЩИЩЕНО',
      'providers.add': '[ + ДОБАВИТЬ ПРОВАЙДЕРА ]',
      'providers.createTitle': 'НОВЫЙ ПРОВАЙДЕР',
      'providers.editTitle': 'ИЗМЕНИТЬ ПРОВАЙДЕРА',
      'providers.name': 'ИМЯ',
      'providers.type': 'ТИП',
      'providers.baseUrl': 'BASE URL',
      'providers.authScheme': 'СХЕМА АВТОРИЗАЦИИ',
      'providers.proxyPool': 'ПУЛ ПРОКСИ',
      'providers.rotationLabel': 'РОТАЦИЯ',
      'providers.killSwitch': 'СТРОГИЙ IP LOCK',
      'providers.killSwitchOff': 'IP LOCK ВЫКЛ',
      'providers.enabledLabel': 'ВКЛЮЧЕН',
      'providers.autoSync': 'АВТОСИНХР. МОДЕЛЕЙ',
      'providers.apiKeys': 'API-КЛЮЧИ, ПО ОДНОМУ В СТРОКЕ',
      'providers.presets': 'ПРЕСЕТЫ',
      'providers.presetHint': 'Сверьте параметры подключения с документацией провайдера.',
      'providers.compat': 'JSON СОВМЕСТИМОСТИ',
      'providers.compatPreset': 'ПРЕСЕТ СОВМЕСТИМОСТИ',
      'providers.compatNone': 'НЕТ',
      'providers.compatHint': 'Необязательно. Правки полей, ролей, auth и путей.',
      'providers.compatInvalid': 'Некорректный JSON совместимости.',
      'providers.killSwitchNeedsPool': 'Строгий IP lock требует пул прокси.',
      'providers.addKey': 'ДОБАВИТЬ КЛЮЧ',
      'providers.keyName': 'ИМЯ',
      'providers.keySecret': 'API-КЛЮЧ',
      'providers.keyWeight': 'ВЕС',
      'providers.keySticky': 'STICKY-ПРОКСИ',
      'providers.keySecretKeep': 'оставьте пустым, чтобы сохранить',
      'providers.keyQuota': 'ЗАПРОСОВ / 5Ч',
      'providers.keyQuotaWindow': 'ОКНО, ЧАСЫ',
      'providers.quotaAction': 'КВОТА',
      'providers.pause': 'ПАУЗА',
      'providers.activate': 'АКТИВИРОВАТЬ',
      'providers.deleteProvider': 'УДАЛИТЬ ПРОВАЙДЕРА',
      'providers.deleteConfirm': 'УДАЛИТЬ ПРОВАЙДЕРА?',
      'providers.syncModels': 'СИНХРОНИЗИРОВАТЬ С API',
      'providers.addModel': '[ + МОДЕЛЬ ]',
      'providers.modelId': 'ID МОДЕЛИ',
      'providers.modelAlias': 'АЛИАС',
      'providers.modelModality': 'МОДАЛЬНОСТИ',
      'providers.modalityRequired': 'Выберите хотя бы одну модальность.',
      'modalities.chat': 'ЧАТ',
      'modalities.embedding': 'ЭМБЕДДИНГ',
      'modalities.tts': 'TTS',
      'modalities.stt': 'STT',
      'modalities.image': 'ИЗОБРАЖЕНИЯ',
      'modalities.video': 'ВИДЕО',
      'modalities.rerank': 'РЕРАНК',
      'providers.modelInput': 'ВХОД / 1M',
      'providers.modelOutput': 'ВЫХОД / 1M',
      'providers.modelCurrency': 'ВАЛЮТА',
      'providers.modelContext': 'КОНТЕКСТ',
      'providers.upstreamTitle': 'ВЫБОР СУБ-ПРОВАЙДЕРА',
      'providers.upstreamOrder': 'ПРИОРИТЕТ (SUB-PROVIDERS)',
      'providers.upstreamIgnore': 'ИСКЛЮЧИТЬ',
      'providers.upstreamQuant': 'КВАНТИЗАЦИИ',
      'providers.upstreamFallbacks': 'РАЗРЕШИТЬ ФОЛЛБЭКИ',
      'providers.upstreamSort': 'СОРТИРОВКА',
      'providers.upstreamExtraBody': 'EXTRA BODY (JSON)',
      'providers.upstreamExtraHeaders': 'EXTRA HEADERS (JSON)',
      'providers.upstreamDefault': 'ПО УМОЛЧАНИЮ',
      'providers.upstreamYes': 'ДА',
      'providers.upstreamNo': 'НЕТ',
      'providers.upstreamSortPrice': 'ЦЕНА',
      'providers.upstreamSortThroughput': 'СКОРОСТЬ',
      'providers.upstreamSortLatency': 'ЗАДЕРЖКА',
      'providers.upstreamHint': 'Списки через запятую. Extra body и headers: JSON-объекты.',
      'providers.upstreamInvalidJson': 'Extra body или headers: не JSON-объект.',
      'providers.subProvider': 'СУБ-ПРОВАЙДЕР: {value}',
      'providers.modelEnabled': 'ВКЛЮЧЕНА',
      'providers.createModel': 'НОВАЯ МОДЕЛЬ',
      'providers.editModel': 'ИЗМЕНИТЬ МОДЕЛЬ',
      'providers.syncDone': 'СИНХР.: +{added} / ВСЕГО {total}',
      'providers.keyCreated': 'Ключ добавлен.',
      'providers.providerSaved': 'Провайдер сохранён.',
      'providers.modelSaved': 'Модель сохранена.',
      'providers.deleteModel': 'УДАЛИТЬ МОДЕЛЬ',
      'providers.deleteModelConfirm': 'УДАЛИТЬ МОДЕЛЬ?',
      'providers.stickyNone': 'БЕЗ STICKY',
      'providers.quotaNone': 'БЕЗ ЛИМИТА',
      'providers.rotation.round_robin': 'КРУГОВАЯ',
      'providers.rotation.least_used': 'МИН. ИСПОЛЬЗОВАНИЕ',
      'providers.rotation.failover': 'FAILOVER',
      'providers.auth.bearer': 'BEARER',
      'providers.auth.x-api-key': 'X-API-KEY',
      'providers.auth.x-goog-api-key': 'X-GOOG-API-KEY',
      'providers.auth.none': 'НЕТ',
      'combos.add': '[ + НОВОЕ КОМБО ]',
      'combos.createTitle': 'НОВОЕ КОМБО',
      'combos.editTitle': 'ИЗМЕНИТЬ КОМБО',
      'combos.name': 'ИМЯ',
      'combos.strategyLabel': 'СТРАТЕГИЯ',
      'combos.steps': 'ШАГИ',
      'combos.addStep': '[ + ДОБАВИТЬ ШАГ ]',
      'combos.step': 'ШАГ {n}',
      'combos.provider': 'ПРОВАЙДЕР',
      'combos.model': 'МОДЕЛЬ',
      'combos.condition': 'УСЛОВИЕ',
      'combos.contextThreshold': 'ПОРОГ КОНТЕКСТА',
      'combos.longContextModel': 'МОДЕЛЬ ДЛЯ ДЛИННОГО КОНТЕКСТА',
      'combos.imageModel': 'МОДЕЛЬ ДЛЯ ИЗОБРАЖЕНИЙ',
      'combos.moveUp': 'ПЕРЕМЕСТИТЬ ВВЕРХ',
      'combos.moveDown': 'ПЕРЕМЕСТИТЬ ВНИЗ',
      'combos.removeStep': 'УДАЛИТЬ ШАГ',
      'combos.delete': 'УДАЛИТЬ КОМБО',
      'combos.deleteConfirm': 'УДАЛИТЬ КОМБО?',
      'combos.needStep': 'Добавьте хотя бы один шаг.',
      'combos.noModel': 'Выберите модель.',
      'clientKeys.add': '[ + ВЫПУСТИТЬ КЛЮЧ ]',
      'clientKeys.createTitle': 'ВЫПУСК КЛИЕНТСКОГО КЛЮЧА',
      'clientKeys.editTitle': 'ИЗМЕНИТЬ КЛИЕНТСКИЙ КЛЮЧ',
      'clientKeys.name': 'ИМЯ',
      'clientKeys.allowedModels': 'РАЗРЕШЁННЫЕ МОДЕЛИ',
      'clientKeys.pickerAll': 'ВСЕ МОДЕЛИ',
      'clientKeys.pickerSelected': 'ВЫБРАНО: {count}',
      'clientKeys.modelsSearch': 'ПОИСК МОДЕЛЕЙ',
      'clientKeys.modelsLoading': 'Загрузка моделей...',
      'clientKeys.modelsEmpty': 'Моделей пока нет. Сначала добавьте модель провайдера.',
      'clientKeys.modelsNoMatch': 'Ничего не найдено.',
      'clientKeys.modelsClear': 'СБРОСИТЬ ВЫБОР',
      'clientKeys.revoke': 'ОТОЗВАТЬ',
      'clientKeys.activate': 'АКТИВИРОВАТЬ',
      'clientKeys.revoked': 'Ключ отозван.',
      'clientKeys.activated': 'Ключ активирован.',
      'clientKeys.reissue': 'ПЕРЕВЫПУСТИТЬ',
      'clientKeys.reissueConfirm': 'ЗАМЕНИТЬ СЕКРЕТ?',
      'clientKeys.reissued': 'Ключ перевыпущен. Старый секрет больше не работает.',
      'clientKeys.rpm': 'ЛИМИТ RPM',
      'clientKeys.rpd': 'ЛИМИТ RPD (24Ч)',
      'clientKeys.allowedIps': 'РАЗРЕШЁННЫЕ IP / CIDR',
      'clientKeys.allowedIpsHint': 'Через запятую. Пусто: любой адрес.',
      'clientKeys.tpm': 'ЛИМИТ TPM',
      'clientKeys.budgetField': 'ЛИМИТ БЮДЖЕТА',
      'clientKeys.resetPeriod': 'ПЕРИОД СБРОСА',
      'clientKeys.cache': 'КЭШ ОТВЕТОВ',
      'clientKeys.active': 'АКТИВЕН',
      'clientKeys.issue': 'ВЫПУСТИТЬ',
      'clientKeys.issuedTitle': 'КЛЮЧ ВЫПУЩЕН',
      'clientKeys.issuedHint': 'Скопируйте ключ сейчас. Он показывается только один раз.',
      'clientKeys.copy': 'КОПИРОВАТЬ КЛЮЧ',
      'clientKeys.copied': 'СКОПИРОВАНО',
      'clientKeys.delete': 'УДАЛИТЬ',
      'clientKeys.deleteConfirm': 'УДАЛИТЬ КЛЮЧ?',
      'clientKeys.saved': 'Ключ сохранён.',
      'clientKeys.noLimit': 'БЕЗ ЛИМИТА',
      'serverErrors.kill_switch_requires_pool': 'Назначьте пул прокси, чтобы включить IP LOCK.',
      'serverErrors.proxy_in_use_by_sticky_key': 'Прокси закреплён за ключом провайдера.',
      'serverErrors.pool_in_use_by_sticky_key': 'К прокси в этом пуле привязан ключ провайдера.',
      'proxies.add': '[ + СОЗДАТЬ ПУЛ ]',
      'proxies.createTitle': 'НОВЫЙ ПРОКСИ-ПУЛ',
      'proxies.editTitle': 'ИЗМЕНИТЬ ПРОКСИ-ПУЛ',
      'proxies.name': 'ИМЯ',
      'proxies.strategyLabel': 'СТРАТЕГИЯ',
      'proxies.healthUrl': 'URL ПРОВЕРКИ',
      'proxies.intervalLabel': 'ИНТЕРВАЛ (СЕК)',
      'proxies.import': 'МАССОВЫЙ ИМПОРТ',
      'proxies.importHint': 'По одному в строке: protocol://user:pass@ip:port',
      'proxies.ping': 'ПИНГ',
      'proxies.delete': 'УДАЛИТЬ ПУЛ',
      'proxies.deleteConfirm': 'УДАЛИТЬ ПУЛ?',
      'proxies.proxyEdit': 'ИЗМЕНИТЬ ПРОКСИ',
      'proxies.proxyDelete': 'УДАЛИТЬ ПРОКСИ',
      'proxies.proxyDeleteConfirm': 'УДАЛИТЬ ПРОКСИ?',
      'proxies.proxyForceUnbind': 'ПРОКСИ ЗАКРЕПЛЁН. ОТВЯЗАТЬ КЛЮЧ И УДАЛИТЬ?',
      'proxies.url': 'URL ПРОКСИ',
      'proxies.addProxy': '[ + ПРОКСИ ]',
      'proxies.proxyCreateTitle': 'НОВЫЙ ПРОКСИ',
      'proxies.proxyEditTitle': 'ИЗМЕНИТЬ ПРОКСИ',
      'proxies.host': 'ХОСТ',
      'proxies.port': 'ПОРТ',
      'proxies.username': 'ПОЛЬЗОВАТЕЛЬ',
      'proxies.password': 'ПАРОЛЬ',
      'proxies.passwordHint': 'Пусто: оставить текущий пароль.',
      'proxies.passwordSet': 'ПАРОЛЬ: ЗАДАН',
      'proxies.passwordNone': 'ПАРОЛЬ: НЕТ',
      'proxies.hostRequired': 'Укажите хост и порт.',
      'proxies.saved': 'Пул сохранён.',
      'proxies.imported': 'ИМПОРТ: {added}, ПРОПУЩЕНО: {invalid}',
      'proxies.pingDone': 'ПИНГ ЗАВЕРШЁН',
      'proxies.strategy.round_robin': 'КРУГОВАЯ',
      'proxies.strategy.random': 'СЛУЧАЙНАЯ',
      'proxies.strategy.sticky': 'STICKY',
      'settings.add': '[ + ДОБАВИТЬ НАСТРОЙКУ ]',
      'settings.changePassword': '[ СМЕНИТЬ ПАРОЛЬ ]',
      'settings.createTitle': 'НОВАЯ НАСТРОЙКА',
      'settings.editTitle': 'ИЗМЕНИТЬ НАСТРОЙКУ',
      'settings.delete': 'УДАЛИТЬ',
      'settings.deleteConfirm': 'УДАЛИТЬ НАСТРОЙКУ?',
      'settings.passwordTitle': 'СМЕНА ПАРОЛЯ АДМИНИСТРАТОРА',
      'settings.newPassword': 'НОВЫЙ ПАРОЛЬ',
      'settings.confirmPassword': 'ПОДТВЕРДИТЕ ПАРОЛЬ',
      'settings.passwordMismatch': 'Пароли не совпадают.',
      'settings.passwordChanged': 'Пароль изменён.',
      'settings.passwordWeak': 'Минимум 8 символов.',
      'settings.saved': 'Настройка сохранена.',
    },
  }

  const $ = (id) => document.getElementById(id)
  const login = $('login')
  const app = $('app')

  let lang = initialLanguage()
  let stream = null
  let statusTimer = null
  let liveSeedTimer = null
  let liveSeeding = false
  let currentSection = 'overview'
  let liveEvents = []
  let livePaused = false
  let streamLive = false
  let loginErrorKey = 'auth.invalid'
  let languageStatusKey = ''
  let languageStatusError = false
  let languageStatusTimer = null
  let adminProviders = []
  let adminPools = []
  let adminProxies = []
  let compatPresets = []
  let sectionData = {}
  let sectionMatchers = {}
  let sectionRenderers = {}
  let drawerReturnFocus = null
  let drawerOnClose = null
  const noticeTimers = {}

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
    syncPauseLabel()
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
    if (liveSeedTimer) {
      clearInterval(liveSeedTimer)
      liveSeedTimer = null
    }
  }

  function showApp() {
    login.hidden = true
    app.hidden = false
    if (!stream) startStream()
    loadCompatPresets()
    if (!statusTimer) statusTimer = setInterval(refreshStatus, 5000)
    if (!liveSeedTimer) {
      liveSeedTimer = setInterval(() => {
        if (currentSection === 'logs' && !$('live-view').hidden) seedLiveRows()
      }, 5000)
    }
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
    if (!response.ok) {
      let error = null
      try {
        const payload = await response.json()
        error = payload && payload.error ? payload.error : null
      } catch {
        // A failed response without a JSON body keeps the status only.
      }
      return { ok: false, status: response.status, error }
    }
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
    $('foot-proxies').textContent = proxies
    $('foot-currency').textContent = status.currency || '-'

    $('card-requests').textContent =
      formatNumber(status.requests_24h || 0) + ' (' + formatNumber(status.rpm || 0) + ' RPM)'
    $('card-cost').textContent =
      formatDecimal(status.cost_24h || 0, 2) + ' / ' + formatDecimal(status.saved_cost_24h || 0, 2)
    const hitRate = Math.round((status.cache_hit_rate || 0) * 100)
    $('card-cache').textContent = hitRate + '% | ' + formatNumber(Math.round(status.avg_ttft_ms || 0)) + ' ms'
    $('card-keys').textContent = (status.active_client_keys || 0) + ' / ' + proxies

    const mb = (status.rss_bytes / (1024 * 1024)).toFixed(1) + ' MB'
    $('foot-rss').textContent = mb
    $('foot-goroutines').textContent = status.goroutines || 0
    $('foot-uptime').textContent = formatDuration(status.uptime_seconds)
    $('foot-version').textContent = status.version || '-'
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
      loadCurrencyPanel()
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
  }

  function syncPauseLabel() {
    const button = $('live-pause')
    if (!button) return
    button.textContent = t(livePaused ? 'logs.resume' : 'logs.pause')
    button.setAttribute('aria-pressed', String(livePaused))
  }

  function startStream() {
    stream = new EventSource('/admin/logs/stream', { withCredentials: true })
    stream.onopen = () => {
      setStreamState(true)
      seedLiveRows()
    }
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

  function sameLiveEvent(a, b) {
    if (a.ID && b.ID) return a.ID === b.ID
    const at = a.CreatedAt ? Math.floor(new Date(a.CreatedAt).getTime() / 1000) : 0
    const bt = b.CreatedAt ? Math.floor(new Date(b.CreatedAt).getTime() / 1000) : 0
    return (
      at === bt &&
      a.ClientKeyID === b.ClientKeyID &&
      a.ModelRequested === b.ModelRequested &&
      a.StatusCode === b.StatusCode &&
      a.DurationMs === b.DurationMs
    )
  }

  function addRow(entry) {
    if (liveEvents.some((existing) => sameLiveEvent(existing, entry))) return
    liveEvents.unshift(entry)
    if (liveEvents.length > 200) liveEvents.pop()
    syncLiveClientOptions(entry)
    if (!livePaused) rerenderLiveRows()
  }

  async function seedLiveRows() {
    if (liveSeeding) return
    liveSeeding = true
    try {
      const result = await api('/admin/logs?limit=50')
      if (!result.ok) return
      let changed = false
      for (const row of result.data.data || []) {
        const index = liveEvents.findIndex((existing) => sameLiveEvent(existing, row))
        if (index >= 0) {
          if (!liveEvents[index].ID && row.ID) {
            liveEvents[index] = row
            changed = true
          }
          continue
        }
        liveEvents.push(row)
        syncLiveClientOptions(row)
        changed = true
      }
      if (!changed) return
      liveEvents.sort((a, b) => {
        const at = a.CreatedAt ? new Date(a.CreatedAt).getTime() : 0
        const bt = b.CreatedAt ? new Date(b.CreatedAt).getTime() : 0
        return bt - at || (b.ID || 0) - (a.ID || 0)
      })
      if (liveEvents.length > 200) liveEvents.length = 200
      rerenderLiveRows()
    } finally {
      liveSeeding = false
    }
  }

  function syncLiveClientOptions(entry) {
    const control = $('live-filter-client')
    if (!control || !entry.ClientKeyName) return
    control.addOption({ value: entry.ClientKeyName, label: entry.ClientKeyName })
  }

  function liveFilters() {
    return {
      model: $('live-filter-model').value.trim().toLowerCase(),
      ip: $('live-filter-ip').value.trim().toLowerCase(),
      client: $('live-filter-client').value,
      status: $('live-filter-status').value,
      cache: $('live-filter-cache').checked,
    }
  }

  function liveMatch(entry, filter) {
    if (filter.model && !String(entry.ModelRequested || '').toLowerCase().includes(filter.model)) return false
    if (filter.ip && !String(entry.ClientIP || '').toLowerCase().includes(filter.ip)) return false
    if (filter.client && entry.ClientKeyName !== filter.client) return false
    if (filter.cache && !entry.CacheHit) return false
    if (filter.status) {
      const code = entry.StatusCode || 0
      if (filter.status === '2xx' && !(code >= 200 && code < 300)) return false
      if (filter.status === '4xx' && !(code >= 400 && code < 500)) return false
      if (filter.status === '5xx' && !(code >= 500 && code < 600)) return false
    }
    return true
  }

  function rerenderLiveRows() {
    const rows = $('rows')
    const filter = liveFilters()
    rows.textContent = ''
    for (const entry of liveEvents) {
      if (liveMatch(entry, filter)) rows.append(renderRow(entry))
    }
    $('empty').hidden = rows.children.length > 0
  }

  function renderRow(entry, withDetails) {
    const row = document.createElement('tr')
    const time = formatClock(entry.CreatedAt)
    row.title = entry.CreatedAt ? formatDateTime(entry.CreatedAt) : time

    const statusCell = cell(entry.StatusCode, statusClass(entry.StatusCode))
    if (entry.CacheHit) statusCell.append(' ', badge(t('logs.cacheHit'), 'cache'))

    row.append(
      cell(time),
      statusCell,
      cell(entry.ClientKeyName || '-'),
      cell(entry.ClientIP || '-'),
      cell(entry.ModelRequested || '-'),
      cell(entry.ProviderKeyName || '-'),
      cell(entry.Modality || '-'),
      cell(latencySummary(entry)),
      cell(tokenSummary(entry)),
      cell(cost(entry), entry.CacheHit ? 'status-ok' : ''),
    )
    if (entry.ErrorMessage) row.title = entry.ErrorMessage
    if (withDetails) {
      const details = el('td')
      const open = smallButton(t('logs.open'), () => openLogDetail(entry, open))
      open.setAttribute('aria-label', t('logs.openAria', { id: entry.ID }))
      details.append(open)
      row.append(details)
      row.classList.add('log-row')
      row.addEventListener('click', (event) => {
        if (event.target.closest('button, a')) return
        openLogDetail(entry, open)
      })
    }
    return row
  }

  function openLogDetail(entry, trigger) {
    openDrawer(t('logs.detailTitle', { id: entry.ID }), (body) => {
      const status = el('span', 'detail-status')
      status.append(badge(String(entry.StatusCode), statusClass(entry.StatusCode)))
      if (entry.CacheHit) status.append(' ', badge(t('logs.cacheHit'), 'cache'))

      const addSection = (titleKey, rows) => {
        const section = el('section', 'detail-section')
        section.append(el('h2', '', t(titleKey)))
        const list = el('dl', 'detail-list')
        for (const [label, value] of rows) {
          const row = el('div', 'detail-row')
          row.append(el('dt', '', label), detailValue(value))
          list.append(row)
        }
        section.append(list)
        body.append(section)
      }

      addSection('logs.sectionRequest', [
        [t('logs.requestId'), entry.ID ? '#' + entry.ID : '-'],
        [t('logs.time'), formatDateTime(entry.CreatedAt)],
        [t('logs.status'), status],
        [t('logs.clientKey'), nameWithID(entry.ClientKeyName, entry.ClientKeyID)],
        [t('logs.clientIp'), entry.ClientIP || '-'],
        [t('logs.modality'), entry.Modality || '-'],
        [t('logs.stream'), entry.Stream ? 'ON' : 'OFF'],
      ])
      addSection('logs.sectionRouting', [
        [t('logs.provider'), nameWithID(entry.ProviderName, entry.ProviderID)],
        [t('logs.subProvider'), entry.SubProvider || '-'],
        [t('logs.providerKey'), nameWithID(entry.ProviderKeyName, entry.ProviderKeyID)],
        [t('logs.modelRequested'), entry.ModelRequested || '-'],
        [t('logs.modelUsed'), entry.ModelUsed || '-'],
        [t('logs.proxyUsed'), entry.ProxyUsed || '-'],
      ])
      addSection('logs.sectionUsage', [
        [t('logs.ttft'), entry.TTFTms ? entry.TTFTms + t('time.ms') : '-'],
        [t('logs.duration'), (entry.DurationMs || 0) + t('time.ms')],
        [t('logs.promptTokens'), formatNumber(entry.PromptTokens || 0)],
        [t('logs.completionTokens'), formatNumber(entry.CompletionTokens || 0)],
        [t('logs.savedTokens'), formatNumber(entry.SavedTokens || 0)],
        [t('logs.cost'), formatDecimal(entry.Cost || 0, 6)],
      ])
      if (entry.ErrorMessage) {
        const section = el('section', 'detail-section')
        section.append(el('h2', '', t('logs.error')), el('p', 'detail-error', entry.ErrorMessage))
        body.append(section)
      }
    }, null, trigger)
  }

  function detailValue(value) {
    const dd = el('dd')
    if (value instanceof Node) dd.append(value)
    else dd.textContent = value === undefined || value === null || value === '' ? '-' : String(value)
    return dd
  }

  function nameWithID(name, id) {
    if (name && id) return name + ' #' + id
    if (name) return name
    if (id) return '#' + id
    return '-'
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

  async function loadSection(name, path, render, match) {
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

  function searchValue(name) {
    const input = $(name + '-search')
    return input ? input.value.trim().toLowerCase() : ''
  }

  function renderStoredSection(name) {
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

  function flattenProxies() {
    const flat = []
    for (const pool of adminPools) {
      for (const proxy of pool.Proxies || []) {
        flat.push({ ...proxy, poolID: pool.ID, poolName: pool.Name })
      }
    }
    return flat
  }

  function matchProviders(provider, term) {
    const parts = [provider.Name, provider.Type, provider.BaseURL, provider.KeyRotation, provider.AuthScheme]
    for (const key of provider.Keys || []) parts.push(key.Name, key.KeyHint)
    for (const model of provider.Models || []) parts.push(model.ModelID, model.Alias)
    return parts.join(' ').toLowerCase().includes(term)
  }

  function matchCombos(combo, term) {
    const parts = [combo.Name, String(combo.Strategy || '')]
    for (const target of combo.Targets || []) parts.push(target.Model)
    return parts.join(' ').toLowerCase().includes(term)
  }

  function matchClientKeys(key, term) {
    const parts = [key.Name, key.KeyPrefix, key.ResetPeriod]
    parts.push(...(key.AllowedModels || []))
    return parts.join(' ').toLowerCase().includes(term)
  }

  function matchProxies(pool, term) {
    const parts = [pool.Name, pool.Strategy, pool.HealthCheckURL]
    for (const proxy of pool.Proxies || []) parts.push(proxy.URL, proxy.Protocol)
    return parts.join(' ').toLowerCase().includes(term)
  }

  function matchSettings(setting, term) {
    return String(setting.Key + ' ' + setting.Value).toLowerCase().includes(term)
  }

  async function loadCompatPresets() {
    if (compatPresets.length) return
    const result = await api('/admin/compat-presets')
    if (result.ok) compatPresets = result.data.data || []
  }

  async function loadProviders() {
    setSectionState('providers', 'loading')
    const [providersResult, poolsResult] = await Promise.all([
      api('/admin/providers'),
      api('/admin/proxies'),
    ])
    if (!providersResult.ok) {
      if (!providersResult.unauthorized) setSectionState('providers', 'error')
      return
    }
    adminProviders = providersResult.data.data || []
    if (poolsResult.ok) {
      adminPools = poolsResult.data.data || []
      adminProxies = flattenProxies()
    }
    sectionData.providers = adminProviders
    sectionRenderers.providers = renderProvider
    sectionMatchers.providers = matchProviders
    renderStoredSection('providers')
  }

  const loadQuotas = () => loadSection('quotas', '/admin/quotas', renderQuota)
  async function loadCombos() {
    setSectionState('combos', 'loading')
    const [combosResult, providersResult] = await Promise.all([
      api('/admin/combos'),
      api('/admin/providers'),
    ])
    if (!combosResult.ok) {
      if (!combosResult.unauthorized) setSectionState('combos', 'error')
      return
    }
    if (providersResult.ok) adminProviders = providersResult.data.data || []
    sectionData.combos = combosResult.data.data || []
    sectionRenderers.combos = renderCombo
    sectionMatchers.combos = matchCombos
    renderStoredSection('combos')
  }
  const loadClientKeys = () => loadSection('client-keys', '/admin/client-keys', renderClientKey, matchClientKeys)
  const loadProxies = () => loadSection('proxies', '/admin/proxies', renderPool, matchProxies)
  const loadSettings = () => loadSection('settings', '/admin/settings', renderSetting, matchSettings)

  const providerPresets = [
    { label: 'Anthropic', name: 'anthropic', type: 'anthropic', base: 'https://api.anthropic.com', auth: 'x-api-key' },
    { label: 'OpenAI', name: 'openai', type: 'openai', base: 'https://api.openai.com', auth: 'bearer' },
    { label: 'Gemini', name: 'gemini', type: 'gemini', base: 'https://generativelanguage.googleapis.com', auth: 'x-goog-api-key' },
    { label: 'Mistral', name: 'mistral', type: 'mistral', base: 'https://api.mistral.ai', auth: 'bearer', compatPreset: 'mistral' },
    { label: 'DeepSeek', name: 'deepseek', type: 'deepseek', base: 'https://api.deepseek.com', auth: 'bearer', compatPreset: 'deepseek' },
    { label: 'OpenRouter', name: 'openrouter', type: 'openrouter', base: 'https://openrouter.ai/api', auth: 'bearer', compatPreset: 'openrouter' },
    { label: 'OpenCode Go', name: 'opencode-go', type: 'opencode-go', base: 'https://opencode.ai/inference/go', auth: 'bearer', compatPreset: 'opencode-go' },
    { label: 'Groq', name: 'groq', type: 'groq', base: 'https://api.groq.com/openai', auth: 'bearer' },
    { label: 'Ollama', name: 'ollama', type: 'ollama', base: 'http://localhost:11434', auth: 'none' },
    { label: 'Custom', name: 'custom', type: 'custom', base: '', auth: 'bearer' },
  ]

  function defaultAuthForType(providerType) {
    if (providerType === 'anthropic') return 'x-api-key'
    if (providerType === 'gemini') return 'x-goog-api-key'
    if (providerType === 'ollama') return 'none'
    return 'bearer'
  }

  function authOptions() {
    return [
      { value: 'bearer', label: t('providers.auth.bearer') },
      { value: 'x-api-key', label: t('providers.auth.x-api-key') },
      { value: 'x-goog-api-key', label: t('providers.auth.x-goog-api-key') },
      { value: 'none', label: t('providers.auth.none') },
    ]
  }

  function rotationOptions() {
    return [
      { value: 'round_robin', label: t('providers.rotation.round_robin') },
      { value: 'least_used', label: t('providers.rotation.least_used') },
      { value: 'failover', label: t('providers.rotation.failover') },
    ]
  }

  function poolOptions(selected) {
    const options = [{ value: 0, label: t('providers.direct') }]
    for (const pool of adminPools) options.push({ value: pool.ID, label: pool.Name })
    if (selected && !options.some((option) => Number(option.value) === Number(selected))) {
      options.push({ value: selected, label: 'POOL ' + selected })
    }
    return options
  }

  function proxyOptions() {
    const options = [{ value: 0, label: t('providers.stickyNone') }]
    for (const proxy of adminProxies) {
      options.push({ value: proxy.ID, label: proxy.poolName + ' // ' + proxy.URL })
    }
    return options
  }

  async function patchProvider(provider, patch) {
    const result = await api('/admin/providers/' + provider.ID, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    })
    if (!result.ok) {
      showApiNotice('providers', result)
    }
    loadProviders()
  }

  function renderProvider(provider) {
    const card = el('article', 'panel')
    const head = el('header', 'panel-head')
    const titleBlock = el('div')
    const title = el('h2', 'provider-name')
    title.append(el('span', '', provider.Name))

    const enabled = el('button', 'toggle ' + (provider.Enabled ? 'on' : ''), t(provider.Enabled ? 'status.enabled' : 'status.off'))
    enabled.type = 'button'
    enabled.setAttribute('aria-pressed', String(provider.Enabled))
    enabled.addEventListener('click', () => patchProvider(provider, { enabled: !provider.Enabled }))
    title.append(enabled)

    const lock = el('button', 'toggle ' + (provider.KillSwitch ? 'danger' : ''), t(provider.KillSwitch ? 'providers.killSwitch' : 'providers.killSwitchOff'))
    lock.type = 'button'
    lock.setAttribute('aria-pressed', String(provider.KillSwitch))
    lock.addEventListener('click', () => {
      if (!provider.KillSwitch && !provider.ProxyPoolID) {
        openProviderDrawer(provider)
        showDrawerError(t('providers.killSwitchNeedsPool'))
        return
      }
      patchProvider(provider, { kill_switch: !provider.KillSwitch })
    })
    title.append(lock)
    titleBlock.append(title, el('p', 'note mono', provider.Type + ' // ' + provider.BaseURL))

    const chips = el('div', 'chips mono')
    const rotationWrap = el('label', 'chip', t('providers.rotationLabel') + ' ')
    const rotation = makeSelect(rotationOptions(), provider.KeyRotation)
    rotation.addEventListener('change', () => patchProvider(provider, { key_rotation: rotation.value }))
    rotationWrap.append(rotation)
    chips.append(rotationWrap)

    const poolWrap = el('label', 'chip', t('providers.proxyPool') + ' ')
    const pool = makeSelect(poolOptions(provider.ProxyPoolID), provider.ProxyPoolID || 0)
    pool.addEventListener('change', () => patchProvider(provider, { proxy_pool_id: Number(pool.value) }))
    poolWrap.append(pool)
    chips.append(poolWrap)
    chips.append(chip(t('providers.models', { value: provider.ModelCount })))
    chips.append(actionMenu([
      {
        label: t('providers.addKey'),
        action: () => {
          const body = card.querySelector('.provider-keys tbody')
          if (body) openInlineKeyEditor(provider, body)
        },
      },
      { label: t('common.edit'), action: () => openProviderDrawer(provider) },
    ]))
    head.append(titleBlock, chips)
    card.append(head)

    card.append(renderProviderKeys(provider.Keys || [], provider))
    card.append(renderModels(provider))
    return card
  }

  function renderProviderKeys(keys, provider) {
    const wrap = el('div', 'table-wrap provider-keys')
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
        keyActionsCell(key, provider),
      )
      body.append(row)
    }
    if (!keys.length) {
      const row = el('tr')
      const td = cell(t('providers.noKeys'))
      td.colSpan = 8
      td.className = 'note'
      row.append(td)
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    return wrap
  }

  function keyActionsCell(key, provider) {
    const td = el('td')
    const path = '/admin/providers/' + provider.ID + '/keys/' + key.ID
    const items = []
    if (key.Status === 'cooldown' || key.Status === 'exhausted') {
      items.push({
        label: t('common.resetShort'),
        action: async () => {
          const result = await api(path + '/reset', { method: 'POST' })
          if (!result.ok) {
            showApiNotice('providers', result)
            return
          }
          loadProviders()
        },
      })
    }
    items.push({
      label: t(key.Status === 'disabled' ? 'providers.activate' : 'providers.pause'),
      action: () => patchKeyActive(provider.ID, key.ID, key.Status === 'disabled'),
    })
    items.push({
      label: t('common.edit'),
      action: () => openInlineKeyEdit(td.closest('tr'), provider, key),
    })
    items.push({
      label: t('providers.quotaAction'),
      action: () => toggleQuotaEditor(td.closest('tr'), provider, key),
    })
    items.push({
      label: t('common.delete'),
      confirmLabel: t('common.confirmDelete'),
      danger: true,
      action: async () => {
        const result = await api(path, { method: 'DELETE' })
        if (!result.ok) {
          showApiNotice('providers', result)
          return
        }
        loadProviders()
      },
    })
    td.append(actionMenu(items))
    return td
  }

  async function patchKeyActive(providerID, keyID, active) {
    const result = await api('/admin/providers/' + providerID + '/keys/' + keyID, {
      method: 'PATCH',
      body: JSON.stringify({ active }),
    })
    if (!result.ok) {
      showApiNotice('providers', result)
      return
    }
    loadProviders()
  }

  function inlineField(label, control) {
    const field = el('div', 'field')
    field.append(el('label', '', label), control)
    return field
  }

  function openInlineKeyEditor(provider, tbody) {
    const existing = tbody.querySelector('.key-add-editor')
    if (existing) {
      const input = existing.querySelector('input')
      if (input) input.focus()
      return
    }
    const row = el('tr', 'inline-editor key-add-editor')
    const td = el('td')
    td.colSpan = 8
    const form = el('div', 'inline-form')
    const name = makeInput('text', '', t('providers.keyName'))
    const secret = makeInput('password', '', t('providers.keySecret'))
    const weight = makeInput('number', '1', '1')
    weight.min = '1'
    const sticky = makeSelect(proxyOptions(), 0)
    const quota = makeInput('number', '', '0')
    quota.min = '0'
    const actions = el('div', 'actions')
    const cancel = smallButton(t('common.cancel'), () => row.remove())
    const save = smallButton(t('common.save'), async () => {
      save.disabled = true
      const result = await api('/admin/providers/' + provider.ID + '/keys', {
        method: 'POST',
        body: JSON.stringify({
          name: name.value.trim(),
          api_key: secret.value.trim(),
          weight: Number(weight.value) || 1,
          sticky_proxy_id: Number(sticky.value) || null,
          quota_requests: Number(quota.value) || 0,
          quota_window_seconds: Number(quota.value) > 0 ? 5 * 3600 : 0,
        }),
      })
      if (!result.ok) {
        showApiNotice('providers', result)
        save.disabled = false
        return
      }
      showNotice('providers', 'providers.keyCreated', false)
      loadProviders()
    })
    actions.append(save, cancel)
    form.append(
      inlineField(t('providers.keyName'), name),
      inlineField(t('providers.keySecret'), secret),
      inlineField(t('providers.keyWeight'), weight),
      inlineField(t('providers.keySticky'), sticky),
      inlineField(t('providers.keyQuota'), quota),
      actions,
    )
    td.append(form)
    row.append(td)
    tbody.append(row)
    name.focus()
  }

  function openInlineKeyEdit(tr, provider, key) {
    const tbody = tr.parentElement
    tbody.querySelectorAll('.inline-editor').forEach((node) => node.remove())
    const row = el('tr', 'inline-editor key-edit-editor')
    const td = el('td')
    td.colSpan = 8
    const form = el('div', 'inline-form')
    const name = makeInput('text', key.Name)
    const secret = makeInput('password', '')
    secret.placeholder = t('providers.keySecretKeep')
    const weight = makeInput('number', key.Weight, '1')
    weight.min = '1'
    const sticky = makeSelect(proxyOptions(), key.StickyProxyID || 0)
    const requests = makeInput('number', key.QuotaRequests || '', '0')
    requests.min = '0'
    const tokens = makeInput('number', key.QuotaTokens || '', '0')
    tokens.min = '0'
    const hours = makeInput('number', key.QuotaWindow ? Math.round(key.QuotaWindow / 3600) : 5, '5')
    hours.min = '1'
    const actions = el('div', 'actions')
    const cancel = smallButton(t('common.cancel'), () => row.remove())
    const save = smallButton(t('common.save'), async () => {
      save.disabled = true
      const result = await api('/admin/providers/' + provider.ID + '/keys/' + key.ID, {
        method: 'PUT',
        body: JSON.stringify({
          name: name.value.trim(),
          api_key: secret.value.trim(),
          weight: Number(weight.value) || 1,
          sticky_proxy_id: Number(sticky.value) || null,
          quota_requests: Number(requests.value) || 0,
          quota_tokens: Number(tokens.value) || 0,
          quota_window_seconds: (Number(requests.value) || Number(tokens.value)) ? (Number(hours.value) || 5) * 3600 : 0,
        }),
      })
      if (!result.ok) {
        showApiNotice('providers', result)
        save.disabled = false
        return
      }
      showNotice('providers', 'providers.keyCreated', false)
      loadProviders()
    })
    actions.append(save, cancel)
    form.append(
      inlineField(t('providers.keyName'), name),
      inlineField(t('providers.keySecret'), secret),
      inlineField(t('providers.keyWeight'), weight),
      inlineField(t('providers.keySticky'), sticky),
      inlineField(t('providers.keyQuota'), requests),
      inlineField(t('quotas.tokens'), tokens),
      inlineField(t('common.hours'), hours),
      actions,
    )
    td.append(form)
    row.append(td)
    tr.after(row)
    name.focus()
  }

  function toggleQuotaEditor(tr, provider, key) {
    if (!tr) return
    const tbody = tr.parentElement
    const existing = tbody.querySelector('.quota-editor')
    if (existing) existing.remove()
    if (existing && existing.dataset.keyID === String(key.ID)) return

    const row = el('tr', 'inline-editor quota-editor')
    row.dataset.keyID = String(key.ID)
    const td = el('td')
    td.colSpan = 8
    const form = el('div', 'inline-form')
    const requests = makeInput('number', key.QuotaRequests || '', '0')
    requests.min = '0'
    const tokens = makeInput('number', key.QuotaTokens || '', '0')
    tokens.min = '0'
    const hours = makeInput('number', key.QuotaWindow ? Math.round(key.QuotaWindow / 3600) : 5, '5')
    hours.min = '1'
    const actions = el('div', 'actions')
    const cancel = smallButton(t('common.cancel'), () => row.remove())
    const save = smallButton(t('common.save'), async () => {
      save.disabled = true
      const result = await api('/admin/providers/' + provider.ID + '/keys/' + key.ID + '/quota', {
        method: 'PUT',
        body: JSON.stringify({
          requests: Number(requests.value) || 0,
          tokens: Number(tokens.value) || 0,
          window_seconds: (Number(requests.value) || Number(tokens.value)) ? (Number(hours.value) || 5) * 3600 : 0,
        }),
      })
      if (!result.ok) {
        showApiNotice('providers', result)
        save.disabled = false
        return
      }
      loadProviders()
    })
    actions.append(save, cancel)
    form.append(
      inlineField(t('quotas.requests'), requests),
      inlineField(t('quotas.tokens'), tokens),
      inlineField(t('common.hours'), hours),
      actions,
    )
    td.append(form)
    row.append(td)
    tr.after(row)
    requests.focus()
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

  const modalityOrder = ['chat', 'embedding', 'tts', 'stt', 'image', 'video', 'rerank']
  const modalityLabels = {
    chat: 'modalities.chat',
    embedding: 'modalities.embedding',
    tts: 'modalities.tts',
    stt: 'modalities.stt',
    image: 'modalities.image',
    video: 'modalities.video',
    rerank: 'modalities.rerank',
  }
  const modalityPaths = {
    chat: '<path d="M2.5 3.5h11v7h-5.5L4.5 13v-2.5h-2z"/>',
    embedding: '<circle cx="4" cy="8" r="1.5"/><circle cx="12" cy="4" r="1.5"/><circle cx="12" cy="12" r="1.5"/><path d="m5.3 7.4 5.4-2.8M5.3 8.6l5.4 2.8"/>',
    tts: '<path d="M3 6h2l3-2.5v9L5 10H3z"/><path d="M10.5 5.5a4 4 0 0 1 0 5"/><path d="M12.5 3.5a7 7 0 0 1 0 9"/>',
    stt: '<rect x="6" y="2.5" width="4" height="7"/><path d="M3.5 8a4.5 4.5 0 0 0 9 0M8 12.5v2M6 14.5h4"/>',
    image: '<rect x="2.5" y="3.5" width="11" height="9"/><circle cx="6" cy="6.5" r="1"/><path d="M3 12 6.5 8l2 2 2-1.5 2.5 2"/>',
    video: '<rect x="2.5" y="4" width="11" height="8"/><path d="m7 6 3 2-3 2z"/>',
    rerank: '<path d="M3 4h10M3 8h7M3 12h4"/><path d="m12 6 2 2-2 2"/>',
  }

  function modelModalities(model) {
    if (model && Array.isArray(model.Modalities) && model.Modalities.length) return model.Modalities
    return model && model.Modality ? [model.Modality] : ['chat']
  }

  function modalityLabel(name) {
    return t(modalityLabels[name] || 'modalities.chat')
  }

  function modalityIcon(name) {
    const label = modalityLabel(name)
    const wrap = el('span', 'modality-icon modality-' + name)
    wrap.title = label
    wrap.setAttribute('role', 'img')
    wrap.setAttribute('aria-label', label)
    wrap.innerHTML = '<svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" stroke-linejoin="miter" aria-hidden="true">' + (modalityPaths[name] || modalityPaths.chat) + '</svg>'
    return wrap
  }

  function modalityIcons(modalities) {
    const wrap = el('div', 'modality-icons')
    for (const name of modalities) wrap.append(modalityIcon(name))
    return wrap
  }

  function renderModels(provider) {
    const details = el('details', 'models-toggle')
    details.append(el('summary', '', t('providers.modelsCount', { count: (provider.Models || []).length })))
    const head = el('div', 'model-head')
    const actions = el('div', 'chips mono')
    actions.append(
      smallButton(t('providers.addModel'), () => openModelDrawer(provider, null)),
      smallButton(t('providers.syncModels'), async () => {
        const result = await api('/admin/providers/' + provider.ID + '/models/sync', { method: 'POST' })
        if (!result.ok) {
          showApiNotice('providers', result)
          return
        }
        showNotice('providers', 'providers.syncDone', false, {
          added: result.data.added,
          total: result.data.total,
        })
        loadProviders()
      }),
    )
    head.append(actions)
    details.append(head)

    const models = provider.Models || []
    if (!models.length) {
      details.append(el('p', 'empty', t('providers.noModels')))
      return details
    }
    const wrap = el('div', 'table-wrap')
    const table = grid([
      t('models.model'), t('models.alias'), t('models.modality'),
      t('models.input'), t('models.output'), t('models.context'), t('models.state'), t('common.actions'),
    ])
    table.classList.add('compact')
    const body = el('tbody')
    for (const model of models) {
      const row = el('tr', 'model-row')
      const state = badge(t(model.Enabled ? 'status.enabled' : 'status.off'), model.Enabled ? 'status-ok' : 'status-muted')
      const actionsCellNode = el('td')
      actionsCellNode.append(actionMenu([
        { label: t('common.edit'), action: () => openModelDrawer(provider, model) },
        {
          label: t('providers.deleteModel'),
          confirmLabel: t('providers.deleteModelConfirm'),
          danger: true,
          action: async () => {
            const result = await api('/admin/providers/' + provider.ID + '/models/' + model.ID, { method: 'DELETE' })
            if (!result.ok) {
              showApiNotice('providers', result)
              return
            }
            loadProviders()
          },
        },
      ]))
      row.append(
        cell(model.ModelID),
        cell(model.Alias || '-'),
        cellNode(modalityIcons(modelModalities(model))),
        cell(model.InputPrice + ' ' + model.Currency),
        cell(model.OutputPrice + ' ' + model.Currency),
        cell(model.ContextLength || '-'),
        cellNode(state),
        actionsCellNode,
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    details.append(wrap)
    return details
  }

  function openModelDrawer(provider, model) {
    const editing = !!model
    openDrawer(t(editing ? 'providers.editModel' : 'providers.createModel'), (body) => {
      const form = el('div', 'form-grid')
      const modelID = makeInput('text', model ? model.ModelID : '')
      const alias = makeInput('text', model ? model.Alias : '')
      const selectedModalities = new Set(modelModalities(model))
      const modalities = el('div', 'modality-grid')
      for (const name of modalityOrder) {
        const option = el('label', 'modality-option')
        const box = el('input')
        box.type = 'checkbox'
        box.value = name
        box.checked = selectedModalities.has(name)
        option.append(box, modalityIcon(name), el('span', 'modality-option-label', modalityLabel(name)))
        modalities.append(option)
      }
      const inputPrice = makeInput('number', model ? model.InputPrice : '0')
      const outputPrice = makeInput('number', model ? model.OutputPrice : '0')
      const currency = makeInput('text', model ? model.Currency : 'USD')
      const context = makeInput('number', model ? model.ContextLength : '')
      const enabled = makeCheckbox(t('providers.modelEnabled'), model ? model.Enabled : true)

      const route = (model && model.Upstream) || {}
      const order = makeInput('text', (route.Order || []).join(', '))
      const ignore = makeInput('text', (route.Ignore || []).join(', '))
      const quant = makeInput('text', (route.Quantizations || []).join(', '))
      const fallbacks = makeSelect([
        { value: '', label: t('providers.upstreamDefault') },
        { value: 'true', label: t('providers.upstreamYes') },
        { value: 'false', label: t('providers.upstreamNo') },
      ], route.AllowFallbacks === true ? 'true' : route.AllowFallbacks === false ? 'false' : '')
      const sort = makeSelect([
        { value: '', label: t('providers.upstreamDefault') },
        { value: 'price', label: t('providers.upstreamSortPrice') },
        { value: 'throughput', label: t('providers.upstreamSortThroughput') },
        { value: 'latency', label: t('providers.upstreamSortLatency') },
      ], route.Sort || '')
      const extraBody = makeTextarea(route.ExtraBody ? JSON.stringify(route.ExtraBody) : '', '{"seed": 7}')
      const extraHeaders = makeTextarea(route.ExtraHeaders ? JSON.stringify(route.ExtraHeaders) : '', '{"X-Title": "gorizon"}')
      form.append(
        formField(t('providers.modelId'), modelID),
        formField(t('providers.modelAlias'), alias),
        formField(t('providers.modelModality'), modalities, true),
        formField(t('providers.modelInput'), inputPrice),
        formField(t('providers.modelOutput'), outputPrice),
        formField(t('providers.modelCurrency'), currency),
        formField(t('providers.modelContext'), context),
        enabled,
        el('h3', 'form-section-title', t('providers.upstreamTitle')),
        formField(t('providers.upstreamOrder'), order),
        formField(t('providers.upstreamIgnore'), ignore),
        formField(t('providers.upstreamQuant'), quant),
        formField(t('providers.upstreamFallbacks'), fallbacks),
        formField(t('providers.upstreamSort'), sort),
        formField(t('providers.upstreamExtraBody'), extraBody, true),
        formField(t('providers.upstreamExtraHeaders'), extraHeaders, true),
        el('p', 'note', t('providers.upstreamHint')),
      )
      body.append(form)
      const actions = el('div', 'form-actions')
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      const save = el('button', 'btn accent', t('common.save'))
      save.type = 'button'
      save.addEventListener('click', async () => {
        const chosen = modalityOrder.filter((name) => {
          const box = modalities.querySelector('input[value="' + name + '"]')
          return box && box.checked
        })
        if (!chosen.length) {
          showDrawerError(t('providers.modalityRequired'))
          return
        }
        const splitList = (value) => value.split(',').map((item) => item.trim()).filter(Boolean)
        const parseObject = (value) => {
          const text = value.trim()
          if (!text) return undefined
          const parsed = JSON.parse(text)
          if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('not an object')
          return parsed
        }
        let extraBodyValue
        let extraHeadersValue
        try {
          extraBodyValue = parseObject(extraBody.value)
          extraHeadersValue = parseObject(extraHeaders.value)
        } catch {
          showDrawerError(t('providers.upstreamInvalidJson'))
          return
        }
        const upstream = {}
        const orderValue = splitList(order.value)
        const ignoreValue = splitList(ignore.value)
        const quantValue = splitList(quant.value)
        if (orderValue.length) upstream.order = orderValue
        if (ignoreValue.length) upstream.ignore = ignoreValue
        if (quantValue.length) upstream.quantizations = quantValue
        if (fallbacks.value) upstream.allow_fallbacks = fallbacks.value === 'true'
        if (sort.value) upstream.sort = sort.value
        if (extraBodyValue) upstream.extra_body = extraBodyValue
        if (extraHeadersValue) upstream.extra_headers = extraHeadersValue

        save.disabled = true
        const payload = {
          model_id: modelID.value.trim(),
          alias: alias.value.trim(),
          modality: chosen[0],
          modalities: chosen,
          input_price: Number(inputPrice.value) || 0,
          output_price: Number(outputPrice.value) || 0,
          currency: currency.value.trim().toUpperCase() || 'USD',
          context_length: Number(context.value) || 0,
          enabled: enabled.input.checked,
          upstream,
        }
        const path = '/admin/providers/' + provider.ID + '/models' + (editing ? '/' + model.ID : '')
        const result = await api(path, { method: editing ? 'PUT' : 'POST', body: JSON.stringify(payload) })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        closeDrawer()
        loadProviders()
        showNotice('providers', 'providers.modelSaved', false)
      })
      actions.append(save, cancel)
      body.append(actions)
    })
  }

  function openProviderDrawer(provider) {
    const editing = !!provider
    let createdID = editing ? provider.ID : 0
    openDrawer(t(editing ? 'providers.editTitle' : 'providers.createTitle'), (body) => {
      const form = el('div', 'form-grid')
      const name = makeInput('text', provider ? provider.Name : '')
      const type = makeInput('text', provider ? provider.Type : 'custom')
      const base = makeInput('url', provider ? provider.BaseURL : '')
      const auth = makeSelect(authOptions(), provider && provider.AuthScheme ? provider.AuthScheme : defaultAuthForType(provider ? provider.Type : 'custom'))
      const compat = makeTextarea(JSON.stringify(provider && provider.Compat ? provider.Compat : {}, null, 2))
      compat.rows = 8
      const compatPreset = makeSelect(
        [{ value: '', label: t('providers.compatNone') }].concat(
          compatPresets.map((preset) => ({ value: preset.id, label: preset.name }))
        ),
        ''
      )
      compatPreset.addEventListener('change', () => {
        const preset = compatPresets.find((item) => item.id === compatPreset.value)
        if (preset) compat.value = JSON.stringify(preset.config, null, 2)
      })
      const rotation = makeSelect(rotationOptions(), provider ? provider.KeyRotation : 'round_robin')
      const pool = makeSelect(poolOptions(provider && provider.ProxyPoolID), provider && provider.ProxyPoolID ? provider.ProxyPoolID : 0)
      const kill = makeCheckbox(t('providers.killSwitch'), provider ? provider.KillSwitch : false)
      const enabled = makeCheckbox(t('providers.enabledLabel'), provider ? provider.Enabled : true)
      const autoSync = makeCheckbox(t('providers.autoSync'), provider ? provider.AutoSyncModels : true)
      form.append(
        formField(t('providers.name'), name),
        formField(t('providers.type'), type),
        formField(t('providers.baseUrl'), base, true),
        formField(t('providers.authScheme'), auth),
        formField(t('providers.compatPreset'), compatPreset),
        formField(t('providers.compat'), compat, true),
        formField(t('providers.rotationLabel'), rotation),
        formField(t('providers.proxyPool'), pool),
        kill,
        enabled,
        autoSync,
      )
      body.append(form)
      body.append(el('p', 'note', t('providers.compatHint')))

      let keys = null
      if (!editing) {
        const presets = el('div', 'preset-grid')
        for (const preset of providerPresets) {
          presets.append(smallButton(preset.label, () => {
            name.value = preset.name
            type.value = preset.type
            base.value = preset.base
            auth.value = preset.auth
            if (preset.compatPreset) {
              const selected = compatPresets.find((item) => item.id === preset.compatPreset)
              if (selected) compat.value = JSON.stringify(selected.config, null, 2)
            }
          }))
        }
        body.append(el('h2', 'note', t('providers.presets')), presets)
        body.append(el('p', 'note', t('providers.presetHint')))
        keys = el('textarea')
        keys.value = ''
        body.append(formField(t('providers.apiKeys'), keys, true))
      }

      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t(editing ? 'common.save' : 'common.create'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      const remove = editing ? twoStepButton('providers.deleteProvider', 'providers.deleteConfirm', async () => {
        const result = await api('/admin/providers/' + createdID, { method: 'DELETE' })
        if (!result.ok) {
          showApiDrawerError(result)
          return
        }
        closeDrawer()
        loadProviders()
      }, 'danger') : null
      actions.append(save, cancel)
      if (remove) actions.append(remove)
      body.append(actions)

      save.addEventListener('click', async () => {
        if (kill.input.checked && !Number(pool.value)) {
          showDrawerError(t('providers.killSwitchNeedsPool'))
          return
        }
        let compatValue = {}
        if (compat.value.trim()) {
          try {
            compatValue = JSON.parse(compat.value)
          } catch {
            showDrawerError(t('providers.compatInvalid'))
            return
          }
        }
        save.disabled = true
        const payload = {
          name: name.value.trim(),
          type: type.value.trim(),
          base_url: base.value.trim(),
          auth_scheme: auth.value,
          compat: compatValue,
          key_rotation: rotation.value,
          proxy_pool_id: Number(pool.value) || null,
          kill_switch: kill.input.checked,
          enabled: enabled.input.checked,
          auto_sync_models: autoSync.input.checked,
        }
        if (!createdID) {
          const result = await api('/admin/providers', { method: 'POST', body: JSON.stringify(payload) })
          if (!result.ok) {
            showApiDrawerError(result)
            save.disabled = false
            return
          }
          createdID = result.data.id
          const lines = keys.value.split('\n').map((line) => line.trim()).filter(Boolean)
          let failed = 0
          for (let i = 0; i < lines.length; i++) {
            const keyResult = await api('/admin/providers/' + createdID + '/keys', {
              method: 'POST',
              body: JSON.stringify({ name: 'key ' + (i + 1), api_key: lines[i], weight: 1 }),
            })
            if (!keyResult.ok) failed++
          }
          loadProviders()
          if (failed) {
            showDrawerError(t('common.failed'))
            save.disabled = false
            save.textContent = t('common.save')
            return
          }
          closeDrawer()
          showNotice('providers', 'providers.providerSaved', false)
          return
        }
        const result = await api('/admin/providers/' + createdID, { method: 'PUT', body: JSON.stringify(payload) })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        closeDrawer()
        loadProviders()
        showNotice('providers', 'providers.providerSaved', false)
      })
    })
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
    chips.append(actionMenu([
      { label: t('common.edit'), action: () => openComboDrawer(combo) },
      {
        label: t('combos.delete'),
        confirmLabel: t('combos.deleteConfirm'),
        danger: true,
        action: async () => {
          const result = await api('/admin/combos/' + combo.ID, { method: 'DELETE' })
          if (!result.ok) {
            showApiNotice('combos', result)
            return
          }
          showNotice('combos', 'common.saved', false)
          loadCombos()
        },
      },
    ]))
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

  function modelPublicName(model) {
    return model.Alias || model.ModelID
  }

  function modelsForProvider(providerID) {
    const provider = adminProviders.find((item) => Number(item.ID) === Number(providerID))
    return provider ? (provider.Models || []) : []
  }

  function providerForModel(modelName) {
    for (const provider of adminProviders) {
      for (const model of provider.Models || []) {
        if (modelPublicName(model) === modelName) return provider.ID
      }
    }
    return adminProviders.length ? adminProviders[0].ID : 0
  }

  function openComboDrawer(combo) {
    const editing = !!combo
    const steps = (combo && combo.Targets ? combo.Targets : []).map((target) => ({
      providerID: providerForModel(target.Model),
      model: target.Model,
      weight: target.Weight || 1,
    }))
    if (!steps.length && adminProviders.length) {
      const provider = adminProviders[0]
      const model = (provider.Models || [])[0]
      steps.push({ providerID: provider.ID, model: model ? modelPublicName(model) : '', weight: 1 })
    }
    openDrawer(t(editing ? 'combos.editTitle' : 'combos.createTitle'), (body) => {
      const form = el('div', 'form-grid')
      const name = makeInput('text', combo ? combo.Name : '')
      const strategy = makeSelect([
        { value: 'fallback', label: t('combos.strategy.fallback') },
        { value: 'weighted_round_robin', label: t('combos.strategy.weighted_round_robin') },
        { value: 'least_latency', label: t('combos.strategy.least_latency') },
        { value: 'cheapest_first', label: t('combos.strategy.cheapest_first') },
        { value: 'conditional', label: t('combos.strategy.conditional') },
      ], combo ? combo.Strategy : 'fallback')
      form.append(formField(t('combos.name'), name), formField(t('combos.strategyLabel'), strategy))
      body.append(form)

      const stepsTitle = el('h2', 'note', t('combos.steps'))
      const stepsBox = el('div', 'combo-steps')
      const addStep = el('button', 'btn combo-add', t('combos.addStep'))
      addStep.type = 'button'
      addStep.addEventListener('click', () => {
        const provider = adminProviders[0]
        const model = provider ? (provider.Models || [])[0] : null
        steps.push({ providerID: provider ? provider.ID : 0, model: model ? modelPublicName(model) : '', weight: 1 })
        renderSteps()
      })
      body.append(stepsTitle, stepsBox, addStep)

      const configBox = el('div', 'form-grid')
      const threshold = makeInput('number', combo && combo.Config ? combo.Config.context_threshold : '')
      const longContext = makeSelect([], combo && combo.Config ? combo.Config.long_context_model : '')
      const imageModel = makeSelect([], combo && combo.Config ? combo.Config.image_model : '')
      configBox.append(
        formField(t('combos.contextThreshold'), threshold),
        formField(t('combos.longContextModel'), longContext),
        formField(t('combos.imageModel'), imageModel),
      )
      body.append(configBox)

      function refreshConditionOptions() {
        const options = [{ value: '', label: t('common.none') }]
        for (const step of steps) {
          if (step.model) options.push({ value: step.model, label: step.model })
        }
        const longValue = longContext.value || (combo && combo.Config ? combo.Config.long_context_model : '')
        const imageValue = imageModel.value || (combo && combo.Config ? combo.Config.image_model : '')
        const pick = (candidate) => (options.some((option) => option.value === candidate) ? candidate : '')
        longContext.setOptions(options, pick(longValue))
        imageModel.setOptions(options, pick(imageValue))
      }

      function renderSteps() {
        stepsBox.textContent = ''
        steps.forEach((step, index) => {
          const wrapper = el('div', 'combo-step')
          const indexNode = el('div', 'step-index', String(index + 1).padStart(2, '0'))
          const stepBody = el('div', 'step-body')
          const row = el('div', 'step-row')
          const providerSelect = makeSelect(adminProviders.map((provider) => ({ value: provider.ID, label: provider.Name })), step.providerID)
          const models = modelsForProvider(step.providerID)
          const modelOptions = models.map((model) => ({ value: modelPublicName(model), label: modelPublicName(model) }))
          if (step.model && !modelOptions.some((option) => option.value === step.model)) {
            modelOptions.unshift({ value: step.model, label: step.model })
          }
          const modelSelect = makeSelect(modelOptions, step.model)
          const weight = makeInput('number', step.weight, '1')
          weight.min = '1'
          providerSelect.addEventListener('change', () => {
            step.providerID = Number(providerSelect.value)
            const first = modelsForProvider(step.providerID)[0]
            step.model = first ? modelPublicName(first) : ''
            renderSteps()
          })
          modelSelect.addEventListener('change', () => {
            step.model = modelSelect.value
            refreshConditionOptions()
          })
          weight.addEventListener('input', () => { step.weight = Number(weight.value) || 1 })
          row.append(providerSelect, modelSelect, weight)
          const actions = actionMenu([
            {
              label: t('combos.moveUp'),
              disabled: index === 0,
              action: () => {
                const previous = steps[index - 1]
                steps[index - 1] = steps[index]
                steps[index] = previous
                renderSteps()
              },
            },
            {
              label: t('combos.moveDown'),
              disabled: index === steps.length - 1,
              action: () => {
                const next = steps[index + 1]
                steps[index + 1] = steps[index]
                steps[index] = next
                renderSteps()
              },
            },
            {
              label: t('combos.removeStep'),
              danger: true,
              action: () => {
                steps.splice(index, 1)
                renderSteps()
              },
            },
          ])
          actions.classList.add('step-actions')
          stepBody.append(row, actions)
          if (strategy.value === 'fallback' && index < steps.length - 1) {
            stepBody.append(el('p', 'note', t('combos.condition') + ': ' + t('combos.nextOn')))
          }
          wrapper.append(indexNode, stepBody)
          stepsBox.append(wrapper)
        })
        refreshConditionOptions()
      }

      strategy.addEventListener('change', () => {
        configBox.hidden = strategy.value !== 'conditional'
        renderSteps()
      })
      configBox.hidden = strategy.value !== 'conditional'
      renderSteps()

      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t(editing ? 'common.save' : 'common.create'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      actions.append(save, cancel)
      body.append(actions)

      save.addEventListener('click', async () => {
        const targets = steps
          .filter((step) => step.model)
          .map((step) => ({ model: step.model, weight: Number(step.weight) || 1 }))
        if (!targets.length) {
          showDrawerError(t('combos.needStep'))
          return
        }
        save.disabled = true
        const payload = {
          name: name.value.trim(),
          strategy: strategy.value,
          targets,
          config: strategy.value === 'conditional' ? {
            context_threshold: Number(threshold.value) || 0,
            long_context_model: longContext.value,
            image_model: imageModel.value,
          } : {},
        }
        const result = await api('/admin/combos' + (editing ? '/' + combo.ID : ''), {
          method: editing ? 'PUT' : 'POST',
          body: JSON.stringify(payload),
        })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        closeDrawer()
        showNotice('combos', 'common.saved', false)
        loadCombos()
      })
    })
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
      clientKeyActions(key),
    )
    return row
  }

  function clientKeyActions(key) {
    const td = el('td')
    td.append(actionMenu([
      { label: t('common.edit'), action: () => openClientKeyDrawer(key) },
      {
        label: t(key.Active ? 'clientKeys.revoke' : 'clientKeys.activate'),
        action: () => toggleClientKey(key),
      },
      {
        label: t('clientKeys.reissue'),
        confirmLabel: t('clientKeys.reissueConfirm'),
        action: () => reissueClientKey(key),
      },
      {
        label: t('clientKeys.delete'),
        confirmLabel: t('clientKeys.deleteConfirm'),
        danger: true,
        action: async () => {
          const result = await api('/admin/client-keys/' + key.ID, { method: 'DELETE' })
          if (!result.ok) {
            showApiNotice('client-keys', result)
            return
          }
          showNotice('client-keys', 'common.saved', false)
          loadClientKeys()
        },
      },
    ]))
    return td
  }

  async function toggleClientKey(key) {
    const result = await api('/admin/client-keys/' + key.ID, {
      method: 'PUT',
      body: JSON.stringify({
        name: key.Name,
        allowed_models: key.AllowedModels || [],
        rpm_limit: key.RPMLimit,
        tpm_limit: key.TPMLimit,
        budget_limit: key.BudgetLimit,
        reset_period: key.ResetPeriod,
        cache_enabled: key.CacheEnabled,
        active: !key.Active,
      }),
    })
    if (!result.ok) {
      showApiNotice('client-keys', result)
      return
    }
    showNotice('client-keys', key.Active ? 'clientKeys.revoked' : 'clientKeys.activated', false)
    loadClientKeys()
  }

  async function reissueClientKey(key) {
    const result = await api('/admin/client-keys/' + key.ID + '/reissue', { method: 'POST' })
    if (!result.ok) {
      showApiNotice('client-keys', result)
      return
    }
    showNotice('client-keys', 'clientKeys.reissued', false)
    showIssuedKey(result.data.key)
  }

  let modelPickerSeq = 0

  async function loadModelCatalog() {
    const [providersResult, combosResult, settingsResult] = await Promise.all([
      api('/admin/providers'), api('/admin/combos'), api('/admin/settings'),
    ])
    if (!providersResult.ok) return { ok: false, result: providersResult }
    if (!combosResult.ok) return { ok: false, result: combosResult }
    const entries = new Map()
    const add = (name, provider) => {
      name = String(name || '').trim()
      if (!name) return
      if (!entries.has(name)) entries.set(name, { name, providers: new Set() })
      if (provider) entries.get(name).providers.add(provider)
    }
    if (settingsResult.ok) {
      for (const setting of settingsResult.data.data || []) {
        if (setting.Key !== 'custom_routes') continue
        try {
          const parsed = JSON.parse(setting.Value || '{}')
          const routes = Array.isArray(parsed) ? parsed : parsed.routes || []
          for (const route of routes) {
            if (route && route.prefix) add('custom:' + route.prefix, 'CUSTOM')
          }
        } catch {
          // A corrupt custom_routes value simply contributes no choices.
        }
      }
    }
    for (const provider of providersResult.data.data || []) {
      for (const model of provider.Models || []) {
        if (!model.Enabled) continue
        add(model.Alias || model.ModelID, provider.Name)
      }
    }
    for (const combo of combosResult.data.data || []) {
      add(combo.Name, 'COMBO')
    }
    const list = [...entries.values()]
      .map((entry) => ({
        name: entry.name,
        provider: entry.providers.size ? [...entry.providers].join(', ') : '',
      }))
      .sort((a, b) => a.name.localeCompare(b.name))
    return { ok: true, entries: list }
  }

  function makeModelPicker(selectedModels) {
    const selected = new Set(selectedModels || [])
    const field = el('div', 'form-field wide model-picker')
    field.append(el('label', '', t('clientKeys.allowedModels')))

    const toggle = el('button', 'model-picker-toggle')
    toggle.type = 'button'
    toggle.setAttribute('aria-expanded', 'false')
    const summary = el('span', 'model-picker-summary')
    const mark = el('span', 'model-picker-mark mono', '[+]')
    toggle.append(summary, mark)

    const panel = el('div', 'model-picker-panel')
    panel.hidden = true
    const panelID = 'model-picker-' + (++modelPickerSeq)
    panel.id = panelID
    toggle.setAttribute('aria-controls', panelID)

    const search = makeInput('search', '')
    search.className = 'model-picker-search'
    search.placeholder = t('clientKeys.modelsSearch')
    search.setAttribute('aria-label', t('clientKeys.modelsSearch'))
    const list = el('div', 'model-picker-list')
    const foot = el('div', 'model-picker-foot')
    const clear = smallButton(t('clientKeys.modelsClear'), () => {
      selected.clear()
      for (const box of list.querySelectorAll('input[type="checkbox"]')) box.checked = false
      updateSummary()
    })
    const done = smallButton(t('common.done'), () => setOpen(false))
    foot.append(clear, done)
    panel.append(search, list, foot)
    field.append(toggle, panel)

    let catalog = []
    let loading = true

    function updateSummary() {
      summary.textContent = selected.size
        ? t('clientKeys.pickerSelected', { count: selected.size })
        : t('clientKeys.pickerAll')
      clear.disabled = selected.size === 0
    }

    function renderList() {
      list.textContent = ''
      if (loading) {
        list.append(el('p', 'model-picker-empty', t('clientKeys.modelsLoading')))
        return
      }
      const query = search.value.trim().toLocaleLowerCase()
      const entries = catalog.slice()
      for (const name of selected) {
        if (!entries.some((entry) => entry.name === name)) entries.unshift({ name, provider: '' })
      }
      const filtered = entries.filter((entry) =>
        !query ||
        entry.name.toLocaleLowerCase().includes(query) ||
        entry.provider.toLocaleLowerCase().includes(query))
      if (!filtered.length) {
        list.append(el('p', 'model-picker-empty', query ? t('clientKeys.modelsNoMatch') : t('clientKeys.modelsEmpty')))
        return
      }
      for (const entry of filtered) {
        const option = el('label', 'model-picker-option')
        const box = el('input')
        box.type = 'checkbox'
        box.value = entry.name
        box.checked = selected.has(entry.name)
        box.addEventListener('change', () => {
          if (box.checked) selected.add(entry.name)
          else selected.delete(entry.name)
          updateSummary()
        })
        option.append(box)
        if (entry.provider) option.append(el('span', 'model-picker-provider', entry.provider + ' / '))
        option.append(el('span', 'model-picker-name', entry.name))
        list.append(option)
      }
    }

    function setOpen(open) {
      panel.hidden = !open
      toggle.setAttribute('aria-expanded', String(open))
      mark.textContent = open ? '[-]' : '[+]'
      if (open) {
        renderList()
        search.focus()
      }
    }

    function loadCatalog() {
      loading = true
      renderList()
      loadModelCatalog().then((result) => {
        loading = false
        if (!result.ok) {
          list.textContent = ''
          list.append(el('p', 'model-picker-empty', apiErrorText(result.result, 'common.failed')))
          list.append(smallButton(t('common.retry'), loadCatalog))
          return
        }
        catalog = result.entries
        renderList()
      })
    }

    toggle.addEventListener('click', () => setOpen(panel.hidden))
    search.addEventListener('input', renderList)
    search.addEventListener('keydown', (event) => {
      if (event.key !== 'Escape') return
      event.stopPropagation()
      setOpen(false)
      toggle.focus()
    })
    updateSummary()
    loadCatalog()

    field.selected = selected
    return field
  }

  function openClientKeyDrawer(key) {
    const editing = !!key
    openDrawer(t(editing ? 'clientKeys.editTitle' : 'clientKeys.createTitle'), (body) => {
      const form = el('div', 'form-grid')
      const name = makeInput('text', key ? key.Name : '')
      const picker = makeModelPicker(key ? (key.AllowedModels || []) : [])
      const rpm = makeInput('number', key ? key.RPMLimit : '0')
      const rpd = makeInput('number', key ? key.RPDLimit : '0')
      const ips = makeInput('text', key ? (key.AllowedIPs || []).join(', ') : '')
      ips.placeholder = '203.0.113.7, 10.0.0.0/8'
      const tpm = makeInput('number', key ? key.TPMLimit : '0')
      const budget = makeInput('number', key ? key.BudgetLimit : '0')
      budget.step = '0.01'
      const reset = makeSelect([
        { value: 'never', label: t('reset.never') },
        { value: 'daily', label: t('reset.daily') },
        { value: 'monthly', label: t('reset.monthly') },
      ], key ? key.ResetPeriod : 'never')
      const cache = makeCheckbox(t('clientKeys.cache'), key ? key.CacheEnabled : false)
      const active = makeCheckbox(t('clientKeys.active'), key ? key.Active : true)
      form.append(
        formField(t('clientKeys.name'), name),
        picker,
        formField(t('clientKeys.rpm'), rpm),
        formField(t('clientKeys.rpd'), rpd),
        formField(t('clientKeys.allowedIps'), ips),
        formField(t('clientKeys.tpm'), tpm),
        formField(t('clientKeys.budgetField'), budget),
        formField(t('clientKeys.resetPeriod'), reset),
        cache,
        active,
      )
      body.append(form)
      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t(editing ? 'common.save' : 'clientKeys.issue'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      actions.append(save, cancel)
      body.append(actions)

      save.addEventListener('click', async () => {
        save.disabled = true
        const payload = {
          name: name.value.trim(),
          allowed_models: Array.from(picker.selected),
          allowed_ips: ips.value.split(',').map((value) => value.trim()).filter(Boolean),
          rpm_limit: Number(rpm.value) || 0,
          rpd_limit: Number(rpd.value) || 0,
          tpm_limit: Number(tpm.value) || 0,
          budget_limit: Number(budget.value) || 0,
          reset_period: reset.value,
          cache_enabled: cache.input.checked,
          active: active.input.checked,
        }
        const result = await api('/admin/client-keys' + (editing ? '/' + key.ID : ''), {
          method: editing ? 'PUT' : 'POST',
          body: JSON.stringify(payload),
        })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        if (editing) {
          closeDrawer()
          showNotice('client-keys', 'clientKeys.saved', false)
          loadClientKeys()
          return
        }
        showIssuedKey(result.data.key)
      })
    })
  }

  function showIssuedKey(rawKey) {
    loadClientKeys()
    if (!drawerReturnFocus) drawerReturnFocus = document.activeElement
    $('drawer-title').textContent = t('clientKeys.issuedTitle')
    $('drawer').hidden = false
    $('drawer-scrim').hidden = false
    $('drawer').setAttribute('aria-hidden', 'false')
    const body = $('drawer-body')
    body.textContent = ''
    const panel = el('div', 'key-issued')
    panel.append(el('p', 'note mono', t('clientKeys.issuedHint')), el('code', '', rawKey))
    const actions = el('div', 'form-actions')
    const copy = el('button', 'btn accent', t('clientKeys.copy'))
    copy.type = 'button'
    copy.addEventListener('click', async () => {
      if (await copyToClipboard(rawKey)) {
        copy.textContent = t('clientKeys.copied')
        setTimeout(() => { copy.textContent = t('clientKeys.copy') }, 2000)
      }
    })
    const done = el('button', 'btn', t('common.done'))
    done.type = 'button'
    done.addEventListener('click', closeDrawer)
    actions.append(copy, done)
    panel.append(actions)
    body.append(panel)
    copy.focus()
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
      el('span', 'mono', 'RPD ' + (key.RPDLimit || t('common.unlimited'))),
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

  function proxyStrategyLabel(value) {
    const key = 'proxies.strategy.' + value
    const label = t(key)
    return label === key ? String(value || '').toUpperCase() : label
  }

  function renderPool(pool) {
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
        label: t('proxies.delete'),
        confirmLabel: t('proxies.deleteConfirm'),
        danger: true,
        action: async () => {
          const result = await api('/admin/proxy-pools/' + pool.ID, { method: 'DELETE' })
          if (!result.ok) {
            showApiNotice('proxies', result)
            return
          }
          showNotice('proxies', 'common.saved', false)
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
    const table = grid([
      t('proxies.id'), t('proxies.protocol'), t('proxies.endpoint'),
      t('proxies.live'), t('proxies.latency'), t('proxies.lastCheck'), t('common.actions'),
    ])
    table.classList.add('compact')
    const body = el('tbody')
    for (const proxy of pool.Proxies) {
      const row = el('tr')
      const actions = el('td')
      actions.append(actionMenu([
        { label: t('proxies.proxyEdit'), action: () => openProxyDrawer(pool, proxy) },
        {
          label: t('proxies.proxyDelete'),
          confirmLabel: t('proxies.proxyDeleteConfirm'),
          danger: true,
          action: async () => {
            const path = '/admin/proxy-pools/' + pool.ID + '/proxies/' + proxy.ID
            let result = await api(path, { method: 'DELETE' })
            if (!result.ok && result.error && result.error.code === 'proxy_in_use_by_sticky_key') {
              if (!window.confirm(t('proxies.proxyForceUnbind'))) {
                showApiNotice('proxies', result)
                return
              }
              result = await api(path + '?force=true', { method: 'DELETE' })
            }
            if (!result.ok) {
              showApiNotice('proxies', result)
              return
            }
            loadProxies()
          },
        },
      ]))
      const endpoint = el('td', 'proxy-endpoint')
      endpoint.append(el('span', 'mono', proxy.URL || '-'))
      if (proxy.Username) endpoint.append(el('span', 'note mono', 'user: ' + proxy.Username))
      endpoint.append(el('span', 'note mono', proxy.HasPassword ? t('proxies.passwordSet') : t('proxies.passwordNone')))
      row.append(
        cell(proxy.ID),
        cell(String(proxy.Protocol || '').toUpperCase()),
        endpoint,
        cellNode(badge(proxy.Alive ? t('proxies.alive') : t('proxies.dead'), proxy.Alive ? 'status-ok' : 'status-bad')),
        cell(proxy.Alive ? (proxy.LatencyMs || 0) + t('time.ms') : '-'),
        cell(formatDateTime(proxy.LastCheckedAt)),
        actions,
      )
      body.append(row)
    }
    table.append(body)
    wrap.append(table)
    card.append(wrap)
    return card
  }

  async function pingPool(pool) {
    const result = await api('/admin/proxy-pools/' + pool.ID + '/ping', { method: 'POST' })
    if (!result.ok) {
      showApiNotice('proxies', result)
      return
    }
    showNotice('proxies', 'proxies.pingDone', false)
    loadProxies()
  }

  function proxyDefaults(proxy) {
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

  function buildProxyURL(protocol, host, port, username, password) {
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

  function openProxyDrawer(pool, proxy) {
    const editing = !!proxy
    openDrawer(t(editing ? 'proxies.proxyEditTitle' : 'proxies.proxyCreateTitle'), (body) => {
      const defaults = proxyDefaults(proxy)
      const form = el('div', 'form-grid')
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
      const actions = el('div', 'form-actions')
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      const save = el('button', 'btn accent', t('common.save'))
      save.type = 'button'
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
      actions.append(save, cancel)
      body.append(actions)
      host.focus()
    })
  }

  function openProxyPoolDrawer(pool) {
    const editing = !!pool
    openDrawer(t(editing ? 'proxies.editTitle' : 'proxies.createTitle'), (body) => {
      const form = el('div', 'form-grid')
      const name = makeInput('text', pool ? pool.Name : '')
      const strategy = makeSelect([
        { value: 'round_robin', label: t('proxies.strategy.round_robin') },
        { value: 'random', label: t('proxies.strategy.random') },
        { value: 'sticky', label: t('proxies.strategy.sticky') },
      ], pool ? pool.Strategy : 'round_robin')
      const health = makeInput('url', pool ? pool.HealthCheckURL : '')
      const interval = makeInput('number', pool ? pool.CheckIntervalSec : '60')
      interval.min = '1'
      const importArea = el('textarea')
      importArea.placeholder = 'socks5://user:pass@10.0.0.1:1080\nhttp://10.0.0.2:8080\nhttps://user:pass@proxy.example.com:443'
      form.append(
        formField(t('proxies.name'), name),
        formField(t('proxies.strategyLabel'), strategy),
        formField(t('proxies.healthUrl'), health, true),
        formField(t('proxies.intervalLabel'), interval),
        formField(t('proxies.import'), importArea, true),
      )
      body.append(form)
      body.append(el('p', 'note', t('proxies.importHint')))
      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t(editing ? 'common.save' : 'common.create'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      actions.append(save, cancel)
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
            invalid: (imported.invalid || []).length,
          })
        } else {
          showNotice('proxies', 'proxies.saved', false)
        }
      })
    })
  }



  function renderSetting(setting) {
    const row = el('tr')
    const value = setting.Value === '[redacted]' ? t('settings.redacted') : setting.Value
    row.append(cell(setting.Key), cell(value, 'setting-value'), settingsActions(setting))
    return row
  }

  function settingsActions(setting) {
    const td = el('td')
    const actions = el('div', 'actions-cell')
    if (setting.Key === 'admin_password_hash' || setting.Key === 'admin_jwt_secret') {
      td.append(badge(t('common.locked'), 'status-muted'))
      return td
    }
    if (setting.Key === 'ui_language') {
      td.append(el('span', 'note mono', '-'))
      return td
    }
    actions.append(actionMenu([
      { label: t('common.edit'), action: () => openSettingDrawer(setting) },
      {
        label: t('common.delete'),
        confirmLabel: t('common.confirmDelete'),
        danger: true,
        action: async () => {
          const result = await api('/admin/settings/' + encodeURIComponent(setting.Key), { method: 'DELETE' })
          if (!result.ok) {
            showApiNotice('settings', result)
            return
          }
          loadSettings()
        },
      },
    ]))
    td.append(actions)
    return td
  }

  function openSettingDrawer(setting) {
    const editing = !!setting
    openDrawer(t(editing ? 'settings.editTitle' : 'settings.createTitle'), (body) => {
      const form = el('div', 'form-grid')
      const key = makeInput('text', setting ? setting.Key : '')
      key.disabled = editing
      const value = el('textarea')
      value.value = setting ? setting.Value : ''
      form.append(formField(t('settings.key'), key, true), formField(t('settings.value'), value, true))
      body.append(form)
      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t(editing ? 'common.save' : 'common.create'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      actions.append(save, cancel)
      body.append(actions)
      save.addEventListener('click', async () => {
        save.disabled = true
        const path = editing ? '/admin/settings/' + encodeURIComponent(setting.Key) : '/admin/settings'
        const payload = editing ? { value: value.value } : { key: key.value.trim(), value: value.value }
        const result = await api(path, { method: editing ? 'PUT' : 'POST', body: JSON.stringify(payload) })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        closeDrawer()
        showNotice('settings', 'settings.saved', false)
        loadSettings()
      })
    })
  }

  function openPasswordDrawer() {
    openDrawer(t('settings.passwordTitle'), (body) => {
      const form = el('div', 'form-grid')
      const password = makeInput('password', '')
      const confirm = makeInput('password', '')
      form.append(
        formField(t('settings.newPassword'), password, true),
        formField(t('settings.confirmPassword'), confirm, true),
      )
      body.append(form)
      const actions = el('div', 'form-actions')
      const save = el('button', 'btn accent', t('common.save'))
      save.type = 'button'
      const cancel = el('button', 'btn', t('common.cancel'))
      cancel.type = 'button'
      cancel.addEventListener('click', closeDrawer)
      actions.append(save, cancel)
      body.append(actions)
      save.addEventListener('click', async () => {
        if (password.value.length < 8) {
          showDrawerError(t('settings.passwordWeak'))
          return
        }
        if (password.value !== confirm.value) {
          showDrawerError(t('settings.passwordMismatch'))
          return
        }
        save.disabled = true
        const result = await api('/admin/password', {
          method: 'PUT',
          body: JSON.stringify({ new_password: password.value }),
        })
        if (!result.ok) {
          showApiDrawerError(result)
          save.disabled = false
          return
        }
        closeDrawer()
        showNotice('settings', 'settings.passwordChanged', false)
      })
    })
  }

  function openDrawer(title, build, onClose, returnFocus) {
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

  function closeDrawer() {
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

  function formField(label, control, wide) {
    const field = el('div', 'form-field' + (wide ? ' wide' : ''))
    field.append(el('label', '', label), control)
    return field
  }

  function makeInput(type, value, placeholder) {
    const input = el('input')
    input.type = type || 'text'
    input.value = value === undefined || value === null ? '' : String(value)
    if (placeholder) input.placeholder = placeholder
    return input
  }

  function makeTextarea(value, placeholder) {
    const area = el('textarea')
    area.value = value === undefined || value === null ? '' : String(value)
    area.rows = 3
    if (placeholder) area.placeholder = placeholder
    return area
  }

  function makeSelect(rawOptions, value) {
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

  function makeCheckbox(label, checked) {
    const wrap = el('label', 'check mono')
    const input = el('input')
    input.type = 'checkbox'
    input.checked = !!checked
    wrap.append(input, el('span', '', label))
    wrap.input = input
    return wrap
  }

  function smallButton(label, action, className) {
    const button = el('button', 'btn mini ' + (className || ''), label)
    button.type = 'button'
    button.addEventListener('click', action)
    return button
  }

  function twoStepButton(labelKey, confirmKey, action, className) {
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

  let mountedActionMenu = null
  let mountedActionMenuToggle = null

  function actionMenu(items) {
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

  async function copyToClipboard(text) {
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

  function showNotice(section, key, isError, vars) {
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
  function apiErrorText(result, fallbackKey) {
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

  function showApiNotice(section, result, fallbackKey) {
    if (result && result.unauthorized) return
    showNoticeMessage(section, apiErrorText(result, fallbackKey), true)
  }

  function showApiDrawerError(result, fallbackKey) {
    if (result && result.unauthorized) return
    showDrawerError(apiErrorText(result, fallbackKey))
  }

  function showDrawerError(message) {
    let node = $('drawer-error')
    if (!node) {
      node = el('p', 'form-error')
      node.id = 'drawer-error'
      $('drawer-body').prepend(node)
    }
    node.textContent = message
    node.hidden = false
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
    const ip = $('filter-ip').value.trim()
    const status = $('filter-status').value.trim()
    const clientKey = $('filter-client-key').value.trim()
    const providerKey = $('filter-provider-key').value.trim()
    if (model) params.set('model', model)
    if (ip) params.set('client_ip', ip)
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
    for (const entry of result.data.data || []) rows.append(renderRow(entry, true))

    const hasRows = rows.children.length > 0
    $('history-table').hidden = !hasRows
    $('history-empty').hidden = hasRows
    const filtered = ['model', 'client_ip', 'status', 'client_key_id', 'provider_key_id', 'cache'].some((key) => params.has(key))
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
    if (live) seedLiveRows()
    else loadHistory()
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

  async function loadCurrencyPanel() {
    const result = await api('/admin/settings')
    if (!result.ok) return
    const setting = (result.data.data || []).find((item) => item.Key === 'currency')
    let base = 'USD'
    let rates = {}
    if (setting) {
      try {
        const parsed = JSON.parse(setting.Value)
        if (parsed.base) base = String(parsed.base).toUpperCase()
        if (parsed.rates && typeof parsed.rates === 'object' && !Array.isArray(parsed.rates)) rates = parsed.rates
      } catch {
        // A malformed stored value falls back to USD and empty rates.
      }
    }
    $('currency-base').value = base
    $('currency-rates').value = Object.keys(rates).length ? JSON.stringify(rates, null, 2) : ''
  }

  function showCurrencyStatus(key, isError) {
    const status = $('currency-status')
    status.textContent = t(key)
    status.hidden = false
    status.classList.toggle('error', isError)
    if (languageStatusTimer) clearTimeout(languageStatusTimer)
    languageStatusTimer = setTimeout(() => {
      status.hidden = true
    }, 4000)
  }

  async function saveCurrency() {
    const text = $('currency-rates').value.trim()
    let rates = {}
    if (text) {
      try {
        rates = JSON.parse(text)
      } catch {
        showCurrencyStatus('settings.currencyInvalid', true)
        return
      }
    }
    if (!rates || typeof rates !== 'object' || Array.isArray(rates)) {
      showCurrencyStatus('settings.currencyInvalid', true)
      return
    }
    const cleaned = {}
    for (const [code, value] of Object.entries(rates)) {
      const upper = String(code).trim().toUpperCase()
      const number = Number(value)
      if (!/^[A-Z]{3}$/.test(upper) || !(number > 0)) {
        showCurrencyStatus('settings.currencyInvalid', true)
        return
      }
      if (upper !== $('currency-base').value) cleaned[upper] = number
    }
    const value = JSON.stringify({ base: $('currency-base').value, rates: cleaned })
    const result = await api('/admin/settings/currency', {
      method: 'PUT',
      body: JSON.stringify({ value }),
    })
    if (!result.ok) {
      showApiNotice('settings', result, 'settings.currencyInvalid')
      return
    }
    showCurrencyStatus('settings.currencySaved', false)
    loadCurrencyPanel()
    refreshStatus()
  }

  $('tab-live').addEventListener('click', () => showLogsView('live'))
  $('tab-history').addEventListener('click', () => showLogsView('history'))
  $('quotas-refresh').addEventListener('click', loadQuotas)
  $('currency-save').addEventListener('click', saveCurrency)
  ;['live-filter-model', 'live-filter-ip', 'live-filter-client', 'live-filter-status', 'live-filter-cache'].forEach((id) => {
    const node = $(id)
    if (node) node.addEventListener('input', rerenderLiveRows)
  })
  $('live-pause').addEventListener('click', () => {
    livePaused = !livePaused
    syncPauseLabel()
    if (!livePaused) rerenderLiveRows()
  })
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

  ;['providers', 'combos', 'client-keys', 'proxies', 'settings'].forEach((name) => {
    const input = $(name + '-search')
    if (input) input.addEventListener('input', () => renderStoredSection(name))
  })
  $('providers-create').addEventListener('click', () => openProviderDrawer(null))
  $('combos-create').addEventListener('click', () => openComboDrawer(null))
  $('client-keys-create').addEventListener('click', () => openClientKeyDrawer(null))
  $('proxies-create').addEventListener('click', () => openProxyPoolDrawer(null))
  $('settings-create').addEventListener('click', () => openSettingDrawer(null))
  $('settings-password').addEventListener('click', openPasswordDrawer)

  $('drawer-close').addEventListener('click', closeDrawer)
  $('drawer-scrim').addEventListener('click', closeDrawer)
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      closeDrawer()
      return
    }
    if (event.key !== 'Tab' || $('drawer').hidden) return
    const focusable = Array.from($('drawer').querySelectorAll('button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled])'))
    if (!focusable.length) return
    const first = focusable[0]
    const last = focusable[focusable.length - 1]
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault()
      last.focus()
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault()
      first.focus()
    }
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
    loadQuotas()
  })

  $('logout').addEventListener('click', async () => {
    try {
      await api('/admin/logout', { method: 'POST' })
    } finally {
      showLogin()
    }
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
      if (button.dataset.section === 'settings') loadCurrencyPanel()
      const loader = loaders[button.dataset.section]
      if (loader) loader()
    })
  })

  function upgradeNativeSelect(id) {
    const native = $(id)
    if (!native || native.tagName !== 'SELECT') return
    const options = [...native.options].map((option) => ({
      value: option.value,
      label: option.dataset.i18n ? t(option.dataset.i18n) : option.textContent,
    }))
    const control = makeSelect(options, native.value)
    control.id = id
    native.replaceWith(control)
  }

  ;['filter-limit', 'live-filter-status', 'live-filter-client', 'currency-base'].forEach(upgradeNativeSelect)

  applyLanguage(lang, { rerender: false })
  bootstrap()
})()
