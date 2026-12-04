# 017 — Тесты: переименовать tgadmin в telemt-ui

## Команды и результат

```bash
cd /data/telemt-ui
go build ./...        # успешно
go vet ./...          # успешно, без замечаний
go test ./...         # 20 passed in 19 packages
bash -n install.sh    # синтаксис ok
bash scripts/test-install-admin-password.sh
docker compose -f deploy/docker-compose.yml config -q
```

- `scripts/test-install-admin-password.sh`: 3/3 ok, `ALL TESTS PASSED`.
- `docker compose ... config -q`: `compose ok`.
- `cd frontend && npm run build` — успешно (2659 модулей).
- `cd frontend && npm test` — 3/3 passed.

## Совместимость

- `config.Load` читает `TGADMIN_*`, если `TELEMT_UI_*` не задан.
- `resolveDBPath` использует существующий `tgadmin.db`, если
  `telemt-ui.db` ещё нет.
- `install.sh` переименовывает ключи `^TGADMIN_` в `deploy/.env` и
  читает старые env через fallback.
- Бэкапы: создаются с префиксом `telemt-ui-`, очистка учитывает и
  `tgadmin-`.
- Вебхуки: `X-Telemt-Ui-Signature` и legacy `X-Tgadmin-Signature`.

## Примечание

Перезапуск рабочего контейнера не выполнялся. Для применения нужен
`install.sh` или `docker compose up -d --build --remove-orphans`.
