# telemt-ui

Веб-интерфейс для управления [telemt](https://github.com/telemt/telemt)
MTProto-прокси: ровно два контейнера (`telemt` + `web`), SQLite как
единственное хранилище, русский UI, управление конфигурацией telemt.

> Текущий статус: PR-1…PR-7 — каркас, хранилище, онбординг telemt, ссылки,
> конфигурация telemt, гео, русский SPA-интерфейс, документация и тесты.
> История заданий — в `docs/dev/`.
> Версия [с расширенным функционалом](https://github.com/McConfig/telemt-admin) с расширенным функционалом 

## Быстрый старт

Требования: Docker + Docker Compose v2, openssl.

```bash
./install.sh
```

Скрипт:

1. проверяет зависимости;
2. спрашивает минимальные параметры (внешний адрес UI, адрес для ссылок,
   адрес Control API, разрешённые сети, TLS);
3. генерирует секреты и `deploy/.env`, `deploy/telemt/telemt.toml`;
4. поднимает 2 контейнера (`telemt`, `web`);
5. создаёт первого администратора UI;
6. проверяет `GET /healthz`.

Неинтерактивный режим:

```bash
TGADMIN_BASE_URL=https://proxy.example.com \
TELEMT_PUBLIC_HOST=proxy.example.com \
TGADMIN_ADMIN_PASSWORD='change-me-please' \
./install.sh --non-interactive
```

Повторный запуск идемпотентен: секреты и `telemt.toml` не перезаписываются
без `--force`. `--no-start` готовит файлы без запуска контейнеров.

## Возможности

- **Клиенты:** список с KPI, поиском, фильтрами, сортировкой, пагинацией,
  массовыми действиями и экспортом CSV; карточка с обзором, устройствами,
  лимитами, аудитом, ссылкой, QR-кодом, секретом и перевыпуском.
- **Телеметрия:** сводка, распределение по странам, динамика трафика,
  схематичная карта подключений, статус сборщика и геобазы.
- **Конфигурация telemt:** все параметры схемы с русскими группами и
  описаниями, поиск, расширенные поля, сброс к default, diff, валидация,
  применение с подтверждением перезапуска/опасных изменений, импорт/экспорт
  TOML, история и откат.
- **Настройки:** подключение к Control API, публичные ссылки, приватность
  viewer, резервные копии, сброс квот, вебхуки, пользователи UI.
- **Аудит и риски:** фильтры по действию/автору/объекту/периоду, экспорт CSV,
  пороги риска и события.
- **Профиль:** смена пароля, 2FA (TOTP + резервные коды), темы оформления.

## Разработка

```bash
make build          # фронтенд + бинарь bin/tgadmin
make test           # go test -race + frontend tests
make vet
make dev            # go run ./cmd/tgadmin serve
make compose-config # проверка deploy/docker-compose.yml
go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md  # перегенерация справочника
```

Локально:

```bash
TGADMIN_DB_PATH=./data/tgadmin.db go run ./cmd/tgadmin serve
cd frontend && npm run dev   # Vite на :5173, прокси на :8080
```

## Структура

```
cmd/tgadmin/          точка входа (serve, user, healthcheck)
internal/config/      конфигурация из env
internal/auth/        Argon2id
internal/store/       SQLite: схема, миграции, очередь записи, метрики
internal/web/         HTTP-сервер, /healthz, /metrics, embed фронта
internal/cli/         CLI пользователей
frontend/             Vite + React + TypeScript + Gravity UI
deploy/               docker-compose.yml, telemt.toml.example
docs/                 STORAGE.md, dev/ (история заданий)
install.sh            установщик
```

## Документация

- [docs/API.md](docs/API.md) — REST API, аутентификация, CSRF, DTO.
- [docs/STORAGE.md](docs/STORAGE.md) — схема БД, очередь записи, бэкап.
- [docs/CONTAINER_CONTROL.md](docs/CONTAINER_CONTROL.md) — управление контейнером
  telemt и безопасность `docker.sock`.
- [docs/TELEMT_CONFIG.md](docs/TELEMT_CONFIG.md) — справочник параметров
  `telemt.toml` (генерируется из схемы).
- [CHANGELOG.md](CHANGELOG.md) — история версий.
- [docs/dev/project.md](docs/dev/project.md) — полное ТЗ.
- [docs/dev/readme.md](docs/dev/readme.md) — журнал изменений функционала.

## Безопасность

- Пароли — Argon2id, минимум 12 символов.
- Секреты — AES-GCM (ключи из env), не логируются.
- `web`: non-root, `read_only`, `cap_drop: ALL`, `no-new-privileges`,
  tmpfs для `/tmp`; доступ к `docker.sock` только для управления контейнером
  telemt (см. [docs/CONTAINER_CONTROL.md](docs/CONTAINER_CONTROL.md)).
- Доступ к UI ограничивается `TGADMIN_ALLOWED_CIDRS`.
