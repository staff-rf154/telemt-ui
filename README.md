# telemt-ui

Веб-интерфейс для управления [telemt](https://github.com/telemt/telemt) —
MTProto-прокси для Telegram. Разворачивается в двух контейнерах
(`telemt` + `telemt-ui`), использует SQLite как единственное хранилище, имеет
русский SPA-интерфейс и управляет конфигурацией telemt через Control API.

> Нужен более расширенный функционал? Смотрите отдельный проект
> [McConfig/telemt-admin](https://github.com/McConfig/telemt-admin).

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
  для роли viewer, резервные копии, сброс квот, пользователи панели.
- **Аудит:** фильтры по действию, автору, объекту и периоду, экспорт CSV.
- **Профиль:** смена пароля, 2FA (TOTP + резервные коды), темы оформления.
- **Онбординг:** проверка Control API при первом входе и сохранение токена
  в зашифрованном виде.
- **Роли:** `admin` и `viewer`; наблюдатель видит данные, но не меняет их.

## Быстрый старт

Требования: Docker + Docker Compose v2, `openssl`.

```bash
./install.sh
```

Скрипт:

1. проверяет зависимости;
2. спрашивает минимальные параметры (внешний адрес UI, адрес для ссылок,
   адрес Control API, разрешённые сети, TLS);
3. генерирует секреты и файлы `deploy/.env`, `deploy/telemt/telemt.toml`;
4. поднимает два контейнера (`telemt` и `telemt-ui`);
5. создаёт первого администратора UI и сохраняет пароль в `deploy/.env`
   (`TELEMT_UI_ADMIN_PASSWORD`);
6. проверяет `GET /healthz`.

Неинтерактивный режим:

```bash
TELEMT_UI_BASE_URL=https://proxy.example.com \
TELEMT_PUBLIC_HOST=proxy.example.com \
TELEMT_UI_ADMIN_PASSWORD='change-me-please' \
./install.sh --non-interactive
```

Поддерживаемые переменные неинтерактивного режима: `TELEMT_UI_BASE_URL`,
`TELEMT_PUBLIC_HOST`, `TELEMT_PUBLIC_PORT`, `TELEMT_API_URL`,
`TELEMT_UI_ALLOWED_CIDRS`, `TELEMT_UI_TLS_MODE`, `TELEMT_UI_TLS_CERT_SRC`,
`TELEMT_UI_TLS_KEY_SRC`, `TELEMT_UI_ADMIN_PASSWORD`.

Повторный запуск идемпотентен: секреты и `telemt.toml` не перезаписываются
без `--force`. Флаг `--no-start` готовит файлы без запуска контейнеров.

При обновлении со старой версии, где контейнер панели назывался `tgadmin`,
`install.sh` переименовывает ключи `TGADMIN_*` в `deploy/.env` и удаляет
устаревший контейнер через `--remove-orphans`. При ручном запуске используйте
`docker compose -f deploy/docker-compose.yml up -d --build --remove-orphans`.

## Имена и обозначения

- проект и образ панели — `telemt-ui`;
- исполняемый файл и контейнер панели — `telemt-ui`;
- сервис панели в `deploy/docker-compose.yml` — `telemt-ui`
  (`container_name: telemt-ui`);
- префикс переменных окружения панели — `TELEMT_UI_`;
- база данных по умолчанию — `telemt-ui.db`;
- cookie сессии — `telemt_ui_session`.

Старые имена `tgadmin`, `TGADMIN_*` и `tgadmin.db` поддерживаются как
алиасы для совместимости: `config.Load` читает `TGADMIN_*`, если новая
переменная не задана, а `telemt-ui.db` подхватывает существующий
`tgadmin.db`. `install.sh` переименовывает ключи `TGADMIN_*` в
`deploy/.env` при запуске.

## Разработка

```bash
make build          # фронтенд + бинарь bin/telemt-ui
make test           # go test -race + тесты фронтенда
make vet
make dev            # go run ./cmd/telemt-ui serve
make compose-config # проверка deploy/docker-compose.yml
go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md  # перегенерация справочника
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
internal/webhook/     доставка вебхуков (API, в UI раздел скрыт)
internal/cli/         CLI пользователей
internal/version/     версия сборки
frontend/             Vite + React + TypeScript + Gravity UI
deploy/               docker-compose.yml, telemt.toml.example
hack/                 генератор справочника конфигурации
scripts/              вспомогательные скрипты (restore.sh и др.)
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

- Пароли — Argon2id, минимум 12 символов.
- Секреты — AES-GCM (ключи из env), не логируются.
- `telemt-ui` (панель): non-root, `read_only`, `cap_drop: ALL`, `no-new-privileges`,
  tmpfs для `/tmp`; доступ к `docker.sock` только для управления контейнером
  telemt (см. [docs/CONTAINER_CONTROL.md](docs/CONTAINER_CONTROL.md)).
- CSRF-заголовок `X-CSRF-Token` и проверка `Origin` для небезопасных методов.
- Доступ к UI ограничивается `TELEMT_UI_ALLOWED_CIDRS`; доверенные прокси
  задаются через `TELEMT_UI_TRUSTED_PROXIES`.
- 2FA (TOTP + резервные коды), аудит действий.

## Похожий проект с более расширенным функционалом

Если возможностей этой панели недостаточно, есть отдельный проект
**[McConfig/telemt-admin](https://github.com/McConfig/telemt-admin)** —
«Web UI for managing telemt MTProto proxy users». В нём шире набор функций:
хранение в Valkey, сервисные аккаунты и API-токены, passkeys (WebAuthn),
отчёт по рискам, GeoIP-аналитика, вебхуки, импорт/экспорт конфигурации,
диагностика и демо-стенд.

## Лицензия

[MIT](LICENSE).
