# Журнал изменений функционала

## 2026-11-28 — 001: PR-1 (каркас, хранилище, compose, install.sh)

Было: пустой репозиторий (только ТЗ `docs/dev/project.md`).

Стало:

- Go-модуль `github.com/staff-rf154/telemt-ui`, бинарь `tgadmin`
  (`serve`, `user add|list`, `healthcheck`, `version`).
- `internal/config`: конфигурация из env с дефолтами и валидацией
  (`TGADMIN_*`, `TELEMT_*`).
- `internal/auth`: Argon2id (m=64MiB, t=3, p=2), пароль ≥ 12 символов.
- `internal/store`: SQLite (pure Go, `modernc.org/sqlite`), WAL,
  `busy_timeout=5000`, `synchronous=NORMAL`, `foreign_keys=ON`;
  схема всех таблиц §2.2; embed-миграции с `schema_version`;
  single-writer очередь (high/low, буферы 1024, батчинг low 100/200мс),
  graceful shutdown, Prometheus-метрики `tgadmin_db_*`.
- `internal/web`: HTTP-сервер, `GET /healthz`, `GET /metrics`,
  embed статики, security headers, graceful shutdown.
- `internal/cli`: `user add` (флаги в любом порядке, `--password-stdin`),
  `user list`.
- Frontend-каркас: Vite + React + TypeScript + Gravity UI + TanStack Query +
  React Router, Vitest; сборка в `internal/web/dist` (embed).
- `deploy/docker-compose.yml`: ровно 2 сервиса (`telemt` 3.5.17, `web`),
  read_only, cap_drop, no-new-privileges, non-root, docker.sock для web.
- `deploy/telemt/telemt.toml.example`: базовая конфигурация 3.5.17
  с Control API на `0.0.0.0:9091`, docker-подсетью в whitelist и
  пользователем `default` (telemt не стартует без хотя бы одного
  пользователя; секрет — `TELEMT_DEFAULT_USER_SECRET` из `.env`).
- `install.sh`: интерактивный/неинтерактивный, идемпотентный, генерация
  секретов/`.env`/`telemt.toml`, TLS (none/selfsigned/custom), первый
  администратор, проверка healthz.
- CI (GitHub Actions): go vet, go test -race, frontend build/test,
  docker build, compose config.
- Документация: `README.md`, `docs/STORAGE.md`, `docs/dev/001_*`.

API/поведение: добавлены `GET /healthz`, `GET /metrics`; CLI-команды
`tgadmin user add|list`, `tgadmin healthcheck`.

Схема данных: создана начальная (`0001_init.sql`), см. `docs/STORAGE.md`.

Затронутые файлы: весь каркас репозитория (см. `docs/dev/001_result_project-bootstrap.md`).

## 2026-12-01 — 003: Fake-TLS ссылка и синхронизация env → telemt.toml

Было:

- `tg://proxy`-ссылка содержала только 32-hex секрет клиента:
  `secret=eee27e8e40c6c2327bb163905bcb140a` — без Fake-TLS префикса `ee`
  и без hex-суффикса домена, поэтому ссылка не работала.
- `.env.example` не содержал `TELEMT_TLS_DOMAIN` (был только в реальном `.env`).
- `install.sh` записывал `public_host`/`public_port`/`tls_domain` в
  `telemt.toml` только при первичной генерации или `--force`.

Стало:

- `links.FakeTLSSecret(secret, domain)` собирает `ee` + секрет +
  `hex(tls_domain)`; используется в карточке клиента, ротации, CSV-экспорте
  и предпросмотре ссылки в настройках.
- Домен берётся из живого конфига telemt (`censorship.tls_domain`) с кэшем
  30 с; префикс/суффикс добавляются только при `general.modes.tls = true`.
  Фолбэк — `TELEMT_TLS_DOMAIN` из окружения.
- В `internal/config` добавлено поле `TelemtTLSDomain` (`TELEMT_TLS_DOMAIN`),
  переменная добавлена в `.env.example`.
