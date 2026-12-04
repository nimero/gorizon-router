# Gorizon

[![CI](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml/badge.svg)](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-FFA200.svg)](LICENSE)
![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8.svg)

Шлюз для LLM-провайдеров на Go. Клиенты ходят в один адрес по протоколу OpenAI или Anthropic, а Gorizon раздаёт запросы по вашим провайдерам и подпискам: меняет ключи, упёршиеся в лимит, переводит запрос на следующую модель, если провайдер молчит, и считает квоты и расходы. Один бинарник, SQLite внутри, админка встроена.

> Проект в разработке: API, схема базы и интерфейс могут меняться до первого стабильного релиза.

![Обзор: запросы в реальном времени и квоты провайдеров](docs/screenshots/ru-dark-overview.png)

## Что умеет

- У каждого провайдера пул ключей. На 429 ключ уходит на паузу до времени из `Retry-After` или `x-ratelimit-reset`, запрос повторяется другим ключом. Ротация круговая с весами, по наименьшему числу запросов или основной с резервом.
- Комбо дают одно имя модели, за которым стоят несколько целей. Цель выбирается по порядку, по весам, сначала дешёвые, по наименьшей задержке или по длине контекста. Тишина провайдера дольше 3 секунд переводит запрос к следующей цели.
- Остатки квот читаются из заголовков ответа, для подписок без них ведётся скользящее окно, балансы API опрашиваются пробником.
- Приложения получают свои ключи `sk-grzn-…` с лимитами RPM, RPD и TPM, бюджетом в базовой валюте, списками моделей и IP.
- Прокси-пулы HTTP и SOCKS5 проверяются раз в минуту, прокси закрепляется за ключом, а kill switch отвечает 503 вместо выхода с IP сервера.
- Кэш ответов лежит в SQLite: повтор отдаётся без похода к провайдеру и без расхода квоты.
- Поддержаны Chat Completions, Responses и Anthropic Messages с переводом форматов, эмбеддинги, аудио, картинки, видеозадачи и сквозные маршруты `/custom/*`.

## Производительность

Gorizon, [9router](https://github.com/decolua/9router) и [LiteLLM](https://github.com/BerriAI/litellm) на одном ноутбуке против одного мок-апстрима, который отвечает за 2 мс. Таблица показывает, сколько добавляет сам шлюз.

| | Напрямую | **Gorizon** | 9router | LiteLLM |
|---|---:|---:|---:|---:|
| Ответ, один клиент, p50 | 2.59 ms | **2.62 ms** | 8.02 ms | 20.35 ms |
| Первый токен в стриме, один клиент, p50 | 2.85 ms | **3.19 ms** | 8.60 ms | 23.03 ms |
| `GET /v1/models`, p50 | 0.31 ms | **0.34 ms** | 286 ms | 10.28 ms |
| RPS без стрима, 50 клиентов | 21 887 | **13 408** | 244 | 62 |
| p99 без стрима, 50 клиентов | 3.18 ms | **6.52 ms** | 291 ms | 866 ms |
| Первый токен p99, 200 стримов | 3.39 ms | **5.58 ms** | 683 ms | 9 953 ms |
| Память после старта | | **15 MB** | 97 MB | 449 MB |
| Память на пике | | **79 MB** | 521 MB | 534 MB |

Windows 11, Ryzen 7 7730U, 27.11.2026: Gorizon `d698929`, 9router 0.5.123, LiteLLM 1.111.0 с одним воркером, все с настройками по умолчанию. На Linux с несколькими воркерами LiteLLM даст больше RPS, задержка одного запроса останется прежней. Методика, ограничения и команды для повтора лежат в [docs/BENCHMARK.md](docs/BENCHMARK.md), код нагрузки в [tools/compare](tools/compare).

## Быстрый старт

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)   # сохраните его: без ключа база не откроется
docker run -d --name gorizon -p 127.0.0.1:8080:8080 \
  -e GORIZON_MASTER_KEY -v gorizon-data:/app/data \
  ghcr.io/nimero/gorizon-router:edge
docker logs gorizon | grep /admin/setup              # одноразовая ссылка для пароля администратора
```

Тег `edge` обновляется при ручном запуске CI, поэтому может отставать от `main`.

Дальше в админке на `http://127.0.0.1:8080/admin/`:

