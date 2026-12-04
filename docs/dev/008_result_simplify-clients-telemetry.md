# 008 — Результат: упрощение «Клиентов» и удаление «Телеметрии»

## Что сделано

- Удалён раздел «Телеметрия»:
  - убраны пункт меню, маршрут `/telemetry`, страница `TelemetryPage.tsx`;
  - удалены backend-маршруты `/api/telemetry/*` и `internal/httpapi/telemetry.go`;
  - данные в БД (`ip_history`, `traffic_daily`, `traffic_totals`) не удалялись.
- Страница «Клиенты»:
  - убраны KPI «Иностранные», «Новые страны 24ч», «Сборщик» и столбец «Гео»;
  - оставлены KPI «Всего клиентов» и «Трафик» (из расширенного ответа списка);
  - добавлен столбец «Трафик сегодня» (`traffic_today`, `formatBytes`).
- Backend:
  - `Client.TrafficToday` и подзапрос `traffic_daily` за текущий локальный день
    в `clientSelect`;
  - `GET /api/clients` дополнен `clients_total`, `clients_enabled`,
    `traffic_total`; DTO клиента — `traffic_today`;
  - сборщик пишет день в `traffic_daily` по локальному времени сервера.
- Документация: `docs/API.md`, `README.md`, `docs/dev/project.md`.

## Изменённые файлы

- `internal/httpapi/server.go`
- `internal/httpapi/telemetry.go` (удалён)
- `internal/httpapi/clients.go`
- `internal/store/clients.go`
- `internal/collector/collector.go`
- `internal/collector/collector_test.go`
- `frontend/src/App.tsx`
- `frontend/src/App.test.tsx`
- `frontend/src/components/AppLayout.tsx`
- `frontend/src/pages/ClientsPage.tsx`
- `frontend/src/pages/ClientPage.tsx`
- `frontend/src/pages/TelemetryPage.tsx` (удалён)
- `frontend/src/api/types.ts`
- `docs/API.md`, `README.md`, `docs/dev/project.md`
- `docs/dev/008_*`, `docs/dev/readme.md`

## Тесты

`docs/dev/008_tests_simplify-clients-telemetry.md`: `go build`, `go vet`,
`go test ./...` (18 пакетов), `npm run build`, `npm test` (3 passed) — зелёные.

## Отклонения от плана

Нет.

## Развёртывание

Выполнено `docker compose -f deploy/docker-compose.yml up -d --build web`:
образ `telemt-ui/tgadmin:dev` пересобран, контейнер `tgadmin` пересоздан.
Проверено: контейнер `healthy`, `/healthz` ок; отдаваемый
`assets/index-BKbnmjoc.js` не содержит «Телеметрия», «Иностранные»,
«Карта подключений», «Сборщик и геоданные» и содержит «Трафик сегодня».

## Ограничения

- Git-коммиты не выполнялись.
- Исторические записи `traffic_daily`, сделанные до перехода на локальный
  день, остались с UTC-датой; новые записи используют локальный день.

## Статус

Выполнено.
