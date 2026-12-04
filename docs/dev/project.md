0. Цель, границы, принципы
0.1. Цель
Современный веб-интерфейс для управления пользователями и конфигурацией telemt, развёртываемый ровно в 2 контейнерах (telemt + web), с SQLite как единственным хранилищем состояния, полным управлением всеми параметрами telemt.toml из UI, русской локализацией с подсказками при наведении, автоприменением изменений (с перезапуском контейнера при необходимости) и install.sh для быстрого развёртывания.

0.2. Границы
Разработка с нуля; совместимость с upstream McConfig/telemt-admin не требуется.

Новая схема БД, новый compose, новая кодовая база.

URL и API проектируются заново; внешние потребители API — только UI и скрипты.

Не входит: мобильное приложение, мультитенантность, кластеризация (single-node).

0.3. Принципы
Всё состояние — в SQLite. Вне БД: ключи шифрования (env), mmdb-справочники (файлы, кэш разрешений — в БД), статика фронта (embed), логи (stdout).

Все настройки telemt — в UI. Любой ключ из telemt.toml доступен, имеет русское название, подсказку при наведении, тип, default, признак «требует перезапуска».

Автоприменение. Сохранение → запись в БД → генерация telemt.toml → reload через Control API, если не нужен рестарт; иначе — перезапуск контейнера (с подтверждением).

Русский UI + подсказки для всех параметров и ключевых действий.

Безопасность по умолчанию: non-root, cap_drop, read_only, доступ только из разрешённых CIDR, аудит всех изменений.

Современный гармоничный интерфейс на Gravity UI, адаптив до 360px, WCAG AA.

1. Инфраструктура: 2 контейнера + install.sh
1.1. Compose (deploy/docker-compose.yml)
telemt: прокси + Control API (:9091), монтирует ./telemt:/etc/telemt (config, secret, кэши), слушает 443 (или из конфига).

web (tgadmin):

volume ./data:/var/lib/tgadmin;

volume /var/run/docker.sock:/var/run/docker.sock (rw) — для перезапуска telemt (вариант A);

env: TGADMIN_DB_PATH, TGADMIN_SECRET_KEY, TGADMIN_TOTP_KEY, TGADMIN_BASE_URL, TGADMIN_ALLOWED_CIDRS, TGADMIN_TRUSTED_PROXIES, TGADMIN_COLLECT_INTERVAL, TGADMIN_RETENTION, TGADMIN_GEOIP_CITY, TGADMIN_GEOIP_ASN, TGADMIN_LOG_LEVEL, TGADMIN_ADMIN_PASSWORD, TELEMT_API_URL, TELEMT_API_TOKEN, TELEMT_CONFIG_PATH=/etc/telemt/telemt.toml, TELEMT_CONTAINER_NAME=telemt, TELEMT_RESTART_MODE=docker, TELEMT_PUBLIC_HOST, TELEMT_PUBLIC_PORT, TELEMT_TLS_DOMAIN;

read_only: true, cap_drop: ALL, no-new-privileges, non-root, tmpfs для временных файлов.

Никакого Valkey.

1.2. install.sh (корень репозитория)
Интерактивный скрипт, задаёт минимальные параметры, остальное — по умолчанию.

Шаги:

Проверка зависимостей: docker, docker compose, openssl.

Запрос параметров (с дефолтами):

TGADMIN_BASE_URL — внешний адрес UI;

link_host / link_port — адрес для ссылок прокси;

TELEMT_API_URL — адрес Control API (host:9091);

TGADMIN_ALLOWED_CIDRS — сети доступа (дефолт 127.0.0.1/32);

TLS: свой сертификат (пути) или самоподписанный (генерация).

Генерация секретов: TGADMIN_SECRET_KEY, TGADMIN_TOTP_KEY (openssl rand -base64 32), proxy-secret для telemt (если нет).

Пароль первого администратора сохраняется в `deploy/.env` (`TGADMIN_ADMIN_PASSWORD`, открытым текстом, файл chmod 600 и в .gitignore).

Генерация deploy/.env, deploy/telemt/telemt.toml (из шаблона с дефолтами), deploy/telemt/secret.

docker compose up -d --build.

