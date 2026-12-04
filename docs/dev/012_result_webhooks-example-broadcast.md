# 012 — Результат: пример вебхука и отправка всем endpoint'ам

Статус: выполнено.

## Что сделано

1. `frontend/src/pages/settings/WebhooksSection.tsx`:
   - добавлен пример JSON тестового события (`event`, `ts`, `data.message`),
     совпадающий с `webhook.Dispatcher.Test`;
   - добавлена карточка «Пример события» с блоком кода и подсказкой про
     заголовок `X-Tgadmin-Signature` (HMAC-SHA256);
   - добавлена кнопка «Отправить пример всем»: через `Promise.allSettled`
     вызывает `POST /api/webhooks/{id}/test` для каждого endpoint'а,
     показывает загрузку и итог (успешно N из M), обновляет журнал доставки.
2. `frontend/src/styles.css` — добавлен стиль `.code-block` для JSON.
3. `docs/dev/readme.md` — добавлена запись 012.

## Изменённые файлы

- `frontend/src/pages/settings/WebhooksSection.tsx`
- `frontend/src/styles.css`
- `docs/dev/readme.md`
- `docs/dev/012_task_webhooks-example-broadcast.md`
- `docs/dev/012_plan_webhooks-example-broadcast.md`
- `docs/dev/012_tests_webhooks-example-broadcast.md`
- `docs/dev/012_result_webhooks-example-broadcast.md`

## Отклонения от плана

Нет. Backend и API не менялись.

## Проверка

См. `docs/dev/012_tests_webhooks-example-broadcast.md`:
`npm run build` и `npm test` во `frontend/` — успешно (3/3).
