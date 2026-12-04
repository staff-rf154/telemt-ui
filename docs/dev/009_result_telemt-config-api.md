# 009 — Результат: конфигурация через API, плоская таблица, чистка SQLite

## Что сделано

- `internal/httpapi/config.go`:
  - `GET /api/telemt/config` читает значения только из Control API; без API
    возвращает 503 `telemt_unavailable`;
  - `PUT` и импорт применяют изменения только через `ValidateConfig` +
    `PatchConfig`; запись `telemt.toml` удалена;
  - экспорт собирает TOML из ответа `GetConfig` Control API;
  - удалены `readTOMLValues`, `readDBConfigValues`, `writeTOMLPatch`,
    `pickValue`, `saveConfigValues`;
  - добавлено сохранение санитизированной копии в `telemt_config` после
    чтения и после успешного применения; `access.users`, пароли, секреты,
    токены и `auth_header` исключены.
- `internal/store/telemt_config.go`: добавлен `ReplaceConfigValues`, чтобы
  копия конфига заменялась целиком и не содержала устаревших ключей.
- Risk-функционал удалён:
  - `internal/httpapi/risk.go` и маршруты `/api/risk/*`;
  - risk-типы и методы из `internal/store/audit_risk.go`;
  - risk-пороги, события и уведомления из `internal/collector/collector.go`
    (параметр `Notifier` из `collector.New` убран);
  - `risk.detected` из списка событий вебхуков.
- Удалены неиспользуемые `ListIPCountries`, `CountryCount`,
  `SetSecret`/`GetSecret`/`DeleteSecret`, очистка `risk_events` в retention.
- Добавлена миграция `internal/store/migrations/0004_drop_unused.sql`:
  `DROP TABLE IF EXISTS` для `ip_countries`, `ui_webauthn`, `secrets`,
  `risk_events`, `risk_thresholds`.
- `frontend/src/pages/TelemtConfigPage.tsx`: карточки групп заменены одной
  таблицей «Параметр | Значение»; сохранены поиск, фильтр по группе,
  «расширенные», «только изменённые», сброс к default, история, импорт,
  подтверждения перезапуска/опасных изменений.
- `frontend/src/styles.css`: добавлены стили таблицы, адаптив для узких
  экранов.
- Документация: `docs/API.md`, `docs/STORAGE.md`, `docs/dev/readme.md`.

## Изменённые файлы

- `internal/httpapi/config.go`
- `internal/httpapi/server.go`
- `internal/httpapi/risk.go` (удалён)
- `internal/store/audit_risk.go`
- `internal/store/ip_traffic.go`
- `internal/store/settings_secrets.go`
- `internal/store/telemt_config.go`
- `internal/store/store_test.go`
- `internal/store/migrations/0004_drop_unused.sql` (новый)
- `internal/collector/collector.go`
- `internal/collector/collector_test.go`
- `cmd/tgadmin/main.go`
- `frontend/src/pages/TelemtConfigPage.tsx`
- `frontend/src/pages/settings/WebhooksSection.tsx`
- `frontend/src/styles.css`
- `README.md`
- `docs/API.md`
- `docs/STORAGE.md`
- `docs/dev/project.md`
- `docs/dev/readme.md`
- `docs/dev/009_tests_telemt-config-api.md`
- `docs/dev/009_result_telemt-config-api.md`

## Отклонения от плана

- Для точной копии конфига добавлен `Store.ReplaceConfigValues` (в плане не
  было): upsert оставлял бы устаревшие ключи.
- Вместе с risk-событиями удалён неиспользуемый `Notifier` из коллектора,
  поэтому изменена сигнатура `collector.New` и её вызовы.
- Docker-образ не пересобирался и контейнер не пересоздавался; проверка
  выполнена сборкой и тестами.

## Ссылки

- Тесты: `docs/dev/009_tests_telemt-config-api.md`
- Изменения функционала: `docs/dev/readme.md`

## Статус

Выполнено.
