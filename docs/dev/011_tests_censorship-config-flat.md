# 011 — Тесты: Цензура/маскировка TLS, только параметры и значения

Дата: 2026-12-03

## Команды

```bash
gofmt -w internal/httpapi/config.go internal/httpapi/config_test.go internal/telemtconfig/schema.go
go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md
go vet ./...
go test ./...
go build ./...
cd frontend && npm test -- --run
cd frontend && npm run build
```

## Результаты

- `go vet ./...` — без ошибок.
- `go test ./...` — passed: 20 пакетов, failed: 0.
  - новый тест `TestExpandedMapKeysHidesFullyExpandedContainers`
    (`internal/httpapi/config_test.go`): проверяет, что `censorship`,
    `censorship.tls_fetch`, `general`, `timeouts` скрываются, а
    `censorship.exclusive_mask`, `access.users`, `dc_overrides` остаются.
- `go build ./...` — успешно.
- `npm test -- --run` — 1 файл, 3 теста, passed: 3, failed: 0.
- `npm run build` — успешно (tsc + vite), только предупреждение о размере чанка.

## Проверка данных

Сверка живого конфига telemt (`/v1/config`) с ответом
`GET /api/telemt/config`: значения раздела `censorship` совпадают
(32 ключа + `tls_fetch`), расхождений по значениям нет.

Фильтрация на текущем ответе API скрывает 19 контейнеров:
`access`, `censorship`, `censorship.tls_fetch`, `general`, `general.links`,
`general.modes`, `general.telemetry`, `logging`, `network`, `server`,
`server.api`, `server.conntrack_control`, `timeouts`, `web`, `web.debug`,
`web.limits`, `web.limits.wildcard`, `web.retry_jitter`, `web.timeouts`.

Английская группа «TLS fetch» в сгенерированном справочнике отсутствует;
`censorship.tls_fetch.*` входят в «Цензура/маскировка TLS».
