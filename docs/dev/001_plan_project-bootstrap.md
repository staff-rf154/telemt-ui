# 001 — План: каркас проекта + install.sh + хранилище (PR-1)

## Цель

Готовый к запуску каркас `telemt-ui`: Go-сервис `tgadmin` с SQLite-хранилищем
(single-writer очередь, WAL, метрики), минимальный HTTP `/healthz`,
CLI `user add`, compose на 2 контейнера, идемпотентный `install.sh`, CI и
документация.

## Шаги

1. Зафиксировать задание и план (`docs/dev/001_*`).
2. Установить Go 1.26.x на хост, проверить `go version`.
3. Скаффолд: `go.mod`, `Makefile`, `.gitignore`, `.dockerignore`, `cmd/tgadmin`.
4. `internal/config` — конфигурация из env с дефолтами и валидацией.
5. `internal/auth` — Argon2id (хэш/проверка пароля, мин. 12 символов).
6. `internal/store`:
   - embed-схема всех таблиц §2.2 + `schema_version`;
   - миграции (идемпотентно, автоапгрейд при старте);
   - PRAGMA: WAL, busy_timeout=5000, synchronous=NORMAL, foreign_keys=ON;
   - single-writer очередь: `writeCh` буфер 1024, приоритеты high/low,
     батчинг low (100 записей / 200 мс), дроп с логом и метрикой;
   - пул reader-conn;
   - graceful shutdown (drain очереди с таймаутом);
   - метрики `tgadmin_db_*`.
7. Тесты store (`go test -race`): стресс 1000 параллельных `AppendAudit` +
   чтения, переполнение очереди, graceful shutdown, миграции.
8. `internal/web` — HTTP-сервер, `/healthz`, `/metrics`, embed фронта.
9. Frontend-каркас: Vite + React + TS + Gravity UI, сборка в `internal/web/dist`.
10. `deploy/docker-compose.yml` (telemt + web), `Dockerfile`, `.env.example`,
    шаблон `deploy/telemt/telemt.toml`.
11. `install.sh`: проверка зависимостей, параметры с дефолтами, генерация
    секретов, `.env`, `telemt.toml`, `docker compose up -d --build`,
    первый админ, `/healthz`; идемпотентность, `--non-interactive`, `--force`,
    `--no-start`.
12. CI: `go vet`, `go test -race`, frontend build/test, docker build.
13. `docs/STORAGE.md`, `README.md`, `docs/dev/readme.md`.
14. Прогнать сборку/тесты, зафиксировать `docs/dev/001_tests_*`,
    `docs/dev/001_result_*`.

## Критерии готовности

- `go build ./...`, `go vet ./...`, `go test -race ./...` — зелёные.
- Стресс-тест 1000 параллельных записей + чтения без ошибок и потерь.
- Переполнение очереди: high → 503-ошибка, low → дроп с метрикой.
- Graceful shutdown сливает очередь в пределах таймаута.
- `docker compose config` валиден; ровно 2 сервиса.
- `install.sh --non-interactive` идемпотентен (повтор не перезаписывает
  секреты/`.env` без `--force`).
- `GET /healthz` → `ok`.
- Документация: `docs/STORAGE.md`, README, `docs/dev/*`.
