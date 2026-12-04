# 014 — Результат: удалить вебхук из системы

Статус: выполнено.

## Что сделано

Проверена рабочая БД `/data/telemt-ui/deploy/data/tgadmin.db`
(монтируется в контейнер `tgadmin` как `/var/lib/tgadmin`).

На момент выполнения запись `https://github.com/staff-rf154/telemt-ui/`
в `webhook_endpoints` уже отсутствовала (удалена через UI/ранее).
Повторная проверка после паузы подтвердила:

- `webhook_endpoints` — 0;
- `webhook_queue` — 0;
- `webhook_log` — 0.

Удалять дополнительно ничего не потребовалось. Код и конфигурация не
менялись.

## Изменённые файлы

- `docs/dev/014_task_delete-webhook.md`
- `docs/dev/014_plan_delete-webhook.md`
- `docs/dev/014_result_delete-webhook.md`
- `docs/dev/readme.md`

## Отклонения от плана

Удаление не выполнялось напрямую: endpoint уже был удалён до проверки.
