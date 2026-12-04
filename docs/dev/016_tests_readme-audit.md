# 016 — Тесты: сверка проекта и переписывание корневого README

## Проверки

- `README.md` не содержит ссылок на `docs/dev` — подтверждено поиском.
- Все файлы, на которые ссылается README, существуют:
  `docs/API.md`, `docs/STORAGE.md`, `docs/CONTAINER_CONTROL.md`,
  `docs/TELEMT_CONFIG.md`, `CHANGELOG.md`, `LICENSE`.
- Команды сверены с `Makefile`: `build`, `test`, `vet`, `dev`,
  `compose-config`.
- Каталоги сверены с `internal/`, `cmd/tgadmin/`, `frontend/`, `deploy/`,
  `hack/`, `scripts/`.
- Имена сверены с `go.mod`, `deploy/docker-compose.yml`, `.env.example`,
  `Dockerfile`, `install.sh`.
- Порт Vite-прокси сверен с `frontend/vite.config.ts`: `5173` → `8080`.
- Генератор справочника принимает путь аргументом
  (`hack/gen-config-docs/main.go`, `os.Args[1]`).

## Запуск автотестов

Изменения только в документации, сборка и тесты не требовались.
