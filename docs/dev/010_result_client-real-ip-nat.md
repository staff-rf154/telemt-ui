# 010 — Результат: реальный IP клиента и NAT

## Что сделано

1. Пересобран и перезапущен `web`:
   - `docker compose build web`;
   - `docker compose up -d web`;
   - контейнер `tgadmin` — `healthy`, `/healthz` — `ok`.
2. Проверена вся цепочка IP: telemt Control API → collector → SQLite →
   `/api/clients` → UI.
3. Причина подтверждена: входящие подключения приходят в telemt уже с
   source IP роутера `10.54.5.254` (MikroTik), а не с IP клиента.

## Ответ

UI не подменяет и не вычисляет IP неправильно. Он показывает
`ip_history.last_ip`, который collector записал из
`active_unique_ips_list`/`active-ips` telemt. Telemt, в свою очередь, видит
`peer=10.54.5.254`, потому что роутер выполняет source NAT на проброшенном
443. На хосте и в Docker такого SNAT нет — есть только Docker DNAT.

Исходный IP нельзя восстановить в приложении: после source NAT он не
передаётся в TCP-соединении.

## Предложение

- Основное: исправить NAT на MikroTik `10.54.5.254` — оставить DNAT без
  masquerade для внешних клиентов; hairpin masquerade ограничить
  `src-address=10.54.5.0/24`. После этого реальные IP появятся без правок
  кода.
- Если NAT убрать нельзя: первый прокси до telemt должен передавать
  PROXY protocol; в telemt включить `server.proxy_protocol = true` и
  ограничить `server.proxy_protocol_trusted_cidrs` адресом прокси.
- Для LAN-клиентов использовать прямой адрес `10.54.5.40:443` или split DNS,
  чтобы не уходить через hairpin NAT.
- Дополнительно по UI: сделать выбор `last_ip` детерминированным
  (`last_seen DESC, id DESC`) или брать текущий IP из active list, а также
  помечать приватные/NAT-адреса предупреждением.

## Изменённые файлы

Код, конфигурация Docker и telemt не менялись. Добавлена только фиксация:

- `docs/dev/010_task_client-real-ip-nat.md`
- `docs/dev/010_tests_client-real-ip-nat.md`
- `docs/dev/010_result_client-real-ip-nat.md`
- `docs/dev/bug4.md`

## Отклонения от плана

- Исправление NAT/PROXY protocol не выполнялось: требуется доступ к роутеру
  и согласование выбранного варианта.
- Изменения UI (`last_ip`, предупреждение о приватном IP) не вносились:
  сначала нужно решение по сетевому варианту.

## Ссылки

- Проверки: `docs/dev/010_tests_client-real-ip-nat.md`
- Ошибка и варианты: `docs/dev/bug4.md`

## Статус

Выполнено (диагностика и предложение). Исправление не начато.
