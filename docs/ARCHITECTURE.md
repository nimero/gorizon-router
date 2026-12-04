# Gorizon: устройство

Справочник для тех, кто читает или меняет код. Как пользоваться роутером, описано в [README](../README.md).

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
│   ├── totp/             # TOTP (RFC 6238) и резервные коды для второго фактора админки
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
| Admin 2FA | Необязательный второй фактор: `settings[admin_totp]` (секрет, последний принятый шаг, хеши резервных кодов) зашифрован мастер-ключом и скрыт из API настроек. `POST /admin/login` принимает `code`; `GET /admin/2fa`, `POST /admin/2fa/setup`, `/enable`, `/disable`. Принятый код повторно не действует, включение завершает остальные сессии, аварийное снятие: `gorizon disable-2fa`. |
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
| `session_header` | имя заголовка, в который Gorizon кладёт идентификатор диалога, если клиент его не прислал |

Правки тела применяются после `upstream_config_json` модели и только к JSON-запросам. Custom routes не проходят через правки тела.

В админке есть пресеты Mistral, DeepSeek, OpenCode Go и OpenRouter. Пресет OpenCode Go задаёт `User-Agent` и `session_header: "x-opencode-session"`: Gorizon сам отправляет этот заголовок, стабильный для каждого диалога (хеш клиентского ключа и начала переписки), а значение от клиента не перезаписывает.

`compat_json` хранится открытым текстом: не кладите туда API-ключи. Секреты живут в `provider_keys`.

## Соглашения

- Лимиты `0` означают «без лимита» (RPM/TPM/бюджет).
- Время в БД — unix-секунды (INTEGER); NULL — «не задано».
- Все таблицы STRICT, перечисления защищены CHECK: невалидное значение не записывается.
- Горячий путь (`/v1/models`, валидация ключей) не касается SQLite.