- `install.sh` при каждом запуске синхронизирует `general.links.public_host`,
  `general.links.public_port`, `censorship.tls_domain` в существующий
  `telemt.toml`, не затрагивая остальные ключи.

API: контракт не менялся; изменилось содержимое поля `link`/`preview`.

Файлы: `internal/links/links.go`, `internal/config/config.go`,
`internal/httpapi/{server,settings,clients}.go`, `.env.example`,
`install.sh`, тесты `internal/links/links_test.go`,
`internal/httpapi/settings_test.go`, `docs/dev/project.md`.

См. `docs/dev/003_task_faketls-link.md`, `003_plan_faketls-link.md`,
`003_tests_faketls-link.md`, `003_result_faketls-link.md`.

## 2026-12-01 — 004: статус сборщика, трафик, удаление раздела «Риски»

Было:

- Плитка «Сборщик» почти всегда показывала «Остановлен»: флаг `running`
  включался только на время одного `RunOnce`, а между циклами был `false`.
- Трафик считался только из `used_bytes` квоты telemt. Без настроенной
  `access.user_data_quota` эндпоинт `/v1/stats/users/quota` пустой, поэтому
  трафик оставался `0 Б` даже при подключениях.
- В web был раздел «Риски» со страницей, маршрутом, меню, порогами и KPI
  «События риска».
- В KPI и карточках трафика показывалась разбивка `↑`/`↓`, хотя telemt
  отдаёт только общий `total_octets`.

Стало:

- `collector.Status.running` означает «цикл сборщика запущен», а не
  «прямо сейчас выполняется RunOnce». Внутренний флаг занятости вынесен
  в отдельный `busy`.
- Трафик считается по `total_octets` из `/v1/users`; хранится последнее
  значение в новой таблице `client_traffic_state` (миграция `0003`).
  Первый сбор запоминает счётчик без добавления истории, далее пишется
  только дельта.
- Трафик в web показывается одним общим объёмом, без `↑`/`↓`.
- Раздел «Риски» полностью убран из web: страница `RiskPage`, route
  `/risk`, пункт меню, KPI «События риска», типы `RiskEvent` и
  `RiskThreshold`. Backend-API рисков и накопленные события не удалялись,
  контракт API не менялся.
- IP и гео на «Клиентах» и «Телеметрии» оставлены: для схемы «сервер за
  NAT / проброс порта» исходный IP обычно сохраняется.

Схема данных: добавлена `client_traffic_state` (`0003_client_traffic_state.sql`).

Файлы: `internal/collector/*`, `internal/store/ip_traffic.go`,
`internal/store/migrations/0003_client_traffic_state.sql`,
`frontend/src/{App.tsx,api/types.ts,components/AppLayout.tsx,pages/*}`,
`docs/dev/004_*`, `docs/dev/bug3.md`.

См. `docs/dev/004_task_collector-traffic-risk.md`,
`004_plan_collector-traffic-risk.md`,
`004_tests_collector-traffic-risk.md`,
`004_result_collector-traffic-risk.md`.

## 2026-12-01 — 005: восстановление клиента MAESTRO (данные)

Было: клиента `MAESTRO` не было в telemt и БД UI; из исходной Fake-TLS
ссылки требовалось восстановить секрет и вернуть клиента.

Стало:

- Секрет восстановлен из ссылки: `eee27e8e40c6c2327bb163905bcb140a`
  (домен `staff-rf.ru`).
- В telemt создан пользователь `MAESTRO` (сохранён в `telemt.toml`,
  активен в runtime); TLS-ссылка совпадает с исходной.
- В БД UI у `MAESTRO` заполнен `secret_enc` (AES-256-GCM,
  `TGADMIN_SECRET_KEY`); клиент `default` не затронут.

API/поведение и схема не менялись — операция над данными.

