# REST API telemt-ui

Базовый префикс: `/api`. Все ответы — JSON (`Content-Type: application/json`), кроме
`/api/clients/export.csv`, `/api/audit/export.csv` и `/api/telemt/config/export`
(текст/CSV). Ошибки:

```json
{
  "error": "Проверьте поля",
  "code": "validation",
  "fields": { "username": "Имя: 1–64 символа..." },
  "restart_required": true,
  "paths": ["general.links.public_host"],
  "dangerous_required": true
}
```

Коды: `bad_request`, `validation`, `unauthorized`, `csrf`, `origin`, `forbidden`,
`ip_denied`, `disabled`, `not_found`, `conflict`, `exists`, `rate_limited`,
`restart_required`, `dangerous_confirmed_required`, `telemt_unavailable`,
`backup_failed`, `webhook_failed`, `internal`.

## Аутентификация и CSRF

Сессия хранится в cookie `telemt_ui_session` (HttpOnly, SameSite=Lax). После входа
в ответе `meResponse` приходит `csrf_token`; его нужно передавать в заголовке
`X-CSRF-Token` для всех небезопасных методов (`POST`, `PUT`, `PATCH`, `DELETE`).
Дополнительно проверяется `Origin` (должен совпадать с хостом запроса).

`meResponse`:

```json
{
  "user": { "id": "...", "username": "admin", "role": "admin", "disabled": false,
            "created_at": "2026-01-01T00:00:00Z", "last_login_at": "...",
            "last_ip": "203.0.113.10", "totp_enabled": false },
  "csrf_token": "...",
  "onboarding_required": false,
  "totp_enabled": false,
  "viewer_show_ip": true,
  "telemt_configured": true
}
```

### Эндпоинты

| Метод | Путь | Доступ | Назначение |
| --- | --- | --- | --- |
| GET | `/api/auth/status` | публично | `{setup_required, authenticated, user?, csrf_token?}` |
| POST | `/api/auth/setup` | публично (первый запуск) | `{username, password}` → `meResponse` (201) |
| POST | `/api/auth/login` | публично | `{username, password, totp_code?}` → `meResponse`; при 2FA без кода — 401 `totp_required` |
| POST | `/api/auth/logout` | вход | `{ok: true}` |
| GET | `/api/auth/me` | вход | `meResponse` |
| GET | `/api/auth/sessions` | вход | `{sessions: Session[]}` — активные сессии текущего пользователя |
| POST | `/api/auth/password` | вход | `{current_password, new_password}` |
| GET | `/api/auth/totp` | вход | `{enabled, confirmed_at?}` |
| POST | `/api/auth/totp/setup` | вход | `{secret, otpauth_url, recovery_codes[]}` |
| POST | `/api/auth/totp/enable` | вход | `{code}` |
| POST | `/api/auth/totp/disable` | вход | `{password}` |

## Пользователи панели

Только `admin`.

| Метод | Путь | Тело | Ответ |
| --- | --- | --- | --- |
| GET | `/api/users` | — | `{users: User[]}` |
| POST | `/api/users` | `{username, password, role}` | `User` (201) |
| PUT | `/api/users/{id}` | `{role?, disabled?}` | `User` |
| DELETE | `/api/users/{id}` | — | `{ok: true}` |
| POST | `/api/users/{id}/password` | `{password}` | `{ok: true}` |
| GET | `/api/users/{id}/sessions` | — | `{sessions: Session[]}` — активные сессии пользователя |

`User` дополнительно содержит `last_ip` — IP последнего успешного входа.

`Session`:

```json
{
  "id": "...", "ip": "203.0.113.10", "user_agent": "Mozilla/5.0 ...",
  "created_at": "...", "last_seen_at": "...", "expires_at": "...",
  "current": true
}
```

IP берётся из `RemoteAddr`. Если запрос пришёл с доверенного прокси из
`TELEMT_UI_TRUSTED_PROXIES` (CIDR-список), используется первый адрес
`X-Forwarded-For`. При прямом доступе на порт панели дополнительная
настройка не нужна.

Нельзя удалить себя, отключить/понизить или удалить последнего администратора
(409 `last_admin` / `self_delete`).

## Настройки

