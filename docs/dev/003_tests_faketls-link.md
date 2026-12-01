# 003 — Тесты: Fake-TLS ссылка + env → telemt.toml

## Команды

```bash
gofmt -l internal/...
go build ./...
go vet ./...
go test -race ./...
bash -n install.sh
```

## Результаты

| Проверка | Результат |
|----------|-----------|
| `gofmt -l` | без вывода (форматирование ок) |
| `go build ./...` | ok |
| `go vet ./...` | ok |
| `go test -race ./...` | 16 passed, 19 packages, 0 failed, 0 skipped |
| `bash -n install.sh` | синтаксис ок |

## Покрытые тестами случаи

- `internal/links/links_test.go`:
  - `FakeTLSSecret("eee27e8e40c6c2327bb163905bcb140a", "staff-rf.ru")` →
    `eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275`;
  - пустой секрет → `""`, пустой домен → секрет без изменений;
  - `Build` с Fake-TLS секретом даёт полную ссылку.
- `internal/httpapi/settings_test.go`:
  - фолбэк на `TELEMT_TLS_DOMAIN` при недоступном Control API;
  - без домена ссылка не модифицируется, пустой секрет → `""`.

## Ручная проверка `install.sh` (синхронизация)

На копии `deploy/telemt/telemt.toml` проверена замена:

```bash
public_host = "example.test"      # [general.links]
tls_domain  = "example.test"      # [censorship]
```

`tls_domains = []` не затронут (regex требует `=` сразу после ключа).
Остальные ключи файла сохранены.
