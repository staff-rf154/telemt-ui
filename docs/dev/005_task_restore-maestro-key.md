# 005 — Восстановление ключа клиента MAESTRO

## Исходная формулировка

> восстанови ключ MAESTRO: EE-TLS:
> tg://proxy?server=tmp.staff-rf.ru&port=2443&secret=eeeee27e8e40c6c2327bb163905bcb140a73746166662d72662e7275

## Сжатая формулировка

1. Разобрать Fake-TLS ссылку и восстановить 32-hex секрет клиента.
2. Восстановить клиента `MAESTRO` с этим секретом в telemt и в БД UI,
   чтобы прежняя ссылка снова работала.

## Разбор ссылки

- Префикс: `ee` (Fake-TLS)
- Секрет клиента: `eee27e8e40c6c2327bb163905bcb140a`
- Домен маскировки: `hex`-суффикс `73746166662d72662e7275` = `staff-rf.ru`
- Сервер/порт: `tmp.staff-rf.ru:2443`

## Согласование

Пользователь подтвердил действие «Создать клиента MAESTRO».

## Ссылки

- План: `docs/dev/005_plan_restore-maestro-key.md`
- Тесты: `docs/dev/005_tests_restore-maestro-key.md`
- Результат: `docs/dev/005_result_restore-maestro-key.md`
