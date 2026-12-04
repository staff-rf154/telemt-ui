# 004 — Тесты

## Команды

```bash
gofmt -w internal/collector/collector.go internal/collector/collector_test.go internal/store/ip_traffic.go
go test ./...
go test -race ./...
go vet ./...
cd frontend && npm ci --no-audit --no-fund
cd frontend && npm run build
cd frontend && npm test -- --run
```

## Набор тестов

- `internal/collector/collector_test.go`:
  - `TestStatusReflectsStartedLoop` — `Running` включается после `Start`
    и выключается после отмены контекста.
  - `TestRunOnceCountsTotalOctetsDelta` — первый сбор только запоминает
    `total_octets`, второй сбор добавляет в трафик дельту `50`.
- Существующие Go-тесты пакетов `auth`, `httpapi`, `links`, `store`.
- Frontend: `App.test.tsx` (3 теста) и production build.

## Результат

- `go test ./...` — 18 passed, 0 failed, 0 skipped (19 packages).
- `go test -race ./...` — 18 passed, 0 failed, 0 skipped (19 packages).
- `go vet ./...` — без замечаний.
- `npm run build` — успешно; только предупреждение Vite о размере chunk > 500 kB.
- `npm test -- --run` — 1 файл, 3 passed, 0 failed.

## Ошибки

Ошибок и пропусков нет.
