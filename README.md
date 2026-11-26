# gorizon-router

> **Статус: в разработке.** API, схема БД и интерфейс могут меняться до первого стабильного релиза.

Gorizon — легковесный мультимодальный AI-прокси, менеджер квот и маршрутизатор.
Единый бинарник, встроенный SQLite (WAL), нулевая буферизация стримов.
Запуск: `go run ./cmd/gorizon` или `docker compose up -d --build`.
ТЗ и UI-спецификация ведутся локально в `docs/` и не входят в публичный репозиторий.

## Структура (границы из ТЗ)

```
gorizon-router/
├── cmd/gorizon/          # точка входа: ENV, воркеры, HTTP, graceful shutdown
├── internal/
│   ├── adminauth/        # bcrypt + JWT HttpOnly cookie, brute-force guard
│   ├── domain/           # чистый домен: типы, делающие невалидные состояния невозможными
│   ├── cache/            # ГРАНИЦА 1: горячий путь — immutable snapshot за atomic pointer
│   ├── compress/         # сжатие контекста: tool truncation + sliding window
│   ├── currency/         # конвертация стоимости в базовую валюту
│   ├── customroute/       # реестр /custom/* -> provider (longest prefix)
│   ├── store/            # МОСТ: SQLite -> Snapshot (единственный writer кэша)
│   ├── retention/        # воркер TTL: свёртка логов в daily_stats (7 дней), очистка response_cache
│   ├── db/               # ГРАНИЦА 3: SQLite (WAL), прагмы, миграции (embed SQL)
│   │   └── migrations/
│   ├── keypool/          # ротация ключей провайдера, Cooldown (429), Dead (401/402), Registry
│   ├── livetail/         # SSE-хаб живых событий для админки
│   ├── quota/            # квоты: парсинг заголовков, скользящее окно, поллер балансов
│   ├── proxy/            # ГРАНИЦА 2: RoundTripper, прокси-пулы, sticky, health-check, Kill Switch
│   ├── ratelimit/        # RPM/TPM клиентских ключей скользящим окном
│   ├── requestlog/       # асинхронный batched writer request_logs (переполнение -> drop, не блокировка)
│   ├── router/           # ГРАНИЦА 4: HTTP /v1 — auth, /v1/models, потоковый прокси, Комбо
│   ├── videotask/        # маппинг video task_id -> provider/key
│   ├── webui/            # embed админки (HTML/CSS/JS без сборки)
│   └── runtimepersist/   # фоновый flush статусов ключей и окон квот в SQLite
├── Dockerfile            # multi-stage: Go build -> alpine nonroot
└── docker-compose.yml    # порт, volume ./data:/app/data, healthcheck
```

## Глоссарий домена

