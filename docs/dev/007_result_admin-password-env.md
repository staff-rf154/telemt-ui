# 007 — Результат: пароль admin в .env

## Что сделано

- `install.sh`:
  - пароль `admin` сохраняется в `deploy/.env` (`TGADMIN_ADMIN_PASSWORD`)
    после создания пользователя;
  - при повторном запуске сохранённый пароль переиспользуется;
  - интерактивный ввод пароля с подтверждением (скрытый ввод, проверка
    непустоты и совпадения);
  - значение экранируется при записи в `.env` (двойные кавычки), чтобы файл
    оставался корректным для `source` и `docker compose` (env_file);
  - запись значения выполняется через временный файл в каталоге `.env`.
- `.env.example`: добавлена `TGADMIN_ADMIN_PASSWORD` с пояснением.
- Добавлен тест `scripts/test-install-admin-password.sh`.

## Изменённые файлы

- `install.sh`
- `.env.example`
- `scripts/test-install-admin-password.sh`
- `docs/dev/007_task_admin-password-env.md` (статус/согласование)
- `docs/dev/007_plan_admin-password-env.md`
- `docs/dev/007_tests_admin-password-env.md`
- `docs/dev/007_result_admin-password-env.md`
- `docs/dev/readme.md`

## Тесты

`docs/dev/007_tests_admin-password-env.md`:

- `bash -n install.sh` — без ошибок;
- `bash scripts/test-install-admin-password.sh` — 3 passed, 0 failed
  (генерация, спецсимволы, переиспользование).

## Отклонения от плана

Нет. Дополнительно проверена совместимость формата `.env` с
`docker compose ... config` (env_file).

## Ограничения

- Git-коммиты не выполнялись.
- Контейнеры не перезапускались; изменения `install.sh` вступают в силу при
  следующем запуске установщика.

## Статус

Выполнено.