| Метод | Путь | Доступ | Тело / ответ |
| --- | --- | --- | --- |
| GET | `/api/settings/telemt` | вход | `TelemtStatus` |
| PUT | `/api/settings/telemt` | admin | `{api_url, token}` → `TelemtStatus` |
| POST | `/api/settings/telemt/check` | admin | `{api_url, token}` → `{connected, version?, error?, capabilities?}` |
| GET | `/api/settings/links` | вход | `{ui, env, telemt, effective, preview?}` (ключи с заглавной: `Host`, `Port`, `Source`) |
| PUT | `/api/settings/links` | admin | `{host, port}` → `LinkSettingsResponse` |
| GET | `/api/settings/privacy` | вход | `{viewer_show_ip}` |
| PUT | `/api/settings/privacy` | admin | `{viewer_show_ip}` |
| GET | `/api/settings/tls` | вход | `{mode, cert_path, key_path, source, cert?}` |
| PUT | `/api/settings/tls` | admin | `{mode}` → `{ok, restart_required, settings}` |
| POST | `/api/settings/tls/upload` | admin | multipart `cert`, `key` → `{ok, restart_required, settings}` |
| GET | `/api/settings/geoip` | вход | `{available, build_time?, city, asn, update?}` — статус баз GeoIP и автообновления |
| PUT | `/api/settings/geoip/update` | admin | `{source, fallback_source?, interval_seconds}` → `{ok, settings}` — источник, резервный URL и интервал (0 — выключено); хранится в БД и применяется без перезапуска |
| POST | `/api/settings/geoip/check` | admin | → `{ok, error?, settings}` — ручная проверка обновлений GeoIP |
| POST | `/api/settings/geoip/upload` | admin | multipart `kind=city\|asn`, `file` (`.mmdb`, до 300 МиБ) → `{ok, kind, database_type, enriched, settings, warning?}` |
| GET | `/api/map/points` | вход | `?client_id=&days=30` → `{points, clients, total, truncated, days, client_id?}` |
| GET | `/api/map/address` | вход | `?lat=&lon=` → `{address, street?, house?, city?, country?}` — обратное геокодирование (Nominatim, кеш) |

`mode` для TLS: `selfsigned`, `custom` (панель всегда работает только по HTTPS, `none` отклоняется с 400). Режим из БД важнее env
(`TELEMT_UI_TLS_CERT/KEY`); `cert` — subject/issuer/SAN/сроки/fingerprint.
Смена режима и загрузка вызывают перезапуск панели.

GeoIP: `city` и `asn` в статусе — `{loaded, path, size, updated_at?, database_type?, source?}`,
где `source` — `uploaded`, `auto`, `env`, `bundled` или `custom`.
Приоритет путей: ручная загрузка в `TELEMT_UI_GEOIP_DIR` (для City —
combined `GeoLite2-City.mmdb`), затем split-базы sapics
`GeoIPDir/auto/GeoLite2-City-IPv4.mmdb` + `GeoLite2-City-IPv6.mmdb` и
`GeoLite2-ASN.mmdb` (с откатом на legacy combined `GeoLite2-City.mmdb`),
затем `TELEMT_UI_GEOIP_CITY/ASN`, затем встроенные базы из
`TELEMT_UI_GEOIP_BUNDLED_DIR` (`/usr/share/telemt-ui/geoip` в образе).
Загруженный файл проверяется maxminddb, атомарно заменяется в
`TELEMT_UI_GEOIP_DIR` (по умолчанию `/var/lib/telemt-ui/geoip`), резолвер
перезагружается сразу, а накопленные строки `ip_history` обогащаются
(`enriched` — число обновлённых IP); перезапуск панели не требуется.
`update` — `{enabled, interval_seconds, source, fallback_source?, last_checked?, last_success?, last_error?, city_version?, asn_version?}`:
фоновый updater периодически (по умолчанию 24h, `0` — выключить) проверяет
`geolite2-city-ipv4.mmdb`, `geolite2-city-ipv6.mmdb` и `geolite2-asn.mmdb`
из настроенного источника (по умолчанию sapics/ip-location-db;
`TELEMT_UI_GEOIP_UPDATE_URL`, fallback `TELEMT_UI_GEOIP_UPDATE_FALLBACK_URL`,
интервал `TELEMT_UI_GEOIP_UPDATE_INTERVAL`), скачивает изменившиеся файлы,
валидирует mmdb, атомарно сохраняет в `GeoIPDir/auto`, перезагружает резолвер
и обогащает историю; при ошибке предыдущие базы остаются активными.
Настройки из UI (`PUT /api/settings/geoip/update`) сохраняются в БД и важнее
env; смена источника, резервного URL или интервала перестраивает фоновый цикл
без перезапуска панели. При смене источника базы перекачиваются заново.
`POST /api/settings/geoip/check` запускает проверку вручную (в том числе при
выключенном расписании) и возвращает `ok`, `error?` и обновлённый `settings`.
`city_version` — версии City (для split-баз через `+`).
`GET /api/map/points` возвращает точки с координатами, клиентов для фильтра,
`active` по live-статистике telemt; `days=0` — всё время, максимум 5000 точек
(`truncated`). Без `client_id` возвращается по одной последней точке на
клиента за период (по `last_seen DESC`, затем `username`), `total` — число
таких точек; с `client_id` возвращается вся история подключений клиента,
отсортированная по `first_seen ASC` (для линии последовательности). Для
viewer без права показа IP поля `ip`/`ip_hidden` скрывают адрес. Поля точки:
`client_id`, `username`, `ip?`, `ip_hidden?`, `country_code?`, `country_name?`,
`city?`, `asn?`, `operator?`, `latitude`, `longitude`, `first_seen`,
`last_seen`, `active`.
Сети `10.54.0.0/16` и `172.54.0.0/16` считаются локальными: страна
«Локальный», город «Новосибирск», координаты Новосибирска.
`GET /api/map/address` возвращает улицу и дом по координатам через
Nominatim (`format=jsonv2`, `zoom=18`, `addressdetails=1`), кешируя ответы
в памяти; при недоступности upstream — 502 `geocode_failed`.

