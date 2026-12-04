# 013 — Результат: причины ошибок вебхуков и пример в документации

Статус: выполнено.

## Что сделано

1. `frontend/src/pages/settings/WebhooksSection.tsx`:
   - `sendSampleToAll` собирает причины отклонённых запросов через
     `errorMessage` и выводит URL endpoint'а и текст ошибки по каждому
     неудачному получателю вместе со счётчиком;
   - одиночный тест, переключение и удаление используют `errorMessage`.
2. `docs/API.md` — добавлен раздел «Пример вебхука»: тело события,
   заголовки (`Content-Type`, `User-Agent`, `X-Tgadmin-Signature`),
   HMAC-SHA256-подпись, примеры проверки на Node.js/Express и Python/Flask,
   политика повторов доставки.
3. `docs/dev/readme.md` — добавлена запись 013.

## Изменённые файлы

- `frontend/src/pages/settings/WebhooksSection.tsx`
- `docs/API.md`
- `docs/dev/readme.md`
- `docs/dev/013_task_webhook-error-details.md`
- `docs/dev/013_plan_webhook-error-details.md`
- `docs/dev/013_tests_webhook-error-details.md`
- `docs/dev/013_result_webhook-error-details.md`

## Отклонения от плана

Нет. Backend и контракт API не менялись.

## Проверка

См. `docs/dev/013_tests_webhook-error-details.md`:
`npm run build` и `npm test` во `frontend/` — успешно (3/3).