| Термин | Значение |
| --- | --- |
| Model | Нормализованная модель провайдера. `PublicID` (alias, иначе `ModelID`) — то, что запрашивает клиент; `ModelID` — то, что уходит провайдеру. |
| Modality | Род работы модели: `chat`, `embedding`, `tts`, `stt`, `image`, `video`, `rerank`. |
| ClientKey | Виртуальный ключ `sk-grzn-...` для приложений-клиентов. В кэше и логах — только SHA-256 хеш и префикс. |
| ProviderKey | Один upstream-ключ/аккаунт внутри пула провайдера. Статусы: `active`, `cooldown`, `exhausted`, `disabled`. |
| Cooldown | Авто-заморозка ключа до `cooldown_until` после 429/исчерпания окна подписки. Окно берётся из `Retry-After` или `x-ratelimit-reset*` (побеждает самое длинное), по умолчанию 60 с, потолок 30 мин. |
| Dead key | Ключ, который апстрим отклонил (401/402). Статус `exhausted`; 429 его не воскрешает. |
| Rotation | Стратегия выбора ключа внутри провайдера: `round_robin` (взвешенный, smooth), `least_used`, `failover` (первый по id — основной). |
| Passive sniffing | Чтение остатков из заголовков ответа провайдера (`x-ratelimit-*`, `anthropic-ratelimit-*`) на лету, без задержки стрима. |
| Rolling window | Локальный счётчик запросов/токенов за окно (`quota_config_json`: `{"requests":45,"window":"5h"}`) для подписок без точных заголовков. |
| Quota poller | Фоновый опрос балансов по `providers.balance_probe_json` для каждого активного ключа. Интервал задаётся в конфиге (1 минута–24 часа), ошибки повторяются с экспоненциальной задержкой до 1 часа и не меняют статус ключа. |
| Combo | Виртуальное имя модели с цепочкой целей. `fallback` идёт по порядку, `weighted_round_robin` выбирает по весам, `cheapest_first` сортирует по цене, `least_latency` — по EWMA задержки провайдера. |
| TTFT | Время до первого байта ответа. В комбо-цепочке молчащий апстрим отменяется через `FirstByteTimeout` (по умолчанию 3 с) и запрос уходит следующей цели. |
| RPM / TPM / RPD | Лимиты клиентского ключа: запросы в минуту, запросы за скользящие 24 часа и токены в минуту. RPM/RPD проверяются до запроса; TPM пополняется токенами из `usage` non-stream JSON и SSE-чанков (OpenAI `usage`, Anthropic `input_tokens`/`output_tokens`), а без `usage` — оценкой `bytes/4`. `0` — без лимита. |
| IP ACL | `allowed_ips_json` ключа: список IP/CIDR. Чужой адрес получает 403 `ip_not_allowed` до обращения к провайдеру, попытка пишется в лог с `client_ip`. Адрес берётся из сокета, а `X-Forwarded-For`/`CF-Connecting-IP`/`X-Real-IP` читаются только от `GORIZON_TRUSTED_PROXIES`. |
| Upstream routing | `models.upstream_config_json`: `order`, `ignore`, `allow_fallbacks`, `quantizations`, `sort`, `extra_body`, `extra_headers`. Для агрегаторов объект `"provider"` инжектится в JSON-тело, а фактический хостер из ответа (`provider` или заголовок) пишется в `request_logs.sub_provider`. |
| Budget | Финансовый лимит ключа в базовой валюте. Расход начисляется в памяти, сбрасывается в SQLite раз в 15 с и учитывает `reset_period` (daily/monthly); исчерпанный бюджет отвечает 402 до обращения к провайдеру. |
| Async writer | `requestlog.Writer`: буферизированный канал + пакетная запись в `request_logs`; при переполнении событие дропается (счётчик `Dropped`), HTTP-ответ не ждёт SQLite. При shutdown очередь дочищается. |
| Cost | Стоимость = `prompt*input_price + completion*output_price` за 1M токенов. Валюта: явная `models.currency`, иначе `providers.price_currency`, иначе базовая из `settings["currency"]`; конвертация в базу идёт по этой эффективной валюте. |
| Price currency | `providers.price_currency` задаёт валюту цен провайдера. Пустая `models.currency` наследует её, `POST /admin/providers/{id}/models/reset-currency` с `{"scope":"all"\|"sync"}` очищает явные валюты моделей. |
| Balance probe | `providers.balance_probe_json`: путь, метод, JSON-пути полей, валюта, делитель, интервал и переопределение auth. Пресеты OpenRouter и DeepSeek, проверка через `POST /admin/providers/{id}/balance-probe/test`. |
| Video task | `POST /v1/video/generations` возвращает id и сохраняет маппинг id -> provider + provider key (миграция `0008` с каскадным удалением). `GET` поллит только владелец ключа ровно тем ключом, который создал задачу; маппинги живут 30 дней и ограничены 1000 на ключ. |
| Custom route | Префикс из `settings["custom_routes"]` (`{"routes":[{"prefix":"/custom/x","provider_id":1}]}`) проксируется как есть: тот же метод, тело, query; auth, лимиты и прокси-пулы применяет Gorizon. Ключ с непустым `allowed_models` получает маршрут только явным разрешением `custom:<prefix>`. |
| Compression | `compression_config_json` ключа: обрезка tool-выводов в середине и скользящее окно (system-промпт и последние N сообщений). Оценка токенов — `bytes/4`. |
| Live Tail | `GET /admin/logs/stream` (SSE) отдаёт события запросов в реальном времени; медленный подписчик теряет события, но не блокирует прокси. Доступ — admin-сессия или legacy bearer-токен. |
| Admin session | `POST /admin/login` проверяет bcrypt-хеш из `settings[admin_password_hash]` и кладёт JWT (HS256) в HttpOnly SameSite=Strict cookie; 5 неудач с одного IP за 5 минут дают 429. |
| Currency sync | Воркер `currency.Syncer` забирает курсы из `settings["currency_sync"]` (JSON, CBR XML, ECB XML или свой XML-маппинг) и атомарно заменяет живой конвертер; ручные курсы работают без воркера. |
| Admin UI | `/admin/` — встроенная через `embed` админка по локальной UI-спецификации: индустриальные токены, нулевые скругления, mono-данные, тема dark/light в localStorage, локализация EN/RU в `settings["ui_language"]`. Интерактивный CRUD: action headers с поиском, правый drawer 460px, пресеты провайдеров, inline-ключи и квоты, редактор комбо, массовый импорт прокси и ping. |
| Admin reads | `GET /admin/providers`, `/admin/client-keys`, `/admin/combos`, `/admin/proxies`, `/admin/settings`, `/admin/status`, `/admin/quotas`: только с admin-сессией. Ключи отдаются маской, proxy URL без credentials, секреты settings как `[redacted]`. |
| Admin CRUD | `POST/PUT/PATCH/DELETE /admin/providers`, `/admin/providers/{id}/keys`, `/admin/providers/{id}/models`, `/admin/combos`, `/admin/client-keys`, `/admin/proxy-pools`, `/admin/proxy-pools/{id}/proxies`, `/admin/settings`; `POST /admin/providers/{id}/models/sync`, `/admin/providers/{id}/models/reset-currency`, `/admin/providers/{id}/balance-probe/test`, `/admin/currency/sync`; `PUT /admin/password`. После записи hot snapshot и keypool/quota перезагружаются без рестарта. |
| Admin language | `PUT /admin/settings/ui_language` с `{"value":"en|ru"}`: сохраняет язык в `settings`, `/admin/session` возвращает его для начальной загрузки. |
| Admin quotas | `GET /admin/quotas`: runtime-окна по каждому provider key (requests/tokens, reset) и последнее upstream-наблюдение (balance, remaining, reset). Данные из памяти `quota.Registry`, без SQLite на горячем пути. |
| Provider key reset | `POST /admin/providers/{providerID}/keys/{keyID}/reset`: снимает cooldown/exhausted, пишет `status='active'` в SQLite и сразу обновляет живой pool, без рестарта. |
| Log history | `GET /admin/logs?limit=&client_key_id=&provider_key_id=&model=&status=&cache=1&client_ip=`: до 500 последних строк `request_logs`, новые сверху; в каждой строке есть `client_ip`, `sub_provider` и признак стрима. |
| Snapshot | Неизменяемый срез горячего состояния; публикация заменой указателя. |
| daily_stats | Компактные суточные суммы по клиентским ключам. Заполняется воркером ретенции перед удалением логов; `client_key_id = 0` — запрос без ключа. |
| Retention | Логи живут строго 7 дней: перед удалением суммы сворачиваются в `daily_stats` в той же транзакции. Просроченный `response_cache` и video-маппинги старше 30 дней удаляются тем же проходом. |
| Provider | Upstream AI-сервис в горячем состоянии: name, type, base_url, привязка к прокси-пулу. Креды лежат отдельно в `provider_keys`. |
| Kill Switch | Строгий режим (ТЗ модуль 6): если у провайдера назначен пул прокси и в момент запроса нет ни одного здорового прокси — запрос блокируется до дозвона (`ErrKillSwitchTriggered` → 503), фоллбэк на прямой IP запрещён. Мёртвый sticky-прокси тоже блокирует вместо ротации. Admin API не даёт включить kill switch без пула и не даёт удалить пул, назначенный kill-switch провайдеру (409). |
| Sticky proxy | Прокси, закреплённый за конкретным ключом провайдера (`provider_keys.sticky_proxy_id`) — критично для подписок Claude/ChatGPT. |
| Route | Метаданные запроса в контексте: provider → пул прокси → sticky-прокси. Вычисляет роутер (фаза 3), исполняет `proxy.State`. |
| Health check | HTTP-проба каждого прокси раз в 60 с по `health_check_url` с замером RTT; пустой URL означает TCP-пинг. Ответы `2xx`, `3xx`, а также `401/403/404/429` от цели считаются признаком рабочего туннеля; `407` и `5xx` от самого прокси дают `alive=false`. Флаг стартует `false` (fail-closed). Forward-прокси резолвит цель на своей стороне: netguard защищает соединение с прокси, а не адрес назначения. |

