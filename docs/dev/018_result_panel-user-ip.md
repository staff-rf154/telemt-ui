# 018 — Результат: IP пользователя панели

Статус: выполнено.

## Что сделано

- Миграция `0005_ui_users_last_ip.sql`: колонка `ui_users.last_ip`.
- Store: `User.LastIP`; `scanUser`, `GetUserByUsername`, `GetUserByID`,
  `ListUsers`, `GetSessionByTokenHash` читают IP; `UpdateUserLastLogin(id, ip)`
  пишет IP и время; `ListUserSessions` отдаёт активные сессии.
- HTTP: IP пишется при setup и login; `userDTO.last_ip`;
  `GET /api/auth/sessions` (вход), `GET /api/users/{id}/sessions` (admin);
  DTO сессии с `current`.
- Frontend: типы `User.last_ip` и `SessionInfo`; в «Пользователях» колонка
  «Последний IP» и диалог «Сессии»; в «Профиле» IP последнего входа и
  карточка «Активные сессии».
- Документация: `docs/API.md`, `CHANGELOG.md`, `docs/dev/readme.md`.

## Изменённые файлы

- `internal/store/migrations/0005_ui_users_last_ip.sql`
- `internal/store/store.go`
- `internal/store/users_sessions.go`
- `internal/store/store_test.go`
- `internal/httpapi/auth.go`
- `internal/httpapi/users.go`
- `internal/httpapi/server.go`
- `frontend/src/api/types.ts`
- `frontend/src/pages/settings/UsersSection.tsx`
- `frontend/src/pages/ProfilePage.tsx`
- `internal/web/dist/*` (пересобрано)
- `docs/API.md`, `CHANGELOG.md`, `docs/dev/readme.md`

## Тесты

См. `docs/dev/018_tests_panel-user-ip.md`: `go test ./...` — 21 passed,
`npm run build` и `npm test` — успешно.

## Отклонения от плана

- Не добавлялись отзыв (revoke) сессий и поддержка `CF-Connecting-IP` —
  вне согласованной области.
- Контейнер панели не перезапускался; для применения нужен rebuild/restart
  (`./install.sh` или `docker compose ... up -d --build --remove-orphans`).
