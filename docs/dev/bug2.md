# bug2 — CLI `user add`: флаги после позиционного аргумента

## Симптом

`tgadmin user add admin --role admin --password-stdin` печатал usage и
завершался с кодом 2.

## Причина

Использовался стандартный `flag.FlagSet`, который прекращает разбор на
первом позиционном аргументе. `admin` стоял перед `--role`, поэтому
`--role` и `--password-stdin` попадали в позиционные аргументы
(`NArg() != 1`).

## Исправление

Ручной разбор аргументов в `internal/cli/user.go`: поддерживаются
`--role`/`--role=`, `--password`/`--password=`, `--password-stdin`,
`-h/--help`, позиционный `<username>` в любом месте.

## Проверено

```bash
printf 'correct-horse-battery\n' | tgadmin user add admin --role admin --password-stdin
# пользователь "admin" создан (роль admin)
tgadmin user list
# admin	admin
```

Также проверено, что короткий пароль отклоняется (минимум 12 символов).

См. `docs/dev/001_tests_project-bootstrap.md`.