См. `docs/dev/005_task_restore-maestro-key.md`,
`005_plan_restore-maestro-key.md`, `005_tests_restore-maestro-key.md`,
`005_result_restore-maestro-key.md`.

## 2026-12-01 — 006: упрощение карточки «Публичный адрес ссылок»

Было: в «Настройках → Подключение» рядом с полями «Хост»/«Порт» выводились
четыре карточки источников (`ui`/`env`/`telemt`/`effective`) со своими
Host/Port. Это создавало впечатление, что настройка управляет адресом/портом,
на котором работает telemt.

Стало:

- Убран блок из четырёх источников.
- Добавлено пояснение: адрес подставляется только в ссылки подключения и
  QR-коды; адрес/порт telemt задаётся в `install.sh`; публичный адрес нужен
  из-за NAT.
- Поля переименованы в «Публичный хост для ссылок» / «Публичный порт для
  ссылок»; показывается одна строка итогового `host:port` и предпросмотр.

API/поведение и схема не менялись (правка только web). Сохранённый порт `443`
не менялся.

См. `docs/dev/006_task_settings-host-port.md`,
`006_plan_settings-host-port.md`, `006_tests_settings-host-port.md`,
`006_result_settings-host-port.md`, `docs/dev/verdikt3.md`.

## 2026-12-02 — 007: пароль admin в deploy/.env

Было: `install.sh` при генерации случайного пароля писал его только в лог и не
сохранял; при интерактивном создании пароль вообще не сохранялся. Переменной
`TGADMIN_ADMIN_PASSWORD` не было в `.env.example`, восстановить пароль было
нельзя (в БД только Argon2id-хэш).

Стало:

- Пароль `admin` (сгенерированный, введённый интерактивно или переданный через
  `TGADMIN_ADMIN_PASSWORD`) сохраняется в `deploy/.env` в открытом виде.
  Файл в `.gitignore`, права `600`.
- При повторной установке сохранённый пароль переиспользуется; `admin`
  повторно не создаётся, если пользователи уже есть.
- Значение экранируется при записи в `.env`, чтобы файл оставался валидным для
  `source` и `docker compose` (env_file) при спецсимволах.
- В `.env.example` добавлена `TGADMIN_ADMIN_PASSWORD`.

API/поведение приложения и схема данных не менялись — правка `install.sh`,
`.env.example`, документации.

См. `docs/dev/007_task_admin-password-env.md`,
`007_plan_admin-password-env.md`, `007_tests_admin-password-env.md`,
`007_result_admin-password-env.md`, `scripts/test-install-admin-password.sh`.

## 2026-12-02 — 008: упрощение «Клиентов», удаление «Телеметрии»

Было: в меню был раздел «Телеметрия» (сводка, страны, карта подключений,
статус сборщика) и backend API `/api/telemetry/*`. На «Клиентах» были KPI
«Иностранные», «Новые страны 24ч», «Сборщик» и столбец «Гео».

Стало:

- Раздел «Телеметрия» убран из UI: нет пункта меню, маршрута `/telemetry` и
  страницы. Backend API `/api/telemetry/*` удалён; накопленные данные в БД
  (`ip_history`, `traffic_daily`, `traffic_totals`) не удалялись.
- На «Клиентах» остались KPI «Всего клиентов» и «Трафик»; убраны KPI
  «Иностранные», «Новые страны 24ч», «Сборщик» и столбец «Гео».
- В таблицу клиентов добавлен столбец «Трафик сегодня» — сумма трафика
  клиента за текущие сутки с 00:00 по локальному времени сервера.
- Ответ `GET /api/clients` дополнен полями `clients_total`,
  `clients_enabled`, `traffic_total`; у клиента появилось поле
  `traffic_today`.
- Сборщик пишет день в `traffic_daily` по локальному времени сервера.

Схема данных не менялась. Контракт API: удалены `/api/telemetry/*`,
расширен ответ списка клиентов.