Создание первого администратора: `docker compose run --rm web user add admin --role admin`
(пароль — из `TGADMIN_ADMIN_PASSWORD`, сгенерированный или введённый интерактивно;
после создания сохраняется в `deploy/.env`).

Проверка GET /healthz → ok; вывод URL и следующих шагов.

Идемпотентность: повторный запуск не перезаписывает секреты и .env без --force.

Опции: --non-interactive (дефолты из env), --force, --no-start.

1.3. Env (.env.example)
TGADMIN_DB_PATH, TGADMIN_SECRET_KEY, TGADMIN_TOTP_KEY, TGADMIN_BASE_URL, TGADMIN_ALLOWED_CIDRS, TGADMIN_TRUSTED_PROXIES, TGADMIN_COLLECT_INTERVAL, TGADMIN_RETENTION, TGADMIN_GEOIP_CITY, TGADMIN_GEOIP_ASN, TGADMIN_LOG_LEVEL, TGADMIN_ADMIN_PASSWORD, TELEMT_API_URL, TELEMT_API_TOKEN, TELEMT_CONFIG_PATH, TELEMT_CONTAINER_NAME, TELEMT_RESTART_MODE, TELEMT_PUBLIC_HOST, TELEMT_PUBLIC_PORT, TELEMT_TLS_DOMAIN.

2. Хранилище: SQLite (единственное)
2.1. Принцип
Любое состояние, переживающее перезапуск, — только в SQLite. Вне БД: ключи шифрования (env), mmdb-справочники (файлы), статика фронта (embed), логи (stdout).

2.2. Таблицы
Домен	Таблицы
UI-пользователи	ui_users, ui_sessions, ui_totp
Настройки	settings (key/value с типом), settings_telemt, settings_links, settings_privacy
Клиенты telemt	clients, client_limits, client_trusted, client_quota_state
История IP	ip_history, ip_geo (country_code, country_name, asn, operator)
Трафик	traffic_daily, traffic_totals
Аудит	audit_events
Вебхуки	webhook_queue, webhook_log
Бэкапы	backup_schedule, backup_status
Квоты	quota_reset_schedule, quota_reset_log
Конфиг telemt	telemt_config (scope, key, value_json, type, source, updated_at, updated_by), telemt_config_history
Схема конфига	config_schema (key, label_ru, description_ru, group_ru, type, default, min, max, step, enum_values, advanced, requires_restart, dangerous, depends_on, deprecated)
Схема БД	schema_version
2.3. Конкурентность (single-writer + очередь)
Пакет internal/store, интерфейс Store.

Один канал writeCh + горутина-воркер: все записи сериализуются.

Буфер 1024; постановка с context и таймаутом.

Приоритеты:

высокий (настройки, сессии, лимиты) — при переполнении 503;

низкий (аудит, история IP) — батчинг (до 100 записей или 200 мс), при переполнении — дроп с логом и метрикой.

Чтения — пул reader-conn, WAL не блокирует.

PRAGMA: journal_mode=WAL, busy_timeout=5000, synchronous=NORMAL, foreign_keys=ON.

Graceful shutdown: перестать принимать, слить очередь (таймаут), закрыть writer, затем БД.

Метрики: tgadmin_db_write_queue_len, tgadmin_db_write_wait_seconds (гистограмма), tgadmin_db_write_errors_total, tgadmin_db_busy_total, tgadmin_db_dropped_total{priority}.

Тесты: go test -race; стресс 1000 параллельных AppendAudit + чтения — без ошибок и потерь; переполнение очереди; graceful shutdown.

2.4. Миграции и бэкап
schema_version + embed-SQL, автоапгрейд при старте (идемпотентно).

Бэкап: VACUUM INTO по расписанию; статус — backup_status. Восстановление — замена файла при остановленном web.

Retention: очистка ip_history, audit_events, webhook_log, telemt_config_history по настройкам.

3. Онбординг telemt (первый вход)
При пустой БД после логина — экран «Подключение к telemt»:

хост, порт (9091), токен (опц.);

«Проверить соединение» → GET /v1/capabilities; показать версию и доступные методы;

«Сохранить» → запись в БД (токен шифруется TGADMIN_SECRET_KEY), переход в UI;