Источники ссылок: `ui` → `env` → `telemt` → автоопределение. `preview` отдаётся
только администратору.

## telemt

| Метод | Путь | Доступ | Назначение |
| --- | --- | --- | --- |
| GET | `/api/telemt/status` | вход | `{telemt, system?, container?, container_error?}` |
| POST | `/api/telemt/restart` | admin | перезапуск контейнера, `{ok, state}` |
| GET | `/api/telemt/users` | вход | `{users: TelemtUser[]}` (IP скрыты для viewer) |
| GET | `/api/telemt/config` | вход | `{revision?, source: "api", groups, warnings?}` |
| GET | `/api/telemt/config/schema` | вход | `{params: ConfigParam[]}` |
| PUT | `/api/telemt/config` | admin | `{changes, restart?, restart_confirmed?, dangerous_confirmed?, revision?}` |
| GET | `/api/telemt/config/history` | вход | `{history, page, page_size}` |
| POST | `/api/telemt/config/rollback` | admin | `{history_id, restart_confirmed?}` |
| GET | `/api/telemt/config/export` | вход | TOML-файл (собирается из ответа Control API) |
| POST | `/api/telemt/config/import` | admin | `{toml, apply?, restart_confirmed?}` |

Чтение, запись, экспорт и импорт конфигурации идут только через Control API
telemt. При отсутствии или недоступности API возвращается 503
`{code: "telemt_unavailable"}`. `telemt.toml` не читается и не изменяется;
в `telemt_config` сохраняется санитизированная копия действующего конфига
(без паролей, токенов и `access.users`).

Применение конфигурации:

1. `PUT` с `changes` (плоские ключи вида `general.links.public_host`).
2. Если нужен перезапуск — 409 `{code: "restart_required", paths}`; повторить с
   `restart_confirmed: true`.
3. Если есть опасные параметры — 409 `{code: "dangerous_confirmed_required"}`;
   повторить с `dangerous_confirmed: true`.
4. Успех: `{applied, restart_required, revision?, changed_paths?, warnings?, history_id?}`.

## Клиенты