## Профили совместимости

Провайдер может хранить `compat_json`: декларативные правки для API, которые отличаются от OpenAI. Конфиг разбирается при загрузке провайдера, горячий путь его не парсит.

| Поле | Что делает |
| --- | --- |
| `strip_fields` | удаляет поля из корня JSON |
| `rename_fields` | переименовывает поля; цепочки запрещены |
| `role_mapping` | заменяет роли в `messages` |
| `merge_consecutive_roles` | склеивает подряд идущие сообщения одной роли; `tool` и сообщения с `tool_calls` не трогает |
| `strip_empty_tool_content` | удаляет пустой `content` при наличии `tool_calls` |
| `auth_header`, `auth_prefix` | свой заголовок и префикс; `"auth_prefix": ""` отправляет ключ как есть |
| `extra_headers` | статичные заголовки |
| `endpoint_overrides` | точная замена пути, например `/v1/chat/completions` → `/chat/completions` |

Правки тела применяются после `upstream_config_json` модели и только к JSON-запросам. Custom routes не проходят через правки тела.

В админке есть пресеты Mistral, DeepSeek, OpenCode Go и OpenRouter. OpenCode Go по-прежнему требует `x-opencode-session` от клиента; пресет добавляет только `User-Agent`.

`compat_json` хранится открытым текстом: не кладите туда API-ключи. Секреты живут в `provider_keys`.

