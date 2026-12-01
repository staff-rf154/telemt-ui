# 003 — Некорректная Fake-TLS ссылка + синхронизация env → telemt.toml

## Исходная формулировка

> ссылка генерируется не полностью
> tg://proxy?server=tmp.staff-rf.ru&port=2443&secret=eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275
> а web выдает
> tg://proxy?server=tmp.staff-rf.ru&port=2443&secret=eee27e8e40c6c2327bb163905bcb140a
>
> "ссылка: tg://proxy?server=$DOMAIN&port=$PORT&secret=ee${SECRET}${DOMAIN_HEX}"
>
> рассмотри можно ли в deploy/telemt/telemt.toml.example добавить параметры
> из .env.example при сборке чтобы прописывались

## Сжатая формулировка

1. Исправить генерацию ссылки `tg://proxy` для Fake-TLS: секрет должен быть
   `ee` + секрет клиента (32 hex) + `hex(tls_domain)`. Домен брать из живого
   конфига telemt (`censorship.tls_domain`), фолбэк — env `TELEMT_TLS_DOMAIN`.
2. Добавить `TELEMT_TLS_DOMAIN` в `.env.example`.
3. Синхронизировать env → `deploy/telemt/telemt.toml` при запуске `install.sh`
   (`general.links.public_host`, `general.links.public_port`,
   `censorship.tls_domain`), а не только при `--force`.

## Принятые решения (согласованы с пользователем)

- Источник домена: живой конфиг telemt (Control API) с кэшем, фолбэк на env.
- Объём: исправление ссылки + `.env.example` + синхронизация env → toml.
- Git-коммиты не выполнять.

## Ссылки

- План: `docs/dev/003_plan_faketls-link.md`
- Тесты: `docs/dev/003_tests_faketls-link.md`
- Результат: `docs/dev/003_result_faketls-link.md`