1. «Провайдеры и ключи» → «Добавить провайдера», выберите пресет, вставьте ключи по одному в строке.
2. Раскройте «Модели» и нажмите «Синхронизировать с API».
3. «Клиентские ключи» → «Добавить ключ». Ключ показывается один раз.

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-grzn-..." -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"ping"}]}'
```

Без Docker, из исходников: `go run ./cmd/gorizon` (Go 1.27). Готовых релизов пока нет.

## Подключение клиентов

| Клиент | Настройка |
|---|---|
| Claude Code | `ANTHROPIC_BASE_URL=http://127.0.0.1:8080`, `ANTHROPIC_AUTH_TOKEN=sk-grzn-...`, `ANTHROPIC_MODEL=<модель или комбо>` |
| OpenAI SDK, Codex, OpenCode | базовый URL `http://127.0.0.1:8080/v1`, ключ `sk-grzn-...` |
| Anthropic SDK | базовый URL `http://127.0.0.1:8080`, ключ `sk-grzn-...` |

Claude Code работает и через OpenAI-совместимых провайдеров: Gorizon переводит запрос и поток ответа. Готовые примеры лежат в [examples/](examples).

В ответах есть диагностические заголовки: `X-Gorizon-Provider`, `X-Gorizon-Attempts`, `X-Gorizon-Cache`, `X-Gorizon-Cost`, `X-Request-Id`. Отключаются переменной `GORIZON_DIAGNOSTIC_HEADERS=false`.

## Интерфейс

| | |
|---|---|
| ![Провайдеры и модели](docs/screenshots/ru-light-providers.png) | ![Комбо](docs/screenshots/ru-dark-combos.png) |
| ![Клиентские ключи](docs/screenshots/ru-light-client-keys.png) | ![Логи](docs/screenshots/ru-dark-logs.png) |

Админка работает с телефона: таблицы складываются в карточки, обзор делится на две вкладки.

<p>
  <img src="docs/screenshots/en-dark-mobile-overview.png" width="260" alt="Обзор на телефоне">
  <img src="docs/screenshots/en-light-mobile-providers.png" width="260" alt="Провайдеры на телефоне">
</p>

## Настройка

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `GORIZON_MASTER_KEY` | обязательна | ключ AES-256-GCM для секретов в базе: 64 hex-символа или пароль от 32 символов |
| `GORIZON_PORT` | `8080` | HTTP-порт |
| `GORIZON_LISTEN_ADDR` | `0.0.0.0` | адрес прослушивания; `127.0.0.1` закрывает сервер от локальной сети |
| `GORIZON_DATA_DIR` | `./data` | каталог `gorizon.db`, WAL и SHM |
| `GORIZON_ADMIN_PASSWORD` | пусто | пароль администратора на первом запуске вместо ссылки из лога |
| `GORIZON_COOKIE_SECURE` | `false` | флаг `Secure` для cookie админки; включается сам при TLS или доверенном `X-Forwarded-Proto: https` |
| `GORIZON_TRUSTED_PROXIES` | `127.0.0.1/32,::1/128` | кому верить в `X-Forwarded-For`, `CF-Connecting-IP`, `X-Real-IP` |
| `GORIZON_TRUSTED_ORIGINS` | пусто | дополнительные Origin для изменений через админку и живых логов |
| `GORIZON_CORS_ALLOWED_ORIGINS` | `*` | Origin для браузерных вызовов `/v1/*` и `/custom/*` |
| `GORIZON_PPROF_ADDR` | пусто | loopback-адрес для Go-профилей, например `127.0.0.1:6061` |
| `GORIZON_CURRENCY_SYNC_URL` | пусто | источник курсов, если он не задан в настройках |
| `GORIZON_CURRENCY_SYNC_FORMAT` | `json` | формат этого источника: `json`, `cbr`, `ecb` или `xml` |
| `GORIZON_MAX_CUSTOM_BODY_MB` | `512` | предел тела для `/custom/*` |
| `GORIZON_MAX_INFLIGHT_BODY_MB` | `512` | общий бюджет памяти на тела запросов; сверх него ответ 503 `server_busy` |
| `GORIZON_DEFAULT_MAX_TOKENS` | `4096` | `max_tokens` для запроса OpenAI без лимита, который уходит в Anthropic |
| `GORIZON_BREAKER_FAILURES` | `5` | сбоев подряд до отключения провайдера |
| `GORIZON_BREAKER_WINDOW` | `60` | окно подсчёта сбоев, секунды |
| `GORIZON_BREAKER_BASE` | `30` | первая пауза провайдера, секунды; дальше удваивается |
| `GORIZON_BREAKER_MAX` | `600` | потолок паузы, секунды |
| `GORIZON_METRICS_TOKEN` | пусто | Bearer-токен для `/metrics`; без него метрики доступны только с loopback |
| `GORIZON_DIAGNOSTIC_HEADERS` | `true` | заголовки `X-Gorizon-*` в ответах |
| `TZ` | системная | часовой пояс |