## Соглашения

- Лимиты `0` означают «без лимита» (RPM/TPM/бюджет).
- Время в БД — unix-секунды (INTEGER); NULL — «не задано».
- Все таблицы STRICT, перечисления защищены CHECK: невалидное значение не записывается.
- Горячий путь (`/v1/models`, валидация ключей) не касается SQLite.

## Модель безопасности

- **Мастер-ключ.** `GORIZON_MASTER_KEY` не хранится в базе и не восстанавливается. Он шифрует ключи провайдеров, URL прокси и JWT-секрет админки; контрольная метка в `settings` не даёт запуститься с чужим ключом. Ответственность за хранение ключа и резервные копии лежит на пользователе.
- **Админка.** Пароль задаётся через одноразовую ссылку из лога или `GORIZON_ADMIN_PASSWORD`. Сессия — HttpOnly cookie, мутации требуют same-origin или `GORIZON_TRUSTED_ORIGINS`. Неудачные входы ограничены 5 попытками на IP за 5 минут и 30 попытками в минуту глобально.
- **CORS.** По умолчанию `*` для `/v1/*` и `/custom/*`: это API для клиентов. Админка и `/metrics` в CORS не участвуют; `/metrics` без токена доступен только с loopback.
- **Бюджет ключа мягкий.** Проверка и списание идут в памяти, поэтому при параллельных запросах возможен перерасход до (число одновременных запросов × стоимость одного). Настраивайте лимит с запасом или используйте fallback-комбо.
- **Прокси.** Kill switch не разрешает молчаливый прямой выход: если пул выбран, запрос идёт только через живой прокси или получает 503.

## Известные ограничения

