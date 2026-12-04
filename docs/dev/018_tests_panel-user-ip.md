# 018 — Тесты: IP пользователя панели

Дата: 2026-12-03.

## Набор

- Backend: `internal/store` — новый `TestUserLastIPAndSessions`
  (сохранение `last_ip`, выборка активных сессий, исключение истёкшей).
- Backend: полный прогон `go test ./...`.
- Backend: `go build ./...`, `go vet ./...`.
- Frontend: `npm run build`, `npm test`.

## Команды и результат

```text
go test ./internal/store -run 'TestUserLastIPAndSessions|TestCreateAndGetUser' -v
=> 2 passed (1 package), ~0.5 c

go build ./...
=> ok

go vet ./...
=> ok

go test ./...
=> 21 passed (19 packages), ~2 c

cd frontend && npm run build
=> tsc + vite: ok, 2659 modules, ~1 c
   (предупреждение о размере чанка >500 kB — существовавшее)

cd frontend && npm test
=> 1 file, 3 tests passed, ~9.4 c
```

## Итог

- passed: 26 (21 Go + 2 targeted уже входят в 21, 3 frontend)
- failed: 0
- skipped: 0
- ошибок сборки/линтера нет.
