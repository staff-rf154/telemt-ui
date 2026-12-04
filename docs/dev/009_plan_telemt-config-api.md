# 009 — План: конфигурация через API, плоская таблица, чистка SQLite

## Цель

Сделать «Конфигурацию» плоской таблицей «Параметр | Значение», перевести
чтение/запись/импорт/экспорт конфигурации на Control API и удалить
неиспользуемые таблицы SQLite вместе с остатками risk-функционала.

## Шаги

1. Backend, конфигурация (`internal/httpapi/config.go`):
   - `GET /api/telemt/config` берёт значения только из Control API; без API —
     503 `telemt_unavailable`;
   - `PUT /api/telemt/config` и импорт применяют изменения только через
     Control API; запись в `telemt.toml` удаляется;
   - `GET /api/telemt/config/export` формирует TOML из живого конфига API;
   - после чтения и успешного применения сохранять копию конфига в
     `telemt_config` (без секретов и токенов);
   - удалить чтение TOML/БД как источников значений.
2. Backend, риски и таблицы:
   - удалить маршруты `/api/risk/*` и `internal/httpapi/risk.go`;
   - удалить risk-методы из `internal/store/audit_risk.go`;
   - убрать пороги, события и уведомления рисков из коллектора;
   - добавить миграцию `0004_drop_unused.sql`: `DROP TABLE IF EXISTS`
     для `ip_countries`, `ui_webauthn`, `secrets`, `risk_events`,
     `risk_thresholds`;
   - убрать `ListIPCountries` и неиспользуемые методы `secrets`.
3. Frontend (`TelemtConfigPage.tsx`, `styles.css`):
   - заменить карточки групп на одну таблицу «Параметр | Значение»;
   - сохранить поиск, фильтр по группе, «расширенные», «только изменённые»,
     сброс к значению по умолчанию, историю и подтверждения;
   - убрать `risk.detected` из списка событий вебхуков.
4. Документация: `docs/API.md`, `docs/STORAGE.md`, `docs/dev/readme.md`.
5. Тесты: `go build ./...`, `go vet ./...`, `go test ./...` (включая тест
   отсутствия удалённых таблиц), `npm run build`, `npm test`.
6. Зафиксировать `009_tests_*` и `009_result_*`.

## Критерии готовности

- Страница «Конфигурация» — плоская таблица «Параметр | Значение».
- Конфиг читается, применяется и экспортируется только через Control API.
- `telemt.toml` приложением не читается и не пишется.
- Таблиц `ip_countries`, `ui_webauthn`, `secrets`, `risk_events`,
  `risk_thresholds` нет в новой БД.
- `telemt_config` содержит копию конфига без секретов.
- Сборка и тесты зелёные; изменения зафиксированы в `docs/dev/`.
