# 017 — Результат: переименовать tgadmin в telemt-ui

Статус: выполнено.

## Что сделано

1. Env (`internal/config/config.go`): новые `TELEMT_UI_*` с fallback на
   `TGADMIN_*`; путь БД по умолчанию `./data/telemt-ui.db`, при отсутствии
   файла используется существующий `tgadmin.db`.
2. Бинарь и каталог: `cmd/tgadmin` → `cmd/telemt-ui`, `bin/telemt-ui`,
   обновлены `Makefile`, `Dockerfile`, CI, usage и CLI.
3. Compose: сервис и контейнер `telemt-ui`, образ
   `telemt-ui/telemt-ui`; `install.sh` мигрирует ключи `.env`, читает
   старые env через fallback, запускает `--remove-orphans`.
4. Cookie `telemt_ui_session`; метрики `telemt_ui_*`; бэкапы
   `telemt-ui-<ts>.db` (очистка учитывает `tgadmin-`); подпись вебхука
   `X-Telemt-Ui-Signature` с дублем `X-Tgadmin-Signature`.
5. Обновлены `.env.example`, `deploy/.env`, `docs/API.md`,
   `docs/STORAGE.md`, `docs/CONTAINER_CONTROL.md`, `README.md`, подсказки
   фронтенда, `.gitignore`.

## Изменённые файлы

- `internal/config/config.go`
- `internal/httpapi/{middleware,server,backups}.go`
- `internal/maintenance/maintenance.go`
- `internal/metrics/metrics.go`, `internal/store/metrics.go`
- `internal/webhook/webhook.go`
- `internal/cli/user.go`
- `cmd/tgadmin/main.go` → `cmd/telemt-ui/main.go`
- `Makefile`, `Dockerfile`, `.github/workflows/ci.yml`, `.gitignore`
- `deploy/docker-compose.yml`, `deploy/.env`, `.env.example`
- `install.sh`, `scripts/test-install-admin-password.sh`
- `frontend/src/pages/{LoginPage,OnboardingPage}.tsx`,
  `frontend/src/pages/settings/WebhooksSection.tsx`
- `docs/API.md`, `docs/STORAGE.md`, `docs/CONTAINER_CONTROL.md`, `README.md`
- `docs/dev/017_*`, `docs/dev/readme.md`

## Отклонения от плана

Нет. Перезапуск рабочего контейнера не выполнялся.

## Проверка

См. `docs/dev/017_tests_rename-tgadmin.md`: go build/vet/test, frontend
build/test, compose config, install-тест — успешно.