См. `docs/dev/008_task_simplify-clients-telemetry.md`,
`008_plan_simplify-clients-telemetry.md`,
`008_tests_simplify-clients-telemetry.md`,
`008_result_simplify-clients-telemetry.md`.

Развёртывание: образ `telemt-ui/tgadmin:dev` пересобран, контейнер `tgadmin`
пересоздан (`docker compose ... up -d --build web`); UI отдаёт новые файлы.

## 2026-12-02 — 009: конфигурация только через API, плоская таблица, чистка SQLite

Было:

- `GET /api/telemt/config` собирал значения из Control API, `telemt.toml` и
  таблицы `telemt_config` (приоритет API → файл → БД).
- `PUT` и импорт при отсутствии Control API писали `telemt.toml`; экспорт
  отдавал файл TOML или значения из БД.
- Страница «Конфигурация» была набором карточек по группам.
- В SQLite оставались неиспользуемые таблицы `ip_countries`, `ui_webauthn`,
  `secrets`, `risk_events`, `risk_thresholds`; risk-API и risk-события
  коллектора ещё работали.

Стало:

- Чтение, запись, импорт и экспорт конфигурации выполняются только через
  Control API; без API — 503 `telemt_unavailable`. `telemt.toml` приложением
  больше не читается и не пишется.
- После чтения и успешного применения в `telemt_config` сохраняется
  санитизированная копия действующего конфига (без паролей, токенов,
  `auth_header` и `access.users`); таблица заменяется целиком.
- Страница «Конфигурация» — одна плоская таблица «Параметр | Значение» с
  поиском, фильтром по группе, переключателями «расширенные» и «только
  изменённые», сбросом к default, историей и подтверждениями.
- Удалены `/api/risk/*`, risk-методы store, risk-логика коллектора и событие
  `risk.detected` из вебхуков.
- Миграция `0004_drop_unused.sql` удаляет `ip_countries`, `ui_webauthn`,
  `secrets`, `risk_events`, `risk_thresholds`.

Схема данных: добавлена миграция `0004_drop_unused.sql`; удалены перечисленные
таблицы. `telemt_config` сохранена как копия конфига из API.

См. `docs/dev/009_task_telemt-config-api.md`,
`009_plan_telemt-config-api.md`, `009_tests_telemt-config-api.md`,
`009_result_telemt-config-api.md`.

## 2026-12-03 — 011: «Цензура/маскировка TLS» — только параметры и значения

Было:

- В плоской таблице «Конфигурация» map-контейнеры (`censorship`, `general`,
  `web`, `timeouts` и т.п.) выводились отдельной строкой с полным JSON-объектом
  в колонке «Значение», дублируя дочерние параметры.
- Вложенные `censorship.tls_fetch.*` были вынесены в отдельную английскую
  группу «TLS fetch».
- У контейнера `censorship` подпись и описание были на английском
  («Anti-censorship behavior and traffic shaping configuration.»).

Стало:

- `GET /api/telemt/config` скрывает map-контейнеры, у которых есть хотя бы один
  нединамический дочерний ключ; такие контейнеры уже представлены отдельными
  строками «параметр | значение». Динамические map-контейнеры
  (`censorship.exclusive_mask`, `access.users`, `dc_overrides`) остаются
  редактируемыми через JSON.
- Все `censorship.tls_fetch.*` перенесены в группу
  «Цензура/маскировка TLS»; группа «TLS fetch» больше не создаётся.
- Подпись и описание контейнера `censorship` переведены на русский.

API: контракт не менялся; из `GET /api/telemt/config` исчезли строки-контейнеры
`map` с развёрнутыми дочерними ключами. Значения конфигурации не менялись.

Файлы: `internal/httpapi/config.go`, `internal/httpapi/config_test.go`,
`internal/telemtconfig/schema.go`, `docs/TELEMT_CONFIG.md`, `docs/dev/011_*`.

См. `docs/dev/011_task_censorship-config-flat.md`,
`011_plan_censorship-config-flat.md`, `011_tests_censorship-config-flat.md`,
`011_result_censorship-config-flat.md`.