ошибки — с русскими подсказками (whitelist, токен, сеть).

Повторно — «Настройки» → «Подключение» (смена, повторная проверка).

API: GET/PUT /api/settings/telemt, POST /api/settings/telemt/check.

Аудит: settings.telemt.update.

4. Ссылки (публичный адрес для ссылок)
«Настройки» → «Подключение» → «Публичный адрес ссылок»:

Этот адрес подставляется ТОЛЬКО в генерируемые tg://-ссылки и QR-коды.
Он не задаёт адрес/порт, на котором работает telemt: тот задаётся в
`install.sh`. Публичный адрес нужен, если сервер стоит за NAT.

link_host (домен / IPv4 / IPv6 без скобок) и link_port (1–65535) — отдельные
поля «Публичный хост для ссылок» / «Публичный порт для ссылок»; блок из
четырёх источников (UI/env/telemt/effective) в интерфейсе не показывается.

Показывается одна строка с итоговым адресом `host:port`, который сейчас
попадает в ссылки, и живой предпросмотр tg://proxy.

Приоритет при пустом поле (backend): UI → env (TELEMT_PUBLIC_HOST/PORT) →
telemt [general.links] → автоопределение.

IPv6 в ссылке: [2001:db8::1]:443.

Секрет Fake-TLS в ссылке: `ee` + секрет клиента (32 hex) + `hex(tls_domain)`.
Домен берётся из живого конфига telemt (`censorship.tls_domain`), фолбэк —
`TELEMT_TLS_DOMAIN`; префикс/суффикс добавляются только при `general.modes.tls = true`.

Все генераторы ссылок (карточка, массовая выгрузка, CSV) используют link_host + link_port.

API: GET/PUT /api/settings/links. Аудит: settings.links.update.

5. Управление конфигурацией telemt (полное)
5.1. Источник схемы
Все секции telemt.toml: general, general.modes, general.telemetry, general.links, logging, network, server, server.api, server.conntrack_control, web, web.limits, web.debug, web.timeouts, timeouts, censorship, censorship.tls_fetch, censorship.exclusive_mask, access, access.users, access.user_enabled, access.user_ad_tags, access.user_max_tcp_conns, access.user_expirations, access.user_data_quota, access.user_rate_limits, access.cidr_rate_limits, access.user_source_deny, access.user_max_unique_ips, dc_overrides, upstreams, show_link.

5.2. Модель данных
telemt_config(scope, key, value_json, type, source, updated_at, updated_by).

type: bool / int / float / string / enum / array / map / duration / path.

source: default (значение схемы), api (действующий конфиг Control API).

`telemt_config` — санитизированная копия действующего конфига Control API.
При чтении и после успешного применения таблица заменяется целиком;
секреты, токены и `access.users` не сохраняются. `telemt.toml` приложением
не читается и не пишется.

5.3. Метаданные параметра — встроены в код + сидируются в config_schema
Файл internal/telemtconfig/schema.go — источник истины:

go
type Param struct {
    Key             string      // "general.me_keepalive_interval_secs"
    LabelRU         string
    DescriptionRU   string      // подсказка при наведении
    GroupRU         string
    Type            ParamType   // bool/int/float/string/enum/array/map/duration/path
    Default         any
    Min, Max, Step  *float64
    EnumValues      []string
    Advanced        bool
    RequiresRestart bool
    Dangerous       bool
    DependsOn       []DependsOn
}
При миграции — сидирование в config_schema (idempotent upsert по key).

При старте — сверка: новые ключи добавляются; удалённые помечаются deprecated, не удаляются (история).

Покрытие: все ключи из эталонного telemt.toml обязательны; CI-тест проверяет, что для каждого ключа есть запись в схеме (иначе — падение сборки).

docs/TELEMT_CONFIG.md генерируется из схемы (ключ, русское название, описание, тип, default, требует ли рестарта).

5.4. UI «Конфигурация telemt»
Группы (русские):
«Общие», «Режимы», «Телеметрия», «Ссылки», «Логирование», «Сеть», «Сервер», «Control API», «Conntrack», «Web (маскировка)», «Лимиты web», «Отладка web», «Таймауты web», «Таймауты», «Цензура/маскировка TLS», «TLS fetch», «Доступ и пользователи», «Переопределения DC», «Прочее» (upstreams, show_link, dc_overrides).

