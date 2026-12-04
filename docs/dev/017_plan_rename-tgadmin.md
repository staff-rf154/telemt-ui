# 017 — План: переименовать tgadmin в telemt-ui с совместимостью

## Цель

Единые имена `telemt-ui` во всём проекте без потери данных и без разрыва
существующих установок.

## Шаги

1. Env: в `internal/config/config.go` читать `TELEMT_UI_*` с fallback на
   `TGADMIN_*`; путь БД `telemt-ui.db` с fallback на существующий
   `tgadmin.db`.
2. Бинарь и каталог: `cmd/tgadmin` → `cmd/telemt-ui`, `bin/telemt-ui`,
   Makefile, Dockerfile, CI, usage/CLI.
3. Compose/install/scripts: сервис и контейнер `telemt-ui`, образ
   `telemt-ui/telemt-ui`; миграция ключей `.env` и `--remove-orphans`.
4. Cookie, метрики, префикс бэкапов, заголовок подписи вебхука.
5. Обновить `.env.example`, `deploy/.env`, docs, README, подсказки фронта.
6. Прогнать сборку, тесты, `vet`, проверку compose и тест install.sh.

## Критерии готовности

- В коде/доках нет рабочих имён `tgadmin`, кроме явных legacy-алиасов.
- `TELEMT_UI_*` и `tgadmin.db`-fallback работают.
- Go build/test/vet, frontend build/test, compose и install-тест проходят.
- Результат зафиксирован в `docs/dev/`.