| Метод | Путь | Доступ | Назначение |
| --- | --- | --- | --- |
| GET | `/api/clients` | вход | `search`, `enabled`, `sort` (`username`/`enabled`/`traffic_today`/`traffic_total`/`last_seen`/`unique_ips`/`active_unique_ips`/`current_connections`/`quota`/`created_at`/`updated_at`), `order` (`asc`/`desc`), `page`, `page_size`; ответ `{clients, total, page, page_size, clients_total, clients_enabled, traffic_total, traffic_today_total}` |
| POST | `/api/clients` | admin | `{username, secret?, enabled?, ad_tag?, expires_at?, note?, limits?, trusted?}` |
| GET | `/api/clients/{id}` | вход | `Client` |
| PUT | `/api/clients/{id}` | admin | частичное обновление, `expires_at: ""` очищает дату |
| DELETE | `/api/clients/{id}` | admin | удаление |
| POST | `/api/clients/{id}/enable` | admin | включить |
| POST | `/api/clients/{id}/disable` | admin | отключить |
| POST | `/api/clients/{id}/reset-quota` | admin | сбросить квоту |
| POST | `/api/clients/{id}/rotate` | admin | `{secret, link}` |
| GET | `/api/clients/{id}/secret` | admin | `{secret}` |
| GET | `/api/clients/{id}/link` | admin | `{link}` |
| GET | `/api/clients/{id}/ips` | вход | `{ips, page, page_size}` |
| GET | `/api/clients/{id}/traffic?days=30` | вход | `{totals, daily}` (ключи `BytesIn`, `BytesOut`, `Day`) |
| GET | `/api/clients/{id}/audit` | вход | `{events, total}` |
| POST | `/api/clients/bulk` | admin | `{ids[], action}`; action: `enable`, `disable`, `delete`, `reset_quota`, `rotate` |
| POST | `/api/clients/import` | admin | импорт CSV/JSON, upsert по `username` |
| GET | `/api/clients/export.csv` | admin | CSV с гео и лимитами |

`Client`:

```json
{
  "id": "...", "username": "client_01", "enabled": true,
  "ad_tag": "", "expires_at": "2026-12-31T00:00:00Z", "note": "",
  "created_at": "...", "updated_at": "...", "secret_set": true,
  "limits": { "max_tcp_conns": null, "max_unique_ips": null, "data_quota_bytes": null,
              "rate_limit_up_bps": null, "rate_limit_down_bps": null },
  "trusted": [], "quota": { "period_start": "...", "used_bytes": 0 },
  "first_seen_at": "...", "last_seen_at": "...", "last_ip": "203.0.113.10",
  "country_code": "DE", "country_name": "Germany", "operator": "Hetzner",
  "unique_ips": 3, "traffic_today": 1048576, "traffic_total": 1073741824,
  "current_connections": 2, "active_unique_ips": 1, "active_ips": ["203.0.113.10"]
}
```

`first_seen_at` и `last_seen_at` — первое и последнее появление IP в
`ip_history` (период активности клиента). `unique_ips` — число уникальных IP
(`COUNT(DISTINCT ip)`), при этом каждое новое соединение с тем же IP хранится
отдельной строкой `ip_history`.

`traffic_today` — сумма `bytes_in + bytes_out` клиента за текущие сутки с 00:00
по локальному времени сервера (из `traffic_daily`).

`traffic_total` — сумма `bytes_in + bytes_out` клиента за всё время (из
`traffic_totals`). В ответе `GET /api/clients` поле `traffic_today_total` —
общая сумма `traffic_daily` за текущие сутки по всем клиентам.

Сортировка `GET /api/clients`: `username`, `enabled`, `traffic_today`,
`traffic_total`, `last_seen`, `unique_ips`, `quota`, `created_at`,
`updated_at` — в SQL; `active_unique_ips` и `current_connections` — по live
статистике telemt (`ListUsers`) с последующей пагинацией. При равенстве
значений порядок стабилизируется по `username`.

`current_connections` и `active_unique_ips` — live-значения из telemt Control API
(`ListUsers`); если Control API недоступен, возвращается `null`. `active_ips` —
список активных IP, не отдаётся viewer при выключенном показе IP.

`GET /api/clients/{id}/ips` возвращает каждое соединение отдельной записью
(включая повторные соединения с тем же IP) с полями `id`, `first_seen`,
`last_seen` и геоданными. Поле `active` (`true`, если IP входит в
`ActiveUniqueIPList` telemt) выставляется только у последней по времени
записи для этого IP; у более ранних строк того же IP — `false`. Для viewer
при выключенном показе IP поля `ip` и `active` не возвращаются.

### Импорт клиентов

`POST /api/clients/import` принимает `multipart/form-data` с полем `file`,
`text/csv` или `application/json`. Существующие `username` обновляются
(upsert), остальные создаются; ошибки по строкам не прерывают импорт.

CSV-формат совместим с `/api/clients/export.csv`: обязательна колонка
`username`, читаются `secret`, `enabled`, `expires_at`, `note`, `ad_tag`,
`max_tcp_conns`, `max_unique_ips`, `data_quota_bytes`, `rate_limit_up_bps`,
`rate_limit_down_bps`; служебные колонки (`link`, `last_ip`, `country`,
`operator`, `unique_ips`) игнорируются. Пустой `secret` сохраняет секрет
существующего клиента, при создании — генерируется.