Функциональность:

Поля с подсказкой при наведении (Tooltip Gravity UI, текст DescriptionRU).

«Дополнительные» параметры — сворачиваемые (Advanced).

Поиск по ключу и русскому названию.

Показ источника значения (default/UI/file) + «Сбросить к default».

Валидация на клиенте и сервере; ошибки — инлайн с русским текстом.

«Показать diff» перед сохранением.

История изменений (telemt_config_history) с откатом.

dangerous — подтверждение; depends_on — условное отображение.

5.5. Применение и перезапуск
Сохранение → запись в БД (source=ui).

Генерация telemt.toml из БД атомарно (temp + rename).

Применение:

если ни один изменённый ключ не требует перезапуска — reload через Control API, без рестарта;

если требует — перезапуск контейнера telemt (см. §6), с подтверждением в UI («Потребуется перезапуск telemt, соединения прервутся») и индикатором прогресса.

Аудит: telemt.config.update, telemt.config.restart.

Откат: из истории — применить предыдущую версию (тот же механизм).

5.6. access.users и секреты — управление в UI
Пользователи telemt создаются/переименовываются/удаляются в UI; секрет генерируется (или задаётся), хранится в secrets/clients (AES-GCM), записывается в telemt.toml при применении.

Лимиты (user_max_tcp_conns, user_expirations, user_data_quota, user_rate_limits, user_source_deny, user_max_unique_ips, user_enabled, user_ad_tags) — в карточке клиента, синхронизируются с telemt.toml при сохранении.

При применении — diff, подтверждение, аудит telemt.users.update.

Секреты никогда не пишутся в логи и не хранятся в открытом виде; показ секрета — только admin, по кнопке, с аудитом.

5.7. API
GET /api/telemt/config — все параметры + метаданные + источник.

GET /api/telemt/config/schema — схема (поиск/подсказки).

PUT /api/telemt/config — {changes: {key: value}, restart: bool}; ответ — diff, требует ли рестарт, результат.

GET /api/telemt/config/history, POST /api/telemt/config/rollback.

GET /api/telemt/users, PUT /api/telemt/users.

POST /api/telemt/restart — перезапуск контейнера (только admin, подтверждение, аудит).

6. Управление контейнером telemt (вариант A)
web монтирует /var/run/docker.sock (rw) и через Docker API управляет контейнером TELEMT_CONTAINER_NAME.

TELEMT_RESTART_MODE=docker (дефолт); значения docker | sidecar | watcher — на будущее, реализация A.

Безопасность:

web — non-root, cap_drop: ALL, no-new-privileges, read_only (кроме volume БД и tmpfs);

доступ к UI — только из TGADMIN_ALLOWED_CIDRS;

перезапуски — только admin, с подтверждением и аудитом telemt.config.restart;

docs/CONTAINER_CONTROL.md — явное предупреждение: доступ к docker.sock = привилегии на хосте; рекомендации (отдельный пользователь/группа, rootless Docker).

Поведение: таймаут ожидания готовности после рестарта (GET /v1/capabilities), индикатор в UI, русские ошибки; если контейнер не управляем — «требуется ручной перезапуск» с инструкцией.

7. Геолокация IP везде
7.1. Обогащение
В коллекторе (TGADMIN_COLLECT_INTERVAL) для каждого IP пишутся country_code, country_name, asn, operator в ip_geo.

LRU-кэш гео в памяти; инвалидация при изменении tgadmin_geoip_build_timestamp_seconds.

Приватные IP — метка «локальный», показываются как есть.

7.2. Точки отображения
Список клиентов — тултип «IP · страна · оператор».

Карточка → «Обзор» — таблица (IP, Страна, Оператор, Первое/последнее).

Карточка → «Устройства» — полная таблица.

Таймлайн активности — IP + страна.

Отчёт по риску — IP + страна в причинах.

Аудит — страна для actor IP.

CSV (история IP, аудит, риск) — отдельные колонки country_code, country_name, asn, operator.

Графики стран — коды и флаги.

Вебхуки — data.ip.country, data.ip.asn (аддитивно).

/metrics — метки country/asn к существующим метрикам IP.

