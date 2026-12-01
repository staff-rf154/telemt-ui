# 003 — Результат: Fake-TLS ссылка + env → telemt.toml

## Статус

Выполнено.

## Что сделано

1. **Ссылка Fake-TLS.** Добавлена `links.FakeTLSSecret(secret, domain)`:
   `ee` + 32-hex секрет + `hex(tls_domain)`. Применяется в карточке клиента,
   ротации секрета, CSV-экспорте и предпросмотре ссылки в настройках.
2. **Источник домена.** `Server.fakeTLSSettings` берёт `censorship.tls_domain`
   и `general.modes.tls` из живого конфига telemt с кэшем 30 с; фолбэк —
   `TELEMT_TLS_DOMAIN`. Префикс/суффикс добавляются только при включённом
   Fake-TLS.
3. **Конфиг.** Добавлено поле `Config.TelemtTLSDomain` из `TELEMT_TLS_DOMAIN`;
   переменная добавлена в `.env.example`.
4. **install.sh.** При каждом запуске синхронизирует
   `general.links.public_host`, `general.links.public_port`,
   `censorship.tls_domain` в существующий `telemt.toml` (awk по секциям,
   остальные ключи не меняются).
5. **Документация.** Обновлены `docs/dev/project.md` (§1.1, §1.3, §4) и
   `docs/dev/readme.md`.

## Изменённые файлы

- `internal/links/links.go`, `internal/links/links_test.go`
- `internal/config/config.go`
- `internal/httpapi/server.go`, `settings.go`, `clients.go`,
  `internal/httpapi/settings_test.go`
- `.env.example`, `install.sh`
- `docs/dev/project.md`, `docs/dev/readme.md`

## Тесты

`docs/dev/003_tests_faketls-link.md`: `go build`, `go vet`,
`go test -race ./...` — 16 passed, 0 failed; `bash -n install.sh` — ок.

## Отклонения от плана

- Синхронизация env → toml выполняется при каждом запуске `install.sh` и
  перезаписывает указанные три ключа значениями из `.env` (по решению
  пользователя). В текущем `deploy/.env` `TELEMT_TLS_DOMAIN=digital.sber.ru`,
  а в `telemt.toml` — `staff-rf.ru`: следующий запуск `install.sh` приведёт
  их к значению из `.env`. На генерацию ссылки это не влияет — используется
  живой конфиг telemt.

## Ручные правки пользователя

Рабочее дерево (изменённый `README.md`, удалённый `TZ`, новые файлы) не
откатывалось; правки сохранены как есть.