## 2026-12-03 — 012: пример вебхука и отправка всем endpoint'ам

Было:

- В разделе «Вебхуки» не было наглядного примера тела события.
- Тестовое событие можно было отправить только на один endpoint за раз.

Стало:

- В разделе «Вебхуки» появилась карточка «Пример события» с JSON-телом,
  совпадающим с `webhook.Dispatcher.Test` (`event`, `ts`, `data.message`),
  и подсказкой про заголовок `X-Tgadmin-Signature` (HMAC-SHA256).
- Кнопка «Отправить пример всем» вызывает `POST /api/webhooks/{id}/test`
  для всех настроенных endpoint'ов и сообщает итог (успешно N из M).
  Отправка идёт и на выключенные endpoint'ы.

API: контракт не менялся, используется существующий тестовый вызов.

Файлы: `frontend/src/pages/settings/WebhooksSection.tsx`,
`frontend/src/styles.css`, `docs/dev/012_*`.

См. `docs/dev/012_task_webhooks-example-broadcast.md`,
`012_plan_webhooks-example-broadcast.md`,
`012_tests_webhooks-example-broadcast.md`,
`012_result_webhooks-example-broadcast.md`.

## 2026-12-03 — 013: причины ошибок вебхуков и пример в документации

Было:

- Кнопка «Отправить пример всем» при ошибке показывала только счётчик
  («Отправлено 0 из 1, ошибок: 1») без причины.
- В `docs/API.md` не было примера тела вебхука, заголовков и проверки подписи.

Стало:

- `WebhooksSection` собирает причины отклонённых запросов через
  `errorMessage` и выводит в уведомлении URL endpoint'а и текст ошибки по
  каждому неудачному получателю; одиночный тест, переключение и удаление
  используют тот же `errorMessage`.
- В `docs/API.md` добавлен раздел «Пример вебхука»: тело события, заголовки,
  формат `X-Tgadmin-Signature` (HMAC-SHA256), примеры проверки подписи на
  Node.js и Python, политика повторов доставки.

API: контракт не менялся.

Файлы: `frontend/src/pages/settings/WebhooksSection.tsx`, `docs/API.md`,
`docs/dev/013_*`.

См. `docs/dev/013_task_webhook-error-details.md`,
`013_plan_webhook-error-details.md`,
`013_tests_webhook-error-details.md`,
`013_result_webhook-error-details.md`.

## 2026-12-03 — 014: удаление некорректного вебхука

Было:

- В системе был endpoint `https://github.com/staff-rf154/telemt-ui/`,
  который отвечал на тестовый POST кодом HTTP 422.

Стало:

- Endpoint отсутствует; `webhook_endpoints`, `webhook_queue` и
  `webhook_log` пусты. Код и конфигурация не менялись.

Файлы: `docs/dev/014_*`.

См. `docs/dev/014_task_delete-webhook.md`,
`014_plan_delete-webhook.md`, `014_result_delete-webhook.md`.

## 2026-12-03 — 015: убрана вкладка «Вебхуки» из web

Было:

- В настройках администратора отображалась вкладка «Вебхуки».

Стало:

- Вкладка «Вебхуки» и рендер `WebhooksSection` убраны из
  `SettingsPage`; из описания страницы убрано упоминание вебхуков.
  Backend, API, БД и dispatcher сохранены, `WebhooksSection.tsx` оставлен
  без использования.

API: контракт не менялся.

Файлы: `frontend/src/pages/SettingsPage.tsx`, `internal/web/dist/*`,
`docs/dev/015_*`.

См. `docs/dev/015_task_hide-webhooks-tab.md`,
`015_plan_hide-webhooks-tab.md`, `015_tests_hide-webhooks-tab.md`,
`015_result_hide-webhooks-tab.md`.

## 2026-12-03 — 016: сверка проекта и переписан корневой README

Было:

