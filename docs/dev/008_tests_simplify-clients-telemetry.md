# 008 — Тесты: упрощение «Клиентов» и удаление «Телеметрии»

## Команды

```bash
gofmt -w internal/httpapi/clients.go internal/httpapi/server.go \
  internal/store/clients.go internal/collector/collector.go
go build ./...
go vet ./...
go test ./...
go test ./internal/collector -run TestRunOnceCountsTotalOctetsDelta -v
cd frontend && npm run build && npm test
```

## Набор тестов

1. `TestRunOnceCountsTotalOctetsDelta` (Go) — после двух циклов сборщика
   проверяет дельту трафика и `Client.TrafficToday` (трафик за текущий
   локальный день из `traffic_daily`).
2. `npm run build` — TypeScript-сборка после удаления страницы/типов
   телеметрии и добавления колонки.
3. `npm test` — существующие тесты App (вход, setup, список клиентов).

## Результат

- `go build ./...` — успешно.
- `go vet ./...` — без ошибок.
- `go test ./...` — 18 пакетов passed, 0 failed.
- `go test ./internal/collector -run TestRunOnceCountsTotalOctetsDelta -v` —
  1 passed.
- `npm run build` — успешно (предупреждение о размере чанка, не ошибка).
- `npm test` — 1 файл, 3 passed, 0 failed, 0 skipped.
- `grep telemetry docs/API.md` — совпадений нет.

## Проверено вручную по коду

- Маршруты `/api/telemetry/*` удалены из `internal/httpapi/server.go`.
- Страница `TelemetryPage.tsx`, маршрут `/telemetry` и пункт меню удалены.
- На «Клиентах» нет KPI «Иностранные», «Новые страны 24ч», «Сборщик»,
  столбца «Гео»; есть «Трафик сегодня».
