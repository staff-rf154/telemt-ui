# 011 — Результат: Цензура/маскировка TLS, только параметры и значения

Статус: выполнено.

## Что сделано

1. `internal/httpapi/config.go`:
   - добавлена функция `expandedMapKeys`, которая определяет map-контейнеры
     с развёрнутыми (нединамическими) дочерними ключами;
   - `handleGetConfig` скрывает такие контейнеры, оставляя дочерние параметры
     отдельными строками «параметр | значение»;
   - динамические map-контейнеры (`censorship.exclusive_mask`, `access.users`,
     `dc_overrides`) сохранены редактируемыми.
2. `internal/telemtconfig/schema.go`:
   - `censorship.tls_fetch` и его дочерние ключи перенесены в группу
     «Цензура/маскировка TLS»;
   - русские подпись и описание контейнера `censorship`.
3. `internal/httpapi/config_test.go` — новый тест фильтрации контейнеров.
4. `docs/TELEMT_CONFIG.md` — перегенерирован.
5. `docs/dev/readme.md` — добавлена запись 011.

## Изменённые файлы

- `internal/httpapi/config.go`
- `internal/httpapi/config_test.go`
- `internal/telemtconfig/schema.go`
- `docs/TELEMT_CONFIG.md`
- `docs/dev/readme.md`
- `docs/dev/011_task_censorship-config-flat.md`
- `docs/dev/011_plan_censorship-config-flat.md`
- `docs/dev/011_tests_censorship-config-flat.md`
- `docs/dev/011_result_censorship-config-flat.md`

## Отклонения от плана

Нет. Значения конфигурации telemt не менялись. Перезапуск/пересборка
работающего контейнера `tgadmin` не выполнялись — изменения в исходниках
вступят в силу после обычной пересборки образа.