- Runtime-состояние ключей и квот пишется фоновым `runtimepersist.Writer` раз в 15 секунд. Рестарт восстанавливает статусы/cooldown и суммарные окна запросов/токенов; точная история событий окна не сохраняется.
- Панель квот после рестарта восстанавливает суммарное окно и последнее upstream-наблюдение из `provider_keys.quota_state_json`.
- У сессионных подписок (OpenCode Go, Claude, ChatGPT) нет публичного контракта quota-эндпоинта, поэтому выдуманных адаптеров нет: их покрывают header sniffing и rolling window. Баланс остальных провайдеров описывается `balance_probe_json`, без нового Go-кода.
- Web UI: все разделы работают на реальных данных и поддержаны интерактивным CRUD с немедленным hot reload.
- Синхронизатор курсов сохраняет новые ставки в `settings` и сразу заменяет живой конвертер; CRUD настроек также перезагружает конвертер и custom routes без рестарта.
- TPM учитывает токены non-stream JSON-ответов, SSE-чанков с `usage` и кэш-хитов; если провайдер не прислал `usage`, применяется оценка `bytes/4`.
- TTL response cache читается из `cache_ttl_seconds` при старте; изменение настройки применяется после рестарта. Суммарный бюджет кэша задают `cache_max_bytes` (по умолчанию 512 МиБ) и `cache_max_rows` (10000): при переполнении вытесняются самые старые записи.
- Автосинхронизация моделей по расписанию пока не включена: синхронизация запускается кнопкой `[ СИНХР. С API ]` в карточке провайдера.
- Conditional-роутинг оценивает контекст как `bytes/4`, пока нет токенизатора.
- Custom passthrough не делает retry: тело запроса не буферизуется и передаётся один раз.
- Глобальный лимит 30 неудачных попыток входа в минуту позволяет заблокировать вход на минуту любому клиенту; это осознанный выбор ради защиты от распределённого перебора.
## Сборка и тесты

```sh
go build ./...
go test -race ./...
go test -bench . -benchtime 1s ./internal/cache/
```

CI (`.github/workflows/ci.yml`) запускается на каждый push и pull request и проверяет:

- `gofmt`, `go mod tidy -diff`, `go vet`;
- `go test -race` с покрытием и статическую сборку под `linux/amd64`;
- `govulncheck`;
- визуальные проверки админки в Chrome: обе темы, desktop и 390px, контраст, переполнение, футер, фокус и доступные имена контролов;
- Docker-образ: smoke-тест проверяет, что контейнер не стартует без `GORIZON_MASTER_KEY`, поднимается с ключом, отвечает `/healthz` и отклоняет неверный пароль администратора.

Визуальные проверки запускаются локально так:

```sh
node scripts/visual-check.mjs
```

Нужны Node 22+ и Chrome/Chromium (`CHROME_PATH`, если браузер не найден автоматически). Скрипт собирает роутер, поднимает временную SQLite-базу, заполняет её демо-данными и сохраняет скриншоты и `report.json` в `visual-report/`. Проверки не сравнивают пиксели с эталоном: они падают на горизонтальном переполнении, низком контрасте, невидимом футере и контролах без доступного имени.

## Установка