7.3. Права
admin — полный IP + гео.

viewer — гео всегда; полный IP — по глобальному переключателю «Показывать IP роли viewer» (Настройки → Приватность, по умолчанию выкл).

GeoIpBadge (React): флаг + код + оператор в тултипе; «—» и «GeoIP не загружен» при отсутствии данных.

7.4. Тесты
Go: обогащение, CSV, метрики, права.

Frontend: GeoIpBadge, переключатель.

Playwright: страна/оператор в «Устройствах» и «Обзоре»; viewer без IP при выключенном переключателе.

8. Редизайн, русский UI, подсказки
8.1. Визуальная система
Токены темы (frontend/src/theme/tokens.ts) поверх Gravity UI: цвет (нейтраль + один акцент + семантика), типографика, spacing, радиусы, тени; 5 режимов темы; WCAG AA.

8.2. Каркас
AsideHeader (Gravity): группировка пунктов, активные состояния, бейджи (подозрительные, алерты), сохранение свёрнутости.

Единый layout страницы: заголовок + хлебные крошки + действия + контент.

8.3. Таблицы
Sticky-заголовки, плотность (compact/normal), пагинация, пустые состояния с CTA, скелетоны загрузки.

8.4. Экраны
Список клиентов: KPI-плитки (всего клиентов/трафик), компактная панель фильтров, плавающая панель массовых действий. В таблице есть столбец «Трафик сегодня» (с 00:00 по локальному времени сервера).

Карточка клиента: липкая шапка (имя, статус, метрики, ссылка/QR/перевыпуск), вкладки (Обзор/Устройства/Лимиты/Аудит) в едином стиле.

Настройки: якорная навигация, инлайн-подсказки, «грязное» состояние, sticky «Сохранить»; вкладки «Подключение», «Ссылки», «Приватность», «Конфигурация telemt».

Аудит/риск: читаемые причины, цветовые маркеры риска, экспорт.

8.5. Локализация и подсказки
Все тексты — на русском.

Подсказки при наведении (Tooltip Gravity UI) для каждого параметра конфигурации (DescriptionRU) и ключевых действий.

Архитектура мультиязычности (i18n) — задел на будущее, но текущий язык — русский.

8.6. Микро-взаимодействия и доступность
Тосты, единый ConfirmDialog, анимации 150–200 мс, prefers-reduced-motion.

Адаптив до 360px без горизонтальной прокрутки.

Фокус-стили, клавиатура, ARIA для таблиц/табов/диалогов, семантика, контраст (текст ≥ 4.5:1, интерактив ≥ 3:1).

8.7. Качество
Storybook — отдельная джоба (не блокирует merge).

Playwright-скриншоты — report-only.

9. Безопасность
Пароли — Argon2id (мин. 12 символов).

Cookie HttpOnly, Secure, SameSite=Lax; CSRF на формы; проверка Origin.

Лимит неудачных входов (10 за 15 мин), роли admin/viewer.

Секреты (токен telemt, TOTP, секреты клиентов) — AES-GCM (TGADMIN_SECRET_KEY / TGADMIN_TOTP_KEY), не логируются.

Аудит всех изменений настроек, конфига telemt, перезапусков, действий с пользователями.

Контейнер web: non-root, read_only, cap_drop: ALL, no-new-privileges, volume только БД + tmpfs; доступ к docker.sock — минимально необходимый, задокументирован.

2FA (TOTP + резервные коды + passkeys) — как в текущем проекте.

Доступ только из TGADMIN_ALLOWED_CIDRS; X-Forwarded-For — только от TGADMIN_TRUSTED_PROXIES.

10. Нефункциональные требования
Покрытие: Go ≥ 80% (API ≥ 85%), фронтенд ≥ 85% строк/инструкций.

Производительность: гео не в горячем пути UI; SQLite WAL + очередь записи.

Совместимость: URL и API стабильны в рамках v2; env — аддитивно; схема БД версионируется с автоапгрейдом.

Документация:

README.md — install.sh, онбординг, ссылки, конфиг telemt, гео, бэкап;

CHANGELOG.md;

.env.example;

docs/API.md;

docs/STORAGE.md — схема, правило «всё в SQLite», очередь записи, бэкап;

