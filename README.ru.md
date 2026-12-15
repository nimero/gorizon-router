# Gorizon

[![CI](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml/badge.svg)](https://github.com/nimero/gorizon-router/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-FFA200.svg)](LICENSE)
![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8.svg)

**Русский** · [English](README.md)

**Один адрес для всех моделей.**

Принимает запросы в форматах OpenAI и Anthropic и передаёт их любому совместимому провайдеру, переводя формат при необходимости. Ротация ключей, запасные цепочки и учёт расходов.

> Версия 0.x: API, схема базы и интерфейс ещё могут меняться между минорными версиями. Изменения перечислены в [CHANGELOG](CHANGELOG.md).

![Обзор: запросы в реальном времени и квоты провайдеров](docs/screenshots/ru-dark-overview.png)

## Что умеет

- Пул ключей у каждого провайдера с ротацией и паузой на лимитах.
- Комбо: одно имя модели, несколько целей и переключение при сбое.
- Учёт квот, балансов и расходов.
- Клиентские ключи с лимитами, бюджетом, сроком действия и списками доступа.
- Статистика по ключам и моделям, проверка модели одной кнопкой, резервная копия и перенос настроек из админки.
- Прокси-пулы HTTP и SOCKS5 с kill switch.
- Кэширование ответов: повторный запрос возвращается из кэша, если кэш включён в ключе.
- Автообновление списка моделей.
- Chat Completions, Responses и Anthropic Messages с переводом форматов, эмбеддинги, аудио, картинки, видео и сквозные маршруты.
- Админка на русском и английском, тёмная и светлая тема, работает с телефона.
- Двухфакторный вход в админку.

## Производительность

Накладные расходы шлюза в сравнении с [9router](https://github.com/decolua/9router) и [LiteLLM](https://github.com/BerriAI/litellm).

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

Один ноутбук (Windows 11, Ryzen 7 7730U), мок-апстрим, настройки по умолчанию. Методика, версии и ограничения замера: [docs/BENCHMARK.md](docs/BENCHMARK.md).

## Быстрый старт

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)   # сохраните его: без ключа база не откроется
docker run -d --name gorizon -p 127.0.0.1:8080:8080 \
  -e GORIZON_MASTER_KEY -v gorizon-data:/app/data \
  ghcr.io/nimero/gorizon-router:latest
docker logs gorizon | grep /admin/setup              # одноразовая ссылка для пароля администратора
```

`latest` это последний релиз. `edge` это сборка из ветки `main`, она может меняться.

Дальше в админке на `http://127.0.0.1:8080/admin/`:

1. «Провайдеры и ключи» → «Добавить провайдера», выберите пресет, вставьте ключи по одному в строке.
2. Раскройте «Модели» и нажмите «Синхронизировать с API».
3. «Клиентские ключи» → «Добавить ключ». Ключ показывается один раз.

```sh
curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer sk-grzn-..." -H "Content-Type: application/json" \
  -d '{"model":"gpt-4o-mini","messages":[{"role":"user","content":"ping"}]}'
```

Без Docker: скачайте архив для Linux, macOS или Windows на странице [Releases](https://github.com/nimero/gorizon-router/releases) или запустите из исходников командой `go run ./cmd/gorizon` (Go 1.27).

## Подключение клиентов

| Клиент | Настройка |
|---|---|
| Claude Code | `ANTHROPIC_BASE_URL=http://127.0.0.1:8080`, `ANTHROPIC_AUTH_TOKEN=sk-grzn-...`, `ANTHROPIC_MODEL=<модель или комбо>` |
| OpenAI SDK, Codex, OpenCode | базовый URL `http://127.0.0.1:8080/v1`, ключ `sk-grzn-...` |
| Anthropic SDK | базовый URL `http://127.0.0.1:8080`, ключ `sk-grzn-...` |

Claude Code работает и через OpenAI-совместимых провайдеров. Примеры клиентов и настройки 20 провайдеров, включая локальные: [examples/](examples).

## Интерфейс

| | |
|---|---|
| ![Провайдеры и модели](docs/screenshots/ru-light-providers.png) | ![Комбо](docs/screenshots/ru-dark-combos.png) |
| ![Клиентские ключи](docs/screenshots/ru-light-client-keys.png) | ![Логи](docs/screenshots/ru-dark-logs.png) |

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
| `GORIZON_BREAKER_FAILURES` | `5` | сбоев подряд до отключения провайдера; «Настройки → Failover» перекрывает четыре значения `GORIZON_BREAKER_*` |
| `GORIZON_BREAKER_WINDOW` | `60` | окно подсчёта сбоев, секунды |
| `GORIZON_BREAKER_BASE` | `30` | первая пауза провайдера, секунды; дальше удваивается |
| `GORIZON_BREAKER_MAX` | `600` | потолок паузы, секунды |
| `GORIZON_METRICS_TOKEN` | пусто | Bearer-токен для `/metrics`; без него метрики доступны только с loopback |
| `GORIZON_DIAGNOSTIC_HEADERS` | `true` | заголовки `X-Gorizon-*` в ответах |
| `TZ` | системная | часовой пояс |

## Безопасность

- Ключи провайдеров и адреса прокси зашифрованы `GORIZON_MASTER_KEY`, клиентские ключи хранятся только хешем.
- Вход в админку по паролю с ограничением попыток и необязательным вторым фактором. Если телефон и резервные коды потеряны: `gorizon disable-2fa` (в Docker `docker compose exec gorizon-router gorizon-router disable-2fa`).
- Kill switch не выпускает запрос напрямую мимо назначенного прокси.
- Бюджет ключа при параллельных запросах может быть немного превышен.

Об уязвимостях: [SECURITY.md](SECURITY.md).

## Эксплуатация

<details>
<summary>Docker Compose, теги образов, бэкап</summary>

```sh
export GORIZON_MASTER_KEY=$(openssl rand -hex 32)
export GORIZON_ADMIN_PASSWORD=change-me
docker compose up -d            # готовый образ; сборка из исходников: up -d --build
curl http://127.0.0.1:8080/healthz
```

Данные лежат в volume `gorizon-data` и удаляются только с `docker compose down -v`.

| Тег | Когда появляется |
| --- | --- |
| `latest`, `X.Y.Z`, `X.Y` | стабильный релиз, тег `vX.Y.Z` |
| `edge` | сборка из ветки разработки, ручной запуск CI |
| `sha-<sha>` | каждая публикация, для привязки к коммиту |

Платформы: `linux/amd64` и `linux/arm64`.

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

## Разработка

```sh
go build ./...
go test -race ./...
node scripts/visual-check.mjs   # нужны Node 22+ и Chrome или Edge
node scripts/screenshots.mjs    # переснимает скриншоты README и сайта
```

Устройство кода и соглашения: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Лицензия

[MIT](LICENSE).