Готовые бинарники лежат в [GitHub Releases](https://github.com/nimero/gorizon-router/releases): Linux и macOS — `tar.gz`, Windows — `zip`, платформы `amd64` и `arm64`.

```sh
VERSION=0.1.0
curl -LO "https://github.com/nimero/gorizon-router/releases/download/v$VERSION/gorizon-router_${VERSION}_linux_amd64.tar.gz"
curl -LO "https://github.com/nimero/gorizon-router/releases/download/v$VERSION/checksums.txt"
sha256sum -c checksums.txt --ignore-missing
```

Подпись `checksums.txt` проверяется через cosign keyless:

```sh
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/nimero/gorizon-router/.github/workflows/release.yml@refs/tags/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```

Запуск:

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
./gorizon serve
```

`GORIZON_MASTER_KEY` обязателен и не восстанавливается: без него зашифрованные ключи провайдеров и прокси не прочитать. Сохраните его в менеджере секретов.

При первом запуске без `GORIZON_ADMIN_PASSWORD` сервер печатает в лог ссылку `http://<host>:<port>/admin/setup?token=...`. Откройте её и задайте пароль администратора в браузере; ссылка одноразовая и живёт 30 минут.

На macOS неподписанный бинарник может быть заблокирован Gatekeeper:

```sh
xattr -d com.apple.quarantine ./gorizon
```

## Запуск

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
GORIZON_ADMIN_PASSWORD=change-me GORIZON_DATA_DIR=./data go run ./cmd/gorizon
```

Переменные окружения:

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `GORIZON_MASTER_KEY` | — (обязательна) | ключ `AES-256-GCM` для секретов в БД; 64 hex-символа или пароль от 32 символов |
| `GORIZON_PORT` | `8080` | HTTP-порт |
| `GORIZON_LISTEN_ADDR` | `0.0.0.0` | адрес прослушивания; `127.0.0.1` закрывает админку от локальной сети |
| `GORIZON_DATA_DIR` | `./data` | директория `gorizon.db`, WAL и SHM |
| `GORIZON_ADMIN_PASSWORD` | пусто | первичный пароль админа; создаётся только если хеша ещё нет |
| `GORIZON_COOKIE_SECURE` | `false` | ставить `Secure` на admin-cookie; также включается автоматически при прямом TLS или доверенном `X-Forwarded-Proto: https` |
| `GORIZON_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | прокси, которым доверяем `X-Forwarded-For`, `CF-Connecting-IP`, `X-Real-IP` |
| `GORIZON_TRUSTED_ORIGINS` | пусто | дополнительные Origin для admin-мутаций и live-логов; same-host разрешён всегда |
| `GORIZON_CORS_ALLOWED_ORIGINS` | `*` | Origin для браузерных вызовов `/v1/*` и `/custom/*`; запросы без `Origin` не блокируются |
| `GORIZON_PPROF_ADDR` | пусто | loopback-адрес для Go-профилей (`127.0.0.1:6061`); внешний адрес отклоняется |
| `GORIZON_CURRENCY_SYNC_URL` | пусто | endpoint JSON/XML для суточного syncer; запасной вариант, если `settings["currency_sync"]` не задан |
| `GORIZON_CURRENCY_SYNC_FORMAT` | `json` | формат запасного источника: `json`, `cbr`, `ecb` или `xml` |
| `GORIZON_MAX_CUSTOM_BODY_MB` | `512` | предел тела для `/custom/*` |
| `GORIZON_MAX_INFLIGHT_BODY_MB` | `512` | общий бюджет памяти для буферизованных JSON-тел; сверх него ответ 503 `server_busy` с `Retry-After: 1` |
| `GORIZON_DEFAULT_MAX_TOKENS` | `4096` | `max_tokens` для OpenAI-запроса без лимита, когда он уходит в Anthropic |
| `GORIZON_BREAKER_FAILURES` | `5` | сбоев подряд до размыкания circuit breaker провайдера |
| `GORIZON_BREAKER_WINDOW` | `60` | окно в секундах, в котором считаются сбои |
| `GORIZON_BREAKER_BASE` | `30` | первый штраф в секундах; дальше удваивается |
| `GORIZON_BREAKER_MAX` | `600` | потолок штрафа в секундах |
| `GORIZON_METRICS_TOKEN` | пусто | Bearer-токен для `/metrics`; без него скрейп разрешён только с loopback |
| `GORIZON_DIAGNOSTIC_HEADERS` | `true` | заголовки `X-Gorizon-*` в ответах `/v1/*`; `false` отключает |
| `TZ` | системная | таймзона контейнера или процесса |

По умолчанию `GORIZON_CORS_ALLOWED_ORIGINS=*` разрешает запросы с любого браузерного Origin. Для публичного API ограничьте список конкретными доменами.

Без `GORIZON_MASTER_KEY` роутер не стартует. Ключ шифрует `provider_keys.api_key_or_token`, `proxies.url` и `providers.custom_headers_json` (префикс `enc:v1:`); в `settings[master_key_canary]` лежит контрольная метка, поэтому неверный ключ останавливает запуск до записи. База, созданная до шифрования, переводится на него автоматически при первом старте с ключом. Сам ключ нигде не сохраняется — держите его в `.env`, docker-compose или systemd.

На POSIX каталог данных создаётся с правами `0700`, а файлы `gorizon.db*` — `0600`. Резервные копии всё равно стоит защищать на уровне ОС.

Docker:

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
export GORIZON_ADMIN_PASSWORD=change-me
export GORIZON_VERSION=0.1.0
docker compose up -d --build
curl http://127.0.0.1:8080/healthz
```

Порт опубликован только на `127.0.0.1`; для внешнего доступа поставьте TLS-терминатор и включите `GORIZON_COOKIE_SECURE=true`.

`GORIZON_VERSION` уходит в сборку как `-X ...version`, поэтому версия видна в `/admin/status` и в админке. Без неё образ собирается с `0.1.0-dev`, а тег остаётся `gorizon-router:latest`; с ней тег становится `gorizon-router:0.1.0`. Сохраните `GORIZON_MASTER_KEY`: без него база не расшифруется.

Данные лежат в named volume `gorizon-data`, а не в `./data`. Volume переживает `docker compose down` и удаляется только вместе с `docker compose down -v`; владельца ему выставляет образ, поэтому на Linux не нужно вручную подбирать права. Контейнер работает от `nonroot`, healthcheck опрашивает `/healthz`, остановка идёт через graceful shutdown с финальным flush и `PRAGMA wal_checkpoint(TRUNCATE)`.

### Переезд с `./data`

Если база уже лежит в `./data` от старой конфигурации с bind mount:

```sh
docker compose down
docker volume create gorizon-data
docker run --rm \
  -v "$PWD/data:/from:ro" \
  -v "gorizon-data:/to" \
  alpine sh -c 'cp -a /from/. /to/ && chown -R 10001:10001 /to'
docker compose up -d
```

`cp -a` переносит `gorizon.db`, WAL и SHM, `chown` выставляет владельца контейнера. После проверки старый `./data` можно удалить.

### Бэкап и восстановление

Остановите контейнер, чтобы WAL не менялся во время копирования:

```sh
docker compose stop gorizon-router
mkdir -p backups
docker run --rm \
  -v "gorizon-data:/data:ro" \
  -v "$PWD/backups:/backup" \
  alpine tar czf "/backup/gorizon-$(date +%F-%H%M).tar.gz" -C /data .
docker compose start gorizon-router
```

Восстановление в пустой volume:

```sh
docker compose down
docker volume rm gorizon-data
docker volume create gorizon-data
docker run --rm \
  -v "gorizon-data:/data" \
  -v "$PWD/backups:/backup:ro" \
  alpine sh -c 'tar xzf /backup/gorizon-YYYY-MM-DD-HHMM.tar.gz -C /data && chown -R 10001:10001 /data'
docker compose up -d
```

`GORIZON_MASTER_KEY` храните отдельно от архива: без него ключи провайдеров в базе не расшифровать.

### Образ из GHCR

Два канала образов: `edge` для разработки и `latest` для стабильной эксплуатации.

| Тег | Когда появляется | Для чего |
| --- | --- | --- |
| `edge` | каждый push в `main` | свежие изменения, ежедневная разработка |
| `latest` | тег `vX.Y.Z` или ручной запуск CI с флагом `latest` | стабильная эксплуатация |
| `X.Y.Z`, `X.Y` | тег `vX.Y.Z` | воспроизводимая установка конкретного релиза |
| `sha-<sha>` | каждый прогон публикации | пин к конкретному коммиту |

Публикация стартует только после зелёных `test`, `vuln`, `docker-smoke`, `visual` и `e2e`, поэтому красный прогон не двигает ни `edge`, ни `latest`. Ночной прогон по расписанию образ не публикует.

Продвинуть текущую сборку `main` в `latest`, не выпуская релизный тег: Actions, workflow `CI`, Run workflow, ветка `main`, включить флаг `latest`. Образы собираются под `linux/amd64` и `linux/arm64`.

```sh
docker run -d --name gorizon-router -p 8080:8080 \
  -e GORIZON_MASTER_KEY="$GORIZON_MASTER_KEY" \
  -e GORIZON_ADMIN_PASSWORD=change-me \
  -v gorizon-data:/app/data \
  ghcr.io/nimero/gorizon-router:edge
```

Именованный volume получает владельца из образа, поэтому на Linux не требует ручной настройки прав. Пока репозиторий приватный, образ тоже приватный: перед pull нужен `docker login ghcr.io`.

## Лицензия

Проект распространяется по лицензии MIT, полный текст в [LICENSE](LICENSE).