docs/CONTAINER_CONTROL.md — вариант A, безопасность docker.sock;

docs/TELEMT_CONFIG.md — генерируется из схемы (русские метаданные).

CI: go vet, go test -race, фронтенд-тесты, e2e, Storybook (отдельная джоба), скриншоты (report-only), тест покрытия схемы конфига.

11. План PR
PR-1 — Каркас + install.sh + хранилище

структура репозитория, internal/store (SQLite, очередь, WAL, метрики), compose (2 контейнера), install.sh, CI, docs/STORAGE.md.

PR-2 — Онбординг telemt + управление контейнером

экран первого входа, проверка соединения, сохранение, механизм перезапуска (§6), API, аудит, docs/CONTAINER_CONTROL.md.

PR-3 — Ссылки

link_host/link_port, автоподстановка, предпросмотр, интеграция во все генераторы, API.

PR-4 — Конфигурация telemt

internal/telemtconfig/schema.go (все ключи + русские метаданные), сидирование config_schema, CI-тест покрытия, импорт telemt.toml, UI (группы, поиск, подсказки, diff, валидация, «дополнительные», «сбросить к default»), применение (reload/рестарт), история/откат, управление access.users и лимитами, API, аудит, docs/TELEMT_CONFIG.md.

PR-5 — Гео везде

обогащение, CSV/вебхуки/метрики, GeoIpBadge, переключатель viewer.

PR-6 — Редизайн + русская локализация

токены, KPI-плитки, унификация таблиц/форм/диалогов, подсказки при наведении, адаптив, доступность.

PR-7 — Витрина + документация + релиз

Storybook, скриншоты, README/CHANGELOG/API/STORAGE/CONTAINER_CONTROL/TELEMT_CONFIG, версия (своя), проверка покрытия.

12. Критерии приёмки
Развёртывание ровно в 2 контейнерах; install.sh задаёт минимум параметров, остальное — по умолчанию; повторный запуск идемпотентен.

SQLite — единственное хранилище состояния; очередь записи (single-writer, приоритеты, батчинг), WAL, graceful shutdown; метрики БД; тесты -race и стресс.

Онбординг telemt с проверкой соединения; токен шифруется.

link_host/link_port — отдельные поля; автоподстановка (UI → env → telemt → авто); предпросмотр + QR; влияют на все ссылки.

Все параметры telemt.toml доступны в UI с русскими подсказками при наведении; схема в коде + сидирование в config_schema; CI-тест покрытия; группа «Прочее» (upstreams, show_link, dc_overrides).

Автоприменение: reload через Control API, если рестарт не нужен; иначе — перезапуск контейнера (вариант A) с подтверждением и аудитом; история/откат.

Управление access.users и лимитами из UI с синхронизацией в telemt.toml; секреты — только admin, с аудитом.

Гео везде (10 точек), CSV с отдельными колонками, вебхуки с гео, метки в /metrics, переключатель viewer, приватные IP как есть.

Редизайн: токены, KPI-плитки, унификация, подсказки, адаптив до 360px, WCAG AA, Storybook (отдельно), скриншоты (report-only).

Безопасность: Argon2id, CSRF/Origin, 2FA, аудит, non-root/cap_drop/read_only, доступ по CIDR.

Покрытие не ниже порогов; e2e зелёные; документация полная.

13. Открытые вопросы
Нет. Все решения зафиксированы:

Вопрос	Решение
Инфраструктура	2 контейнера (telemt + web), без Valkey
Хранилище	SQLite (единственное), single-writer + очередь, WAL
Механизм перезапуска telemt	Вариант A (docker.sock), TELEMT_RESTART_MODE
Метаданные конфига	В коде (schema.go) + сидирование в config_schema + CI-тест покрытия
access.users и секреты	Управление в UI, синхронизация в telemt.toml
show_link/upstreams/dc_overrides	Группа «Прочее» в UI
Секреты	TGADMIN_SECRET_KEY (AES-GCM), отдельно от TGADMIN_TOTP_KEY
Переключатель viewer	Глобальный (Настройки → Приватность), по умолчанию выкл
Миграция Valkey	Не требуется (разработка с нуля)
Версия	Своя, не привязана к upstream