JSON — массив клиентов или `{"clients": [...]}` с полями как у
`POST /api/clients` (`username`, `secret`, `enabled`, `ad_tag`,
`expires_at`, `note`, `limits`, `trusted`). Отсутствующие поля при
обновлении сохраняют текущие значения.

Ответ:

```json
{
  "total": 3, "created": 2, "updated": 1, "failed": 0,
  "results": [
    { "row": 1, "username": "client_01", "status": "created" },
    { "row": 2, "username": "client_02", "status": "updated" }
  ]
}
```

При наличии ошибок строка получает `"status": "failed"` и `error` с причиной.


## Спонсоры

| Метод | Путь | Доступ | Назначение |
| --- | --- | --- | --- |
| GET | `/api/sponsors` | вход | `{sponsors: Sponsor[]}` |
| POST | `/api/sponsors` | admin | `{name, ad_tag, channel, enabled}` |
| PUT | `/api/sponsors/{id}` | admin | `{name, ad_tag, channel, enabled}` |
| DELETE | `/api/sponsors/{id}` | admin | удаление (каскадом назначения и показы) |
| GET | `/api/sponsors/settings` | вход | настройки ротации |
| PUT | `/api/sponsors/settings` | admin | `{enabled, interval_secs, global_ad_tag, use_middle_proxy, apply_to_telemt}` |
| POST | `/api/sponsors/rotate` | admin | ручная ротация |
| GET | `/api/sponsors/assignments` | вход | `{assignments: [...]}` |
| GET | `/api/sponsors/impressions?day=YYYY-MM-DD` | вход | `{impressions: [...]}` |
| GET | `/api/sponsors/stats?day=YYYY-MM-DD` | вход | KPI и разбивка по спонсорам |

Создание включённого спонсора и включение/смена `ad_tag` существующего сразу
применяют тег всем клиентам (`access.user_ad_tags`) и заменяют активные
назначения. Если в настройках `apply_to_telemt=true`, дополнительно патчатся
`general.ad_tag` и `general.use_middle_proxy`.

Ответ `POST`/`PUT` — `Sponsor`; при авто-применении добавляется объект `apply`:

```json
{
  "id": "...", "name": "Рекламодатель", "ad_tag": "00112233445566778899aabbccddeeff",
  "channel": "@channel", "enabled": true,
  "apply": {
    "applied": 9, "assignments": 9, "global_applied": true,
    "restart_required": false, "warnings": [], "errors": []
  }
}
```

`applied` — сколько клиентов обновлено в telemt, `assignments` — сколько
назначений сохранено в БД. Ошибки telemt не отменяют сохранение спонсора и
возвращаются в `warnings`/`errors`.

Привязка канала в `@MTProxybot` выполняется вручную: у бота нет API. Web
показывает хост, порт, secret, канал и `ad_tag` для копирования в бота.

## Аудит

Только `admin`.

| Метод | Путь | Параметры |
| --- | --- | --- |
| GET | `/api/audit` | `action`, `actor`, `target`, `from`, `to` (RFC3339), `page`, `page_size` |
| GET | `/api/audit/export.csv` | — |

Событие: `{ID, TS (unix), ActorID, ActorUsername, ActorIP, ActorCountry, Action, Target, Details}`.

## Вебхуки

Только `admin`.

| Метод | Путь | Тело |
| --- | --- | --- |
| GET | `/api/webhooks` | — → `{endpoints}` |
| POST | `/api/webhooks` | `{url, secret?, enabled?, events?}` → `{endpoint, secret}` (201) |
| PUT | `/api/webhooks/{id}` | `{url?, secret?, enabled?, events?}` |
| DELETE | `/api/webhooks/{id}` | — |
| POST | `/api/webhooks/{id}/test` | — |
| GET | `/api/webhooks/log` | `page`, `page_size` |

События: `client.created`, `client.updated`, `client.deleted`,
`client.secret_rotated`, `telemt.config.updated`, `test`, `*`.
Пустой список событий = все события.

### Пример вебхука

Получатель — любой HTTP-endpoint, принимающий `POST` с JSON-телом и
отвечающий кодом `2xx`. Тело запроса:

```json
{
  "event": "client.created",
  "ts": "2026-12-03T12:00:00Z",
  "data": { "id": "cl_123", "username": "alice" }
}
```

