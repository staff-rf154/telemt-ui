# bug1 — telemt не стартовал: «No users configured»

## Симптом

При первом E2E-запуске контейнер `telemt` (3.5.17) уходил в рестарт-луп:

```
[telemt] Invalid config: Config error: No users configured
```

## Причина

Сгенерированный `deploy/telemt/telemt.toml` содержал пустую секцию
`[access.users]`. Валидатор telemt (`src/config/load.rs`) требует хотя бы
одного пользователя.

## Исправление

- В шаблон `deploy/telemt/telemt.toml.example` добавлен пользователь
  `default` с плейсхолдером секрета.
- `install.sh` генерирует `TELEMT_DEFAULT_USER_SECRET` (`openssl rand -hex 16`),
  сохраняет в `deploy/.env` (идемпотентно) и подставляет в `telemt.toml`.
- Полное управление пользователями telemt — PR-4; текущий `default`
  будет импортирован из файла.

## Проверено

- `telemt` 3.5.17 в compose: healthy;
- `GET /v1/health` и `/v1/capabilities` с токеном — ok;
- `tgadmin` `/healthz` — ok.

См. `docs/dev/001_tests_project-bootstrap.md`.
