# 001 — Результат: каркас + хранилище (PR-1)

Статус: **выполнено** (PR-1).

## Что сделано

- Go-модуль `github.com/staff-rf154/telemt-ui`, бинарь `tgadmin`
  (`serve`, `user add|list`, `healthcheck`, `version`).
- Конфигурация из env (`internal/config`), Argon2id (`internal/auth`).
- SQLite-хранилище (`internal/store`): полная начальная схема §2.2,
  embed-миграции, WAL/PRAGMA, single-writer очередь с приоритетами и
  батчингом, метрики, graceful shutdown.
- HTTP-сервер (`internal/web`): `/healthz`, `/metrics`, embed фронта,
  security headers, TLS (опционально), graceful shutdown.
- Frontend-каркас: Vite + React + TS + Gravity UI + TanStack Query +
  React Router, Vitest; сборка в `internal/web/dist` (embed).
- Инфраструктура: `Dockerfile` (multi-stage, distroless nonroot),
  `deploy/docker-compose.yml` ровно на 2 контейнера, `.env.example`,
  шаблон `telemt.toml` для 3.5.17.
- `install.sh`: интерактивный/неинтерактивный, идемпотентный, генерация
  секретов/`.env`/`telemt.toml`, TLS (none/selfsigned/custom), создание
  первого администратора, проверка healthz.
- CI (GitHub Actions): go vet, go test -race, frontend build/test,
  docker build, compose config.
- Документация: `README.md`, `docs/STORAGE.md`, `docs/dev/001_*`,
  `docs/dev/readme.md`, `docs/dev/verdikt1.md`, `docs/dev/bug1.md`,
  `docs/dev/bug2.md`.

## Изменённые/созданные файлы

Корень: `go.mod`, `go.sum`, `Makefile`, `Dockerfile`, `.gitignore`,
`.dockerignore`, `.env.example`, `install.sh`, `README.md`,
`.github/workflows/ci.yml`.

`cmd/tgadmin/main.go`.

`internal/config/config.go`, `internal/auth/password.go` (+test),
`internal/store/{store.go,queue.go,metrics.go,store_test.go,queue_test.go}`,
`internal/store/migrations/0001_init.sql`, `internal/web/server.go`,
`internal/cli/user.go`, `internal/version/version.go`.

`frontend/{package.json,package-lock.json,tsconfig.json,vite.config.ts,index.html}`,
`frontend/src/{main.tsx,App.tsx,styles.css,vite-env.d.ts,App.test.tsx,theme/tokens.ts,test/setup.ts}`.

`deploy/docker-compose.yml`, `deploy/telemt/telemt.toml.example`.

`docs/STORAGE.md`, `docs/dev/{001_task,001_plan,001_tests,001_result}_project-bootstrap.md`,
`docs/dev/readme.md`, `docs/dev/verdikt1.md`, `docs/dev/bug1.md`, `docs/dev/bug2.md`.

## Отклонения от плана

- Добавлен CLI `user add|list` и минимальный HTTP `/healthz`/`/metrics`
  в PR-1 (требуются `install.sh` и проверкой готовности).
- В `telemt.toml` генерируется пользователь `default` с секретом
  `TELEMT_DEFAULT_USER_SECRET`: telemt 3.5.17 не стартует без хотя бы
  одного пользователя (см. `bug1.md`). Полное управление пользователями
  telemt — в PR-4.
- `healthcheck` добавлен в бинарь, т.к. distroless-образ не содержит
  curl/wget.
- E2E smoke выполнялся в изолированном compose-проекте
  (`telemt-ui-smoke`, порты 18443/18081), чтобы не затрагивать
  существующие контейнеры хоста.

## Ограничения / что не входит в PR-1

- PR-2..PR-7 (онбординг, ссылки, конфиг telemt, гео, редизайн, витрина)
  не начаты: права выданы на PR-1, дальнейшие этапы — по согласованию.
- `install.sh` рассчитан на Linux-хост с Docker Compose v2.
- GeoIP mmdb не поставляются; при отсутствии файлов — деградация (PR-5).

## Ссылки

- Тесты: `docs/dev/001_tests_project-bootstrap.md`
- Журнал: `docs/dev/readme.md`
- Хранилище: `docs/STORAGE.md`