- README ссылался на `docs/dev`, упоминал удалённые разделы (телеметрия,
  риски) и вкладку вебхуков, не фиксировал расхождение имён
  `telemt-ui` / `tgadmin`.

Стало:

- README переписан под фактическое состояние: актуальные возможности,
  команды, структура каталогов, только существующие документы.
- Добавлен раздел «Имена и обозначения» (`telemt-ui`, `tgadmin`, `web`,
  `TGADMIN_*`, `tgadmin.db`, `tgadmin_session`).
- Ссылки на `docs/dev` из README убраны.
- Добавлен раздел про более функциональный проект
  `https://github.com/McConfig/telemt-admin`.

Код и API не менялись.

Файлы: `README.md`, `docs/dev/016_*`.

См. `docs/dev/016_task_readme-audit.md`,
`016_plan_readme-audit.md`, `016_tests_readme-audit.md`,
`016_result_readme-audit.md`.

## 2026-12-03 — 017: переименование tgadmin → telemt-ui

Было:

- Проект назывался `telemt-ui`, но бинарь, контейнер, compose-сервис,
  env-префикс, cookie, БД, метрики, бэкапы и заголовок подписи вебхука
  использовали `tgadmin`.

Стало:

- Бинарь и каталог команды — `telemt-ui`/`cmd/telemt-ui`, контейнер и
  compose-сервис — `telemt-ui`, образ — `telemt-ui/telemt-ui`.
- Env-префикс — `TELEMT_UI_*` с fallback на `TGADMIN_*`; БД
  `telemt-ui.db` с fallback на существующий `tgadmin.db`.
- Cookie — `telemt_ui_session`, метрики — `telemt_ui_*`, бэкапы —
  `telemt-ui-<ts>.db`, подпись — `X-Telemt-Ui-Signature` (старый заголовок
  дублируется).
- `install.sh` мигрирует ключи `.env` и удаляет устаревший контейнер через
  `--remove-orphans`.

Данные и старые имена сохранены для совместимости.

Файлы: `docs/dev/017_*`; полный список — в `017_result_rename-tgadmin.md`.

См. `docs/dev/017_task_rename-tgadmin.md`,
`017_plan_rename-tgadmin.md`, `017_tests_rename-tgadmin.md`,
`017_result_rename-tgadmin.md`.

## 2026-12-03 — 018: IP пользователя панели и активные сессии

Было:

- `ui_sessions.ip` сохранялся при входе, но не отдавался через API и не
  отображался; в `ui_users` не было IP последнего входа.

Стало:

- Добавлено `ui_users.last_ip` (миграция `0005_ui_users_last_ip.sql`);
  IP последнего входа пишется при первичной настройке и входе.
- `User` в API содержит `last_ip`; в «Пользователях» есть колонка
  «Последний IP», в «Профиле» — IP последнего входа.
- Новые эндпоинты: `GET /api/auth/sessions` (свои сессии) и
  `GET /api/users/{id}/sessions` (admin). Возвращают IP, устройство,
  активность, срок действия и признак текущей сессии.
- UI: диалог «Сессии» у пользователя и карточка «Активные сессии»
  в профиле.

IP определяется `clientIP()`: `RemoteAddr`, а `X-Forwarded-For` —
только если запрос пришёл с доверенного прокси из
`TELEMT_UI_TRUSTED_PROXIES`.

Файлы: `internal/store/{store,users_sessions,store_test}.go`,
`internal/store/migrations/0005_ui_users_last_ip.sql`,
`internal/httpapi/{auth,users,server}.go`,
`frontend/src/api/types.ts`,
`frontend/src/pages/settings/UsersSection.tsx`,
`frontend/src/pages/ProfilePage.tsx`, `docs/API.md`, `docs/dev/018_*`.

См. `docs/dev/018_task_panel-user-ip.md`,
`018_plan_panel-user-ip.md`, `018_tests_panel-user-ip.md`,
`018_result_panel-user-ip.md`.