## Безопасность

- `GORIZON_MASTER_KEY` нигде не хранится. Им зашифрованы ключи провайдеров, адреса прокси и секрет сессий админки; контрольная метка в базе не даёт запуститься с чужим ключом.
- Клиентские ключи хранятся только хешем SHA-256, в логах виден префикс.
- Сессия админки живёт в HttpOnly-cookie, изменения принимаются только с того же Origin или из `GORIZON_TRUSTED_ORIGINS`. Вход ограничен 5 попытками на IP за 5 минут и 30 попытками в минуту на весь сервер.
- Kill switch не допускает молчаливого прямого выхода: если провайдеру назначен пул, запрос идёт только через живой прокси или получает 503.
- Вход в админку можно защитить вторым фактором (раздел «Настройки»): код из приложения-аутентификатора или один из 10 одноразовых резервных. Секрет зашифрован мастер-ключом. После 10 неверных кодов проверка закрыта 15 минут. Клиентских ключей это не касается. Без приложения и кодов выполните на сервере `gorizon disable-2fa` (в Docker: `docker compose exec gorizon-router gorizon-router disable-2fa`).
- Бюджет ключа проверяется в памяти, поэтому при параллельных запросах возможен перерасход в пределах числа одновременных запросов, умноженного на цену одного.

## Эксплуатация

<details>
<summary>Docker Compose, теги образов, бэкап</summary>

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
export GORIZON_ADMIN_PASSWORD=change-me
docker compose up -d --build
curl http://127.0.0.1:8080/healthz
```

Данные лежат в named volume `gorizon-data`, он переживает `docker compose down` и удаляется только с `-v`. Контейнер работает от `nonroot` и при остановке сбрасывает WAL в базу.

| Тег | Когда появляется |
| --- | --- |
| `edge` | ручной запуск CI на `main` |
| `latest`, `X.Y.Z`, `X.Y` | релизный тег `vX.Y.Z` |
| `sha-<sha>` | каждая публикация, для привязки к коммиту |

Образы собираются под `linux/amd64` и `linux/arm64`. Пока репозиторий приватный, перед `docker pull` нужен `docker login ghcr.io`.

Бэкап: остановите контейнер, чтобы WAL не менялся, и упакуйте volume.

```sh
docker compose stop gorizon-router
docker run --rm -v gorizon-data:/data:ro -v "$PWD/backups:/backup" \
  alpine tar czf "/backup/gorizon-$(date +%F-%H%M).tar.gz" -C /data .
docker compose start gorizon-router
```

Восстановление в пустой volume:

```sh
docker compose down && docker volume rm gorizon-data && docker volume create gorizon-data
docker run --rm -v gorizon-data:/data -v "$PWD/backups:/backup:ro" \
  alpine sh -c 'tar xzf /backup/gorizon-YYYY-MM-DD-HHMM.tar.gz -C /data && chown -R 10001:10001 /data'
docker compose up -d
```

Мастер-ключ храните отдельно от архива.

Подпись `checksums.txt` у релизов проверяется через cosign keyless:

```sh
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/nimero/gorizon-router/.github/workflows/release.yml@refs/tags/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
```

</details>

## Известные ограничения

- Состояние ключей и окна квот сохраняются в базу раз в 15 секунд. После перезапуска восстанавливаются статусы, паузы и суммы окон, но не точная история событий.
- У подписок OpenCode Go, Claude и ChatGPT нет публичного эндпоинта квот, поэтому их остатки берутся из заголовков и скользящего окна.
- `cache_ttl_seconds` читается при старте, его изменение работает после перезапуска.
- Автоматическая синхронизация моделей по расписанию ещё не включена, синхронизация запускается кнопкой.
- Условные комбо и сжатие контекста оценивают размер как `байты / 4`, токенизатора пока нет.
- Сквозные маршруты `/custom/*` не повторяют запрос: тело не буферизуется.

## Разработка

```sh
go build ./...
go test -race ./...
node scripts/visual-check.mjs   # нужны Node 22+ и Chrome или Edge
```

CI на каждый push в `main` проверяет `gofmt`, `go vet`, `go mod tidy`, тесты с `-race`, `govulncheck`, end-to-end сценарии и примеры. На pull request, тегах и при ручном запуске добавляются Docker-образ и визуальные проверки админки в обеих темах на десктопе и 390 px. Устройство кода, глоссарий и профили совместимости описаны в [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Лицензия

[MIT](LICENSE).
