# 001 — Каркас проекта + install.sh + хранилище (PR-1)

## Исходная формулировка

> приступи к выполнению @docs/dev/project.md выполни анализ если есть какие то вопросы предложениие то задай сразу и запроси все права

## Сжатая формулировка

Реализовать PR-1 из `docs/dev/project.md`:

1. Структура репозитория (Go-бэкенд `tgadmin`, фронтенд, deploy, docs).
2. `internal/store`: SQLite (единственное хранилище), схема всех таблиц, миграции,
   WAL, single-writer очередь с приоритетами и батчингом, метрики, graceful shutdown.
3. `deploy/docker-compose.yml` ровно на 2 контейнера (`telemt` + `web`).
4. `install.sh`: интерактивный/неинтерактивный, идемпотентный, генерация секретов,
   `.env`, `telemt.toml`, первый администратор, проверка `/healthz`.
5. CI (GitHub Actions), `docs/STORAGE.md`, `docs/dev/*`.

## Принятые решения (согласованы с пользователем)

- Объём: все PR-1..PR-7 подряд; на PR-1 выданы полные права.
- Go: установить 1.26.x на хост.
- Покрытие конфига: все ключи telemt 3.5.17 (для PR-4).
- SQLite: `modernc.org/sqlite` (pure Go, без cgo).
- Frontend: Vite + React + TS + Gravity UI + TanStack Query + React Router;
  Vitest + Playwright + Storybook.
- Модуль: `github.com/staff-rf154/telemt-ui`, бинарь `tgadmin`.

## Границы PR-1

Входит: каркас, БД/очередь/метрики, compose, install.sh, CI, STORAGE.md,
минимальный HTTP `/healthz`, CLI `user add` (нужен install.sh).

Не входит (PR-2+): онбординг telemt, ссылки, полная схема конфига и UI,
гео, редизайн, Storybook/скриншоты.

## Ссылки

- План: `docs/dev/001_plan_project-bootstrap.md`
- Тесты: `docs/dev/001_tests_project-bootstrap.md`
- Результат: `docs/dev/001_result_project-bootstrap.md`
