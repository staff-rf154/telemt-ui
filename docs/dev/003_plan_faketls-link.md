# 003 — План: Fake-TLS ссылка + env → telemt.toml

## Цель

Ссылка `tg://proxy` должна содержать полный Fake-TLS секрет
`ee` + `<32 hex>` + `hex(tls_domain)`, а параметры из `.env` должны
попадать в `telemt.toml` при запуске `install.sh`.

## Шаги

1. `internal/links`: добавить `FakeTLSSecret(secret, domain)`.
2. `internal/config`: добавить `TelemtTLSDomain` из `TELEMT_TLS_DOMAIN`.
3. `internal/httpapi`: кэшируемый (30 c) источник
   `censorship.tls_domain` и `general.modes.tls` из живого конфига telemt,
   фолбэк на env; применять при сборке ссылки (карточка, ротация, CSV,
   предпросмотр настроек).
4. `.env.example`: добавить `TELEMT_TLS_DOMAIN=`.
5. `install.sh`: при каждом запуске синхронизировать
   `public_host` / `public_port` / `tls_domain` в существующий `telemt.toml`.
6. Тесты Go для `links.FakeTLSSecret`.
7. Обновить `docs/dev/readme.md`, `docs/dev/project.md` (список env),
   фиксация tests/result.

## Критерии готовности

- Для `secret=eee27e8e40c6c2327bb163905bcb140a` и `tls_domain=staff-rf.ru`
  ссылка содержит `secret=eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275`.
- При недоступном Control API используется `TELEMT_TLS_DOMAIN`.
- `go build ./...`, `go vet ./...`, `go test ./...` проходят.
- `install.sh` не теряет остальные ключи `telemt.toml`.
