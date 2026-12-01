# 001 — Тесты: каркас + хранилище (PR-1)

Дата: 2026-11-28 (UTC)

## Команды и результаты

| Команда | Результат |
| --- | --- |
| `go vet ./...` | ok |
| `go test -race -count=1 ./...` | ok, 11 тестов в 2 пакетах с тестами |
| `cd frontend && npm run build` | ok (Vite 8.4, TS 7) |
| `cd frontend && npm test` | ok, 1 файл / 1 тест |
| `docker build -t telemt-ui/tgadmin:test .` | ok |
| `docker compose -f deploy/docker-compose.yml config -q` | ok, ровно 2 сервиса |
| `./install.sh --non-interactive --no-start` (дважды) | ok, секреты не изменились (идемпотентность) |

## Go-тесты (11 passed)

```
--- PASS: TestHashAndVerify
--- PASS: TestShortPasswordRejected
--- PASS: TestMalformedHash
--- PASS: TestHighQueueFull
--- PASS: TestLowQueueDropped
--- PASS: TestCreateAndGetUser
--- PASS: TestSettingRoundTrip
--- PASS: TestStressAppendAuditAndReads
--- PASS: TestGracefulShutdownDrains
--- PASS: TestCloseRejectsWrites
--- PASS: TestMigrationsIdempotent
```

Пакеты:

```
ok  github.com/staff-rf154/telemt-ui/internal/auth   2.6s
ok  github.com/staff-rf154/telemt-ui/internal/store  5.7s
```

Покрыто: Argon2id, миграции (идемпотентность), CRUD пользователей и
настроек, стресс 1000 параллельных `AppendAudit` + чтения, переполнение
high-очереди (`ErrQueueFull`), дроп low-очереди (`ErrDropped` + метрика),
graceful shutdown с доливом очереди, отказ записи после закрытия.

## E2E smoke (docker compose)

Стек поднят с изолированным проектом `telemt-ui-smoke` и портами
`18443/18081`, чтобы не конфликтовать с существующими контейнерами хоста.

- `telemt` (3.5.17) — healthy;
- `tgadmin` — healthy, `GET /healthz` → `ok`;
- `tgadmin healthcheck` внутри контейнера — ok;
- Control API: `GET /v1/health` с `Authorization` → `{"ok":true,...}`;
- `GET /v1/capabilities` → `software_version=3.5.17`.

## Найденные и исправленные ошибки

- `bug1.md` — telemt не стартовал: «No users configured» (исправлено
  генерацией `default`-пользователя в `telemt.toml`).
- `bug2.md` — CLI `user add` не принимал флаги после позиционного
  аргумента (исправлено ручным разбором аргументов).

## Время

- Go vet + race-тесты: ~9 с.
- Frontend build + tests: ~8 с.
- Docker build (с кэшем): ~5 с; первый build — несколько минут.
