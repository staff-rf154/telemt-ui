# telemt-ui

Веб-интерфейс для управления [telemt](https://github.com/telemt/telemt) —
MTProto-прокси для Telegram. Панель работает в двух контейнерах
(`telemt` + `telemt-ui`), хранит данные в SQLite и управляет конфигурацией
telemt через Control API.

## Быстрый старт

**Требования:** Linux-сервер, Docker Engine с Docker Compose v2, `openssl`,
`curl`.

```bash
git clone https://github.com/staff-rf154/telemt-ui.git
cd telemt-ui
./install.sh
```

Установщик последовательно:

1. проверяет зависимости;
2. запрашивает внешний адрес панели, порты публикации и контейнера, публичный
   хост и порт для ссылок `tg://`, адрес Control API и разрешённые сети;
   готовый TLS-сертификат ищет в `./ssl` (`fullchain.pem`+`privkey.pem`,
   `cert.pem`+`privkey.pem` или `cert.pem`+`key.pem`) и копирует его
   в `deploy/data/tls/custom-*.pem`, а при отсутствии пары генерирует
   самоподписанный в `deploy/data/tls/`; режим можно явно задать
   `TELEMT_UI_TLS_MODE=selfsigned|custom` (`custom` без пары — ошибка);
   панель всегда работает только по HTTPS;
3. генерирует секреты и создаёт `deploy/.env` и `deploy/telemt/telemt.toml`;
4. запускает контейнеры `telemt` и `telemt-ui`;
5. создаёт администратора и сохраняет пароль в `deploy/.env`
   (`TELEMT_UI_ADMIN_PASSWORD`);
6. дожидается ответа `GET /healthz`.

Откройте адрес панели (по умолчанию `https://<сервер>:8080`) и войдите под
учётной записью `admin` с сохранённым паролем.

Неинтерактивная установка:

```bash
TELEMT_UI_BASE_URL=https://proxy.example.com \
TELEMT_PUBLIC_HOST=proxy.example.com \
TELEMT_UI_ADMIN_PASSWORD='change-me-please' \
./install.sh --non-interactive
```

Поддерживаемые переменные: `TELEMT_UI_PORT` (порт публикации на хосте),
`TELEMT_UI_CONTAINER_PORT` (порт приложения внутри контейнера),
`TELEMT_UI_BASE_URL`, `TELEMT_PUBLIC_HOST`,
`TELEMT_PUBLIC_PORT`, `TELEMT_API_URL`, `TELEMT_UI_ALLOWED_CIDRS`,
`TELEMT_UI_TLS_MODE`, `TELEMT_UI_TLS_CERT_SRC`, `TELEMT_UI_TLS_KEY_SRC`,
`TELEMT_UI_TLS_DIR` (внутри `/var/lib/telemt-ui`, по умолчанию
`/var/lib/telemt-ui/tls`), `TELEMT_UI_ADMIN_PASSWORD`.
Переданные снаружи переменные окружения важнее значений из существующего
`deploy/.env`; при перезаписи `.env` поддерживаемые переменные сохраняются.

Флаги установщика:

- `--non-interactive` — без вопросов, значения из env и значений по умолчанию;
- `--no-start` — подготовить файлы, но не запускать контейнеры;
- `--force` — перегенерировать `telemt.toml` и selfsigned-сертификат
  (секреты и рабочие ключи сохраняются);
- `--help` — справка.

Повторный запуск не перегенерирует `telemt.toml` из шаблона без `--force`,
но обновляет в нём `public_host`, `public_port` и `tls_domain` под текущие
ответы/env. Рабочие ключи (`server.api.auth_header` и `[access.users].default`)
берутся из существующего `telemt.toml`, а
`TELEMT_UI_SECRET_KEY`/`TELEMT_UI_TOTP_KEY` не перегенерируются, чтобы не
сломать сессии, 2FA и доступ к Control API.

Ручной запуск и обновление контейнеров:

```bash
docker compose -f deploy/docker-compose.yml up -d --build
```

## Возможности

- **Клиенты:** список с KPI, поиском, фильтрами, сортировкой, пагинацией,
  массовыми действиями и экспортом CSV; столбец «Трафик сегодня» (с 00:00
  по локальному времени сервера).
- **Карточка клиента:** обзор, устройства и IP, лимиты, аудит, ссылка
  `tg://proxy`, QR-код, секрет и его перевыпуск, история трафика.
- **Конфигурация telemt:** плоская таблица «Параметр | Значение», поиск,
  фильтр по группе, расширенные поля, сброс к default, diff, валидация,
  применение с подтверждением перезапуска и опасных изменений,
  импорт/экспорт TOML через Control API, история и откат.
- **Настройки:** подключение к Control API, публичные ссылки, приватность
  для роли viewer, резервные копии, сброс квот, сертификат панели
  (просмотр, режим, загрузка своего cert/key), пользователи панели.
- **Пользователи панели:** роли `admin` и `viewer`, IP последнего входа,
  активные сессии с IP и устройством.
- **Аудит:** фильтры по действию, автору, объекту и периоду, экспорт CSV.
- **Профиль:** смена пароля, 2FA (TOTP + резервные коды), темы оформления.
- **Онбординг:** проверка Control API при первом входе и сохранение токена
  в зашифрованном виде.

## Разработка

```bash
make build          # фронтенд + бинарь bin/telemt-ui
make test           # go test -race + тесты фронтенда
make vet
make dev            # go run ./cmd/telemt-ui serve
make compose-config # проверка deploy/docker-compose.yml
go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md  # справочник telemt.toml
```

Локальный запуск:

```bash
TELEMT_UI_DB_PATH=./data/telemt-ui.db go run ./cmd/telemt-ui serve
cd frontend && npm run dev   # Vite на :5173, прокси на :8080
```

## Структура

```text
cmd/telemt-ui/        точка входа (serve, user, healthcheck)
internal/config/      конфигурация из env
internal/auth/        Argon2id, сессии, TOTP
internal/store/       SQLite: схема, миграции, очередь записи, метрики
internal/httpapi/     REST API
internal/web/         HTTP-сервер, /healthz, /metrics, embed фронтенда
internal/collector/   сбор трафика и IP через Control API
internal/geo/         GeoIP-обогащение
internal/container/   управление контейнером telemt
internal/links/       формирование ссылок tg://
internal/telemtclient/ клиент Control API telemt
internal/telemtconfig/ схема и валидация telemt.toml
internal/maintenance/ фоновые задачи и retention
internal/metrics/     Prometheus-метрики
internal/secretbox/   AES-GCM для секретов
internal/webhook/     доставка вебхуков
internal/cli/         CLI пользователей
internal/version/     версия сборки
frontend/             Vite + React + TypeScript + Gravity UI
deploy/               docker-compose.yml, telemt.toml.example
hack/                 генератор справочника конфигурации
scripts/              вспомогательные скрипты
docs/                 API, хранилище, контейнер, справочник telemt.toml
install.sh            установщик
```

## Документация

- [docs/API.md](docs/API.md) — REST API, аутентификация, CSRF, DTO.
- [docs/STORAGE.md](docs/STORAGE.md) — схема БД, очередь записи, бэкап.
- [docs/CONTAINER_CONTROL.md](docs/CONTAINER_CONTROL.md) — управление
  контейнером telemt и безопасность `docker.sock`.
- [docs/TELEMT_CONFIG.md](docs/TELEMT_CONFIG.md) — справочник параметров
  `telemt.toml` (генерируется из схемы).
- [CHANGELOG.md](CHANGELOG.md) — история версий.

## Безопасность

- Пароли — Argon2id, минимум 5 символов.
- Секреты — AES-GCM (ключи из env), не логируются.
- `telemt-ui` (панель): non-root, `read_only`, `cap_drop: ALL`,
  `no-new-privileges`, tmpfs для `/tmp`; доступ к `docker.sock` только для
  управления контейнером telemt
  (см. [docs/CONTAINER_CONTROL.md](docs/CONTAINER_CONTROL.md)).
- CSRF-заголовок `X-CSRF-Token` и проверка `Origin` для небезопасных методов.
- Доступ к UI ограничивается `TELEMT_UI_ALLOWED_CIDRS`; доверенные прокси
  задаются через `TELEMT_UI_TRUSTED_PROXIES`.
- 2FA (TOTP + резервные коды), аудит действий.

## Расширенный функционал

Если возможностей этой панели недостаточно, есть отдельный проект
**[McConfig/telemt-admin](https://github.com/McConfig/telemt-admin)** — Web UI
для управления пользователями telemt MTProto с более широким набором функций:
хранение в Valkey, сервисные аккаунты и API-токены, passkeys (WebAuthn),
отчёт по рискам, GeoIP-аналитика, вебхуки, импорт/экспорт конфигурации,
диагностика и демо-стенд.

## Лицензия

[MIT](LICENSE).
