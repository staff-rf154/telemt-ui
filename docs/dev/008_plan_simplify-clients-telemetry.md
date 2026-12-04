# 008 — План: упрощение «Клиентов» и удаление «Телеметрии»

## Цель

Убрать раздел «Телеметрия» (UI + API), убрать гео/сборщик с «Клиентов»
и добавить в таблицу клиентов трафик за текущие сутки с 00:00 по локальному
времени сервера.

## Шаги

1. Backend:
   - убрать маршруты `/api/telemetry/*` из `internal/httpapi/server.go`;
   - удалить `internal/httpapi/telemetry.go`;
   - в `internal/store/clients.go` добавить `Client.TrafficToday` и подзапрос
     суммы `traffic_daily` за текущий локальный день в `clientSelect`;
   - в `internal/httpapi/clients.go` отдавать `traffic_today` в DTO, а в
     списке — глобальные `clients_total`, `clients_enabled`, `traffic_total`
     (вместо удалённой сводки телеметрии);
   - в `internal/collector/collector.go` писать день в `traffic_daily`
     по локальному времени сервера.
2. Frontend:
   - удалить `TelemetryPage.tsx`, маршрут и пункт меню;
   - `ClientsPage`: убрать `summaryQuery`, KPI «Иностранные»,
     «Новые страны 24ч», «Сборщик», столбец «Гео»; «Всего клиентов» и
     «Трафик» брать из ответа списка клиентов;
   - добавить столбец «Трафик сегодня» (`formatBytes(client.traffic_today)`);
   - `ClientPage`: убрать инвалидацию `telemetry-summary`;
   - `api/types.ts`: добавить поля, удалить неиспользуемые типы телеметрии.
3. Тесты: Go-тест на локальный день и `traffic_today`, `go test ./...`,
   `go vet ./...`, `npm run build`, `npm test`.
4. Зафиксировать `008_tests_*`, `008_result_*`, обновить `docs/dev/readme.md`.

## Критерии готовности

- `/telemetry` и `/api/telemetry/*` отсутствуют.
- На «Клиентах» нет плиток «Иностранные», «Новые страны 24ч», «Сборщик»
  и колонки «Гео».
- В таблице есть «Трафик сегодня», считается с 00:00 локального времени.
- Сборка и тесты зелёные; изменения зафиксированы в `docs/dev/`.
