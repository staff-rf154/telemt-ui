# 018 — План: IP пользователя панели

## Цель

Пользователь панели и администратор видят реальный IP последнего входа и
активных сессий; IP определяется существующим `clientIP()` с учётом
`TELEMT_UI_TRUSTED_PROXIES`.

## Шаги

1. Миграция `0005_ui_users_last_ip.sql`: `ALTER TABLE ui_users ADD COLUMN last_ip TEXT`.
2. Store:
   - `User.LastIP`;
   - `scanUser`, `GetUserByUsername`, `GetUserByID`, `ListUsers` читают `last_ip`;
   - `GetSessionByTokenHash` читает `u.last_ip`;
   - `UpdateUserLastLogin(ctx, id, ip)` пишет `last_login_at` и `last_ip`;
   - `ListUserSessions(ctx, userID)` — активные сессии (`expires_at > now`) с IP.
3. HTTP:
   - при setup и login вызывать `UpdateUserLastLogin(ctx, user.ID, ip)`;
   - `userDTO.LastIP`;
   - `GET /api/auth/sessions` — свои сессии (вход);
   - `GET /api/users/{id}/sessions` — сессии пользователя (admin).
4. Frontend:
   - `User.last_ip`, тип `SessionInfo`;
   - `UsersSection`: колонка «Последний IP», кнопка «Сессии» с диалогом;
   - `ProfilePage`: «Последний IP» и карточка активных сессий.
5. Документация: `docs/API.md`, `docs/dev/readme.md`.
6. Проверки: `go test ./...`, `go vet ./...`, `npm run build`, `npm test`.

## Критерии готовности

- При входе IP сохраняется в `ui_users.last_ip` и сессии;
- администратор видит IP и сессии в «Пользователях»;
- пользователь видит свой IP и свои сессии в «Профиле»;
- при прямом доступе на 8080 отображается реальный IP клиента;
- сборка и тесты проходят.
