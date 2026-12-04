# Хранилище (SQLite)

Единственное хранилище состояния — SQLite. Всё, что переживает перезапуск
контейнера `telemt-ui`, лежит в файле БД (`TELEMT_UI_DB_PATH`, по умолчанию
`/var/lib/telemt-ui/telemt-ui.db`). Вне БД находятся только:

- ключи шифрования (`TELEMT_UI_SECRET_KEY`, `TELEMT_UI_TOTP_KEY`) — env;
- mmdb-справочники GeoIP — файлы (кэш разрешений — в БД);
- статика фронтенда — embed в бинарь;
- логи — stdout/stderr.

## Режим работы

- `journal_mode=WAL`, `busy_timeout=5000`, `synchronous=NORMAL`,
  `foreign_keys=ON`.
- Один writer-connection (`MaxOpenConns=1`) и пул reader-connection
  (`ReaderConns`, по умолчанию 8). Чтения не блокируются WAL.
- Все записи сериализуются через одну горутину-воркер.

## Очередь записи

Пакет `internal/store`, интерфейс очереди:

- `writeCh`-эквивалент: два буфера — высокий и низкий приоритет,
  по 1024 записи по умолчанию;
- высокий приоритет (настройки, сессии, лимиты): при переполнении
  возвращается `ErrQueueFull` (API отвечает `503`);
- низкий приоритет (аудит, история IP): батчинг до 100 записей или 200 мс;
  при переполнении запись дропается с логом и метрикой;
- постановка в очередь учитывает `context` и таймаут;
- graceful shutdown: новые записи отклоняются, очередь сливается
  (таймаут `ShutdownTimeout`, по умолчанию 10 с), затем закрываются writer
  и reader.

## Метрики

`GET /metrics` (Prometheus):

| Метрика | Тип | Смысл |
| --- | --- | --- |
| `telemt_ui_db_write_queue_len` | gauge | записей в очереди |
| `telemt_ui_db_write_wait_seconds` | histogram | ожидание записи в очереди |
| `telemt_ui_db_write_errors_total` | counter | ошибки записи |
| `telemt_ui_db_busy_total` | counter | `SQLITE_BUSY`/locked |
| `telemt_ui_db_dropped_total{priority}` | counter | дропнутые записи |

## Схема

Начальная миграция — `internal/store/migrations/0001_init.sql`:

- UI: `ui_users`, `ui_sessions`, `ui_totp`;
- настройки: `settings`, `settings_telemt`, `settings_links`, `settings_privacy`;
- клиенты telemt: `clients`, `client_limits`, `client_trusted`,
  `client_quota_state`;
- история IP и гео: `ip_history`, `ip_geo`;
- трафик: `traffic_daily`, `traffic_totals`;
- аудит: `audit_events`;
- вебхуки: `webhook_queue`, `webhook_log`;
- бэкапы: `backup_schedule`, `backup_status`;
- квоты: `quota_reset_schedule`, `quota_reset_log`;
- конфиг telemt: `telemt_config`, `telemt_config_history`, `config_schema`;
- версия схемы: `schema_version`.

Миграция `0004_drop_unused.sql` удаляет `ip_countries`, `ui_webauthn`,
`secrets`, `risk_events`, `risk_thresholds`. `telemt_config` остаётся
санитизированной копией конфигурации из Control API.

## Миграции

- SQL-файлы встроены через `embed`; имя `NNNN_описание.sql`.
- При старте применяются все миграции с версией больше текущей,
  в одной транзакции каждая; повторный запуск идемпотентен.
- Откат не автоматический: восстановление — замена файла БД при
  остановленном `web`.

## Бэкап и retention (планируется, PR-5/PR-7)

Таблицы `backup_schedule`, `backup_status`, `quota_reset_*` созданы в
начальной схеме; фоновые задачи бэкапа и очистки подключаются в следующих PR.

- Бэкап: `VACUUM INTO` по расписанию (`backup_schedule`), статус —
  `backup_status`.
- Восстановление: остановить `web`, заменить файл БД, запустить `web`.
- Retention: очистка `ip_history`, `audit_events`, `webhook_log`,
  `telemt_config_history` по `TELEMT_UI_RETENTION` (по умолчанию 720h).

## Тесты

```bash
go test -race -count=1 ./...
```

Покрывают: миграции, CRUD пользователей/настроек, стресс 1000 параллельных
`AppendAudit` + чтения, переполнение high/low очередей, graceful shutdown
с доливом очереди.
