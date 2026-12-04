# 015 — Результат: убрать вкладку «Вебхуки» из web

Статус: выполнено.

## Что сделано

`frontend/src/pages/SettingsPage.tsx`:

- убран импорт `WebhooksSection`;
- `webhooks` удалён из типа `Tab` и из `allTabs`;
- убран рендер `{tab === 'webhooks' && <WebhooksSection />}`;
- из описания страницы убрано слово «вебхуки».

`frontend/src/pages/settings/WebhooksSection.tsx` оставлен в репозитории
без использования, чтобы фичу можно было вернуть. Backend, API, БД и
dispatcher не менялись.

## Изменённые файлы

- `frontend/src/pages/SettingsPage.tsx`
- `internal/web/dist/*` (результат `npm run build`)
- `docs/dev/readme.md`
- `docs/dev/015_task_hide-webhooks-tab.md`
- `docs/dev/015_plan_hide-webhooks-tab.md`
- `docs/dev/015_tests_hide-webhooks-tab.md`
- `docs/dev/015_result_hide-webhooks-tab.md`

## Отклонения от плана

Нет.

## Проверка

См. `docs/dev/015_tests_hide-webhooks-tab.md`:
`npm run build` и `npm test` во `frontend/` — успешно (3/3).

## Применение в запущенном окружении

Фронтенд встроен в Go-бинарник (`internal/web/dist`). Чтобы вкладка
исчезла в работающем контейнере `tgadmin`, нужно пересобрать образ и
перезапустить контейнер (`docker compose up -d --build tgadmin`).
Без согласования перезапуск не выполнялся.