Заголовки запроса:

```http
POST /hooks/telemt HTTP/1.1
Content-Type: application/json
User-Agent: telemt-ui/webhook
X-Telemt-Ui-Signature: sha256=<hex>
```

`X-Telemt-Ui-Signature` присутствует, если у endpoint'а задан секрет.
Подпись — `HMAC-SHA256` от сырого тела запроса с секретом вебхука,
в hex-кодировке, с префиксом `sha256=`. Для совместимости со старыми
получателями тот же заголовок дублируется как `X-Tgadmin-Signature`.

Проверка подписи (Node.js / Express):

```js
import crypto from 'node:crypto';

app.post('/hooks/telemt', express.raw({ type: 'application/json' }), (req, res) => {
  const expected = 'sha256=' + crypto
    .createHmac('sha256', process.env.WEBHOOK_SECRET)
    .update(req.body)
    .digest('hex');
  const actual = req.get('X-Telemt-Ui-Signature') ?? '';
  const ok = actual.length === expected.length &&
    crypto.timingSafeEqual(Buffer.from(actual), Buffer.from(expected));
  if (!ok) return res.status(401).send('bad signature');

  const event = JSON.parse(req.body.toString('utf8'));
  console.log(event.event, event.data);
  res.status(200).send('ok');
});
```

Проверка подписи (Python / Flask):

```python
import hashlib, hmac, os
from flask import Flask, request, abort

app = Flask(__name__)
SECRET = os.environ["WEBHOOK_SECRET"].encode()

@app.post("/hooks/telemt")
def hook():
    body = request.get_data()
    expected = "sha256=" + hmac.new(
        SECRET, body, hashlib.sha256
    ).hexdigest()
    if not hmac.compare_digest(expected, request.headers.get("X-Telemt-Ui-Signature", "")):
        abort(401)
    return "", 200
```

Доставка: запросы уходят из очереди не реже одного раза в 10 секунд.
При сетевой ошибке или ответе не-`2xx` выполняется до 5 попыток с паузами
60, 120, 240 и 480 секунд; после этого доставка помечается как `failed`.
Результат каждой попытки виден в `GET /api/webhooks/log`.

## Резервные копии и квоты

Только `admin`.

| Метод | Путь | Тело / ответ |
| --- | --- | --- |
| GET | `/api/backups` | `{schedule, status, quota_reset, files: [{name, size, modified_at}]}` |
| PUT | `/api/backups` | `{enabled, interval_secs, keep}` |
| POST | `/api/backups/run` | `{ok, path, finished_at}` |
| GET | `/api/backups/download?name=...` | файл `.db` как attachment |
| POST | `/api/backups/restore` | `{name}` → `{ok, restart_required}` |
| POST | `/api/backups/upload` | multipart, поле `file` → `{ok, restart_required, path}` |
| GET | `/api/quota/reset` | `{Enabled, IntervalSecs, UpdatedAt}` |
| PUT | `/api/quota/reset` | `{enabled, interval_secs}` |
| POST | `/api/quota/reset/run` | `{results: [{id, username, ok, error?}]}` |

Восстановление проверяет файл через `PRAGMA integrity_check` и номер
схемы, затем перезапускает web. Текущая база сохраняется рядом как
`<DBPath>.pre-restore-<время>`; при старте бэкап подменяет файл БД.

Каждая копия хранится в отдельном каталоге `<метка>/<файл>.db`. Поле
`name` в списке, скачивании и восстановлении — путь относительно
каталога бэкапов (например `telemt-ui-20261207-092240/telemt-ui-20261207-092240.db`).
Старые `.db` из корня каталога при старте переносятся в одноимённые
каталоги. Лимит `keep` удаляет старейшие копии целиком, вместе с их
каталогами.

## Прочее

| Метод | Путь | Ответ |
| --- | --- | --- |
| GET | `/api/version` | `{version}` |
| GET | `/metrics` | Prometheus (если включён) |
| GET | `/healthz` | `ok` |

## Особенности JSON

Часть DTO отдаётся с заглавными ключами, потому что структуры объявлены без
json-тегов: `LinkSettings` (`Host`, `Port`, `Source`), `ConfigHistoryEntry`,
`TrafficDaily`, `TrafficTotals`, `AuditEvent`,
`WebhookLog`, `BackupSchedule`, `BackupStatus`, `QuotaResetSchedule`,
`ContainerState`. Остальные DTO — `snake_case`.
