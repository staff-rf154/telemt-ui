# 005 — Тесты: восстановление клиента MAESTRO

## Команды и результаты

1. `go test ./internal/links/` — 3 passed, 0 failed (проверка формулы
   Fake-TLS ссылки).
2. `GET /v1/users` (telemt Control API) — клиент `MAESTRO` присутствует,
   `in_runtime=true`, TLS-ссылка:
   `tg://proxy?server=tmp.staff-rf.ru&port=2443&secret=eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275`
   — совпадает с исходной.
3. `GET /v1/users` — клиент `default` не изменился:
   `secret=ee6fefef81316d7a219452acc03901f6a373746166662d72662e7275`.
4. `deploy/telemt/telemt.toml` — появилась строка
   `MAESTRO = "eee27e8e40c6c2327bb163905bcb140a"` (строка 529),
   `default` сохранён.
5. `deploy/data/tgadmin.db` — у `MAESTRO` `secret_enc` длиной 60 байт
   (12 nonce + 48 ciphertext), `enabled=1`, `default` без изменений.
6. Расшифровка `secret_enc` штатным `internal/secretbox` с ключом
   `TGADMIN_SECRET_KEY` — вернула `eee27e8e40c6c2327bb163905bcb140a`.

Сбойных проверок нет.
