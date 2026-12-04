# 015 — Тесты: убрать вкладку «Вебхуки» из web

## Команды

```bash
cd frontend
npm run build
npm test
```

## Результат

- `npm run build` — успешно, `tsc -b && vite build`, собрано 2660 модулей,
  предупреждение о размере чанка (>500 kB) не является ошибкой.
- `npm test` (vitest run) — `Test Files 1 passed (1)`,
  `Tests 3 passed (3)`, длительность ~9 с.

## Ручная проверка

- В `SettingsPage` больше нет импорта и рендера `WebhooksSection`, в
  `allTabs` отсутствует `webhooks`, из описания страницы убрано слово
  «вебхуки».
- Backend/API не менялись, отдельные e2e-тесты не требовались.
