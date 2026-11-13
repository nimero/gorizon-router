# gorizon-router

Gorizon — легковесный мультимодальный AI-прокси, менеджер квот и маршрутизатор.
Единый бинарник, встроенный SQLite (WAL), нулевая буферизация стримов.
ТЗ: `tz_ai_router.md`. Реализация идёт по фазам раздела 5 ТЗ.

## Структура (границы из ТЗ)

```
gorizon-router/
├── cmd/gorizon/          # точка входа (появится вместе с HTTP-сервером)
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
│   └── writer/           # асинхронный writer логов/квот в SQLite (фаза 4)
└── tz_ai_router.md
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
| Quota poller | Фоновый опрос балансовых эндпоинтов: OpenRouter `/api/v1/auth/key`, DeepSeek `/user/balance`. Ошибка одного провайдера не останавливает остальные. |
| Combo | Виртуальное имя модели с цепочкой целей. `fallback` идёт по порядку, `weighted_round_robin` выбирает по весам, `cheapest_first` сортирует по цене, `least_latency` — по EWMA задержки провайдера. |
| TTFT | Время до первого байта ответа. В комбо-цепочке молчащий апстрим отменяется через `FirstByteTimeout` (по умолчанию 3 с) и запрос уходит следующей цели. |
| RPM / TPM | Лимиты клиентского ключа за минуту. RPM проверяется до запроса; TPM пополняется токенами из `usage` разобранных ответов. `0` — без лимита. |
| Budget | Финансовый лимит ключа в базовой валюте. Исчерпанный бюджет отвечает 402 до обращения к провайдеру. |
| Async writer | `requestlog.Writer`: буферизированный канал + пакетная запись в `request_logs`; при переполнении событие дропается (счётчик `Dropped`), HTTP-ответ не ждёт SQLite. При shutdown очередь дочищается. |
| Cost | Стоимость = `prompt*input_price + completion*output_price` за 1M токенов, конвертируется в базовую валюту из `settings["currency"]`. Попадание в кэш пишется с cost 0. |
| Video task | `POST /v1/video/generations` возвращает id и сохраняет маппинг id -> provider + provider key (миграция `0004`). `GET` поллит только владелец ключа ровно тем ключом, который создал задачу. |
| Custom route | Префикс из `settings["custom_routes"]` (`{"routes":[{"prefix":"/custom/x","provider_id":1}]}`) проксируется как есть: тот же метод, тело, query; auth, лимиты и прокси-пулы применяет Gorizon. |
| Compression | `compression_config_json` ключа: обрезка tool-выводов в середине и скользящее окно (system-промпт и последние N сообщений). Оценка токенов — `bytes/4`. |
| Live Tail | `GET /admin/logs/stream` (SSE) отдаёт события запросов в реальном времени; медленный подписчик теряет события, но не блокирует прокси. Доступ — admin-сессия или legacy bearer-токен. |
| Admin session | `POST /admin/login` проверяет bcrypt-хеш из `settings[admin_password_hash]` и кладёт JWT (HS256) в HttpOnly SameSite=Strict cookie; 5 неудач с одного IP за 5 минут дают 429. |
| Currency sync | Воркер `currency.Syncer` раз в сутки забирает `{"base","rates"}` с настроенного URL и сохраняет в `settings["currency"]`; ручные курсы работают без воркера. |
| Admin UI | `/admin/` — встроенная через `embed` админка по ui.md: индустриальные токены, нулевые скругления, mono-данные, тема dark/light в localStorage, локализация EN/RU в `settings["ui_language"]`. Разделы: вход, overview с runtime-квотами, live-логи по SSE, история с фильтрами, providers & keys, smart combos, client keys, proxy pools, settings. Все разделы читают реальные данные; запись пока ограничена сбросом ключа и языком. |
| Admin reads | `GET /admin/providers`, `/admin/client-keys`, `/admin/combos`, `/admin/proxies`, `/admin/settings`, `/admin/status`, `/admin/quotas`: только с admin-сессией. Ключи отдаются маской, proxy URL без credentials, секреты settings как `[redacted]`. |
| Admin language | `PUT /admin/settings/ui_language` с `{"value":"en|ru"}`: сохраняет язык в `settings`, `/admin/session` возвращает его для начальной загрузки. |
| Admin quotas | `GET /admin/quotas`: runtime-окна по каждому provider key (requests/tokens, reset) и последнее upstream-наблюдение (balance, remaining, reset). Данные из памяти `quota.Registry`, без SQLite на горячем пути. |
| Provider key reset | `POST /admin/providers/{providerID}/keys/{keyID}/reset`: снимает cooldown/exhausted, пишет `status='active'` в SQLite и сразу обновляет живой pool, без рестарта. |
| Log history | `GET /admin/logs?limit=&client_key_id=&provider_key_id=&model=&status=&cache=1`: до 500 последних строк `request_logs`, новые сверху; фильтры и лимит проверяются на сервере. |
| Snapshot | Неизменяемый срез горячего состояния; публикация заменой указателя. |
| daily_stats | Компактные суточные суммы по клиентским ключам. Заполняется воркером ретенции перед удалением логов; `client_key_id = 0` — запрос без ключа. |
| Retention | Логи живут строго 7 дней: перед удалением суммы сворачиваются в `daily_stats` в той же транзакции. Просроченный `response_cache` удаляется тем же проходом. |
| Provider | Upstream AI-сервис в горячем состоянии: name, type, base_url, привязка к прокси-пулу. Креды лежат отдельно в `provider_keys`. |
| Kill Switch | Строгий режим (ТЗ модуль 6): если у провайдера назначен пул прокси и в момент запроса нет ни одного здорового прокси — запрос блокируется до дозвона (`ErrKillSwitchTriggered` → 503), фоллбэк на прямой IP запрещён. Мёртвый sticky-прокси тоже блокирует вместо ротации (смена IP может забанить аккаунт). |
| Sticky proxy | Прокси, закреплённый за конкретным ключом провайдера (`provider_keys.sticky_proxy_id`) — критично для подписок Claude/ChatGPT. |
| Route | Метаданные запроса в контексте: provider → пул прокси → sticky-прокси. Вычисляет роутер (фаза 3), исполняет `proxy.State`. |
| Health check | TCP-пинг каждого прокси по таймеру (дефолт 60 с) с замером RTT; флаг alive стартует `false` (fail-closed). |

## Соглашения

- Лимиты `0` означают «без лимита» (RPM/TPM/бюджет).
- Время в БД — unix-секунды (INTEGER); NULL — «не задано».
- Все таблицы STRICT, перечисления защищены CHECK: невалидное значение не записывается.
- Горячий путь (`/v1/models`, валидация ключей) не касается SQLite.

## Известные ограничения

- Runtime-состояние ключей (cooldown, dead) живёт в памяти `keypool`. До записи в `provider_keys` (воркер фазы 4) рестарт процесса вернёт ключи в `active`.
- Runtime-состояние квот (окно, наблюдения) живёт в памяти `quota.Registry`; в `provider_keys.quota_state_json` оно пока не пишется.
- У сессионных подписок (OpenCode Go, Claude, ChatGPT) нет публичного контракта quota-эндпоинта, поэтому выдуманных адаптеров нет: их покрывают header sniffing и rolling window. Поллер поддерживает OpenRouter и DeepSeek; новый провайдер добавляется реализацией `quota.Probe`.
- Web UI: вход, overview с runtime-квотами, live-логи, история и разделы providers/combos/client keys/proxies/settings работают на реальных данных. Из записи доступны reset provider key и язык интерфейса; остальной CRUD появится вместе с общим reload hot-состояния.
- Панель квот показывает runtime-состояние: локальное rolling window и последнее upstream-наблюдение. После рестарта окна и балансы обнуляются, пока runtime-состояние ключей/квот не пишется в SQLite.
- Синхронизатор курсов сохраняет новые ставки в `settings`; уже запущенный конвертер подхватит их при следующей загрузке конфигурации.
- TPM учитывает токены разобранных non-stream JSON-ответов и кэша; для SSE-стримов подсчёт токенов появится вместе с парсером usage-чанков.
- Conditional-роутинг оценивает контекст как `bytes/4`, пока нет токенизатора.
- Custom passthrough не делает retry: тело запроса не буферизуется и передаётся один раз.
## Сборка и тесты

```sh
go build ./...
go test -race ./...
go test -bench . -benchtime 1s ./internal/cache/
```
