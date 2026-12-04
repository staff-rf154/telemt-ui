# 015 — План: убрать вкладку «Вебхуки» из web

## Цель

Скрыть управление вебхуками из web-интерфейса, не меняя backend.

## Шаги

1. `frontend/src/pages/SettingsPage.tsx`:
   - убрать импорт `WebhooksSection`;
   - убрать `webhooks` из типа `Tab` и из `allTabs`;
   - убрать рендер `{tab === 'webhooks' && <WebhooksSection />}`;
   - убрать «вебхуки» из описания страницы.
2. `frontend/src/pages/settings/WebhooksSection.tsx` оставить как есть
   (не используется).
3. Обновить `docs/dev/readme.md`.
4. Прогнать `npm run build` и `npm test` во `frontend/`.

## Критерии готовности

- В настройках нет вкладки «Вебхуки».
- Сборка и тесты фронтенда проходят.
- Задание, тесты и результат зафиксированы в `docs/dev/`.
