# Журнал изменений функционала

## 2026-11-28 — 001: PR-1 (каркас, хранилище, compose, install.sh)

Было: пустой репозиторий (только ТЗ `docs/dev/project.md`).

Стало:

- Go-модуль `github.com/staff-rf154/telemt-ui`, бинарь `tgadmin`
  (`serve`, `user add|list`, `healthcheck`, `version`).
- `internal/config`: конфигурация из env с дефолтами и валидацией
  (`TGADMIN_*`, `TELEMT_*`).
- `internal/auth`: Argon2id (m=64MiB, t=3, p=2), пароль ≥ 12 символов.
- `internal/store`: SQLite (pure Go, `modernc.org/sqlite`), WAL,
  `busy_timeout=5000`, `synchronous=NORMAL`, `foreign_keys=ON`;
  схема всех таблиц §2.2; embed-миграции с `schema_version`;
  single-writer очередь (high/low, буферы 1024, батчинг low 100/200мс),
  graceful shutdown, Prometheus-метрики `tgadmin_db_*`.
- `internal/web`: HTTP-сервер, `GET /healthz`, `GET /metrics`,
  embed статики, security headers, graceful shutdown.
- `internal/cli`: `user add` (флаги в любом порядке, `--password-stdin`),
  `user list`.
- Frontend-каркас: Vite + React + TypeScript + Gravity UI + TanStack Query +
  React Router, Vitest; сборка в `internal/web/dist` (embed).
- `deploy/docker-compose.yml`: ровно 2 сервиса (`telemt` 3.5.17, `web`),
  read_only, cap_drop, no-new-privileges, non-root, docker.sock для web.
- `deploy/telemt/telemt.toml.example`: базовая конфигурация 3.5.17
  с Control API на `0.0.0.0:9091`, docker-подсетью в whitelist и
  пользователем `default` (telemt не стартует без хотя бы одного
  пользователя; секрет — `TELEMT_DEFAULT_USER_SECRET` из `.env`).
- `install.sh`: интерактивный/неинтерактивный, идемпотентный, генерация
  секретов/`.env`/`telemt.toml`, TLS (none/selfsigned/custom), первый
  администратор, проверка healthz.
- CI (GitHub Actions): go vet, go test -race, frontend build/test,
  docker build, compose config.
- Документация: `README.md`, `docs/STORAGE.md`, `docs/dev/001_*`.

API/поведение: добавлены `GET /healthz`, `GET /metrics`; CLI-команды
`tgadmin user add|list`, `tgadmin healthcheck`.

Схема данных: создана начальная (`0001_init.sql`), см. `docs/STORAGE.md`.

Затронутые файлы: весь каркас репозитория (см. `docs/dev/001_result_project-bootstrap.md`).

## 2026-12-01 — 003: Fake-TLS ссылка и синхронизация env → telemt.toml

Было:

- `tg://proxy`-ссылка содержала только 32-hex секрет клиента:
  `secret=eee27e8e40c6c2327bb163905bcb140a` — без Fake-TLS префикса `ee`
  и без hex-суффикса домена, поэтому ссылка не работала.
- `.env.example` не содержал `TELEMT_TLS_DOMAIN` (был только в реальном `.env`).
- `install.sh` записывал `public_host`/`public_port`/`tls_domain` в
  `telemt.toml` только при первичной генерации или `--force`.

Стало:

- `links.FakeTLSSecret(secret, domain)` собирает `ee` + секрет +
  `hex(tls_domain)`; используется в карточке клиента, ротации, CSV-экспорте
  и предпросмотре ссылки в настройках.
- Домен берётся из живого конфига telemt (`censorship.tls_domain`) с кэшем
  30 с; префикс/суффикс добавляются только при `general.modes.tls = true`.
  Фолбэк — `TELEMT_TLS_DOMAIN` из окружения.
- В `internal/config` добавлено поле `TelemtTLSDomain` (`TELEMT_TLS_DOMAIN`),
  переменная добавлена в `.env.example`.
- `install.sh` при каждом запуске синхронизирует `general.links.public_host`,
  `general.links.public_port`, `censorship.tls_domain` в существующий
  `telemt.toml`, не затрагивая остальные ключи.

API: контракт не менялся; изменилось содержимое поля `link`/`preview`.

Файлы: `internal/links/links.go`, `internal/config/config.go`,
`internal/httpapi/{server,settings,clients}.go`, `.env.example`,
`install.sh`, тесты `internal/links/links_test.go`,
`internal/httpapi/settings_test.go`, `docs/dev/project.md`.

См. `docs/dev/003_task_faketls-link.md`, `003_plan_faketls-link.md`,
`003_tests_faketls-link.md`, `003_result_faketls-link.md`.
