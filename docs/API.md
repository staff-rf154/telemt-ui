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

Сессия хранится в cookie `tgadmin_session` (HttpOnly, SameSite=Lax). После входа
в ответе `meResponse` приходит `csrf_token`; его нужно передавать в заголовке
`X-CSRF-Token` для всех небезопасных методов (`POST`, `PUT`, `PATCH`, `DELETE`).
Дополнительно проверяется `Origin` (должен совпадать с хостом запроса).

`meResponse`:

```json
{
  "user": { "id": "...", "username": "admin", "role": "admin", "disabled": false,
            "created_at": "2026-01-01T00:00:00Z", "last_login_at": "...", "totp_enabled": false },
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

Источники ссылок: `ui` → `env` → `telemt` → автоопределение. `preview` отдаётся
только администратору.

## telemt

| Метод | Путь | Доступ | Назначение |
| --- | --- | --- | --- |
| GET | `/api/telemt/status` | вход | `{telemt, system?, container?, container_error?}` |
| POST | `/api/telemt/restart` | admin | перезапуск контейнера, `{ok, state}` |
| GET | `/api/telemt/users` | вход | `{users: TelemtUser[]}` (IP скрыты для viewer) |
| GET | `/api/telemt/config` | вход | `{revision?, source, groups, warnings?}` |
| GET | `/api/telemt/config/schema` | вход | `{params: ConfigParam[]}` |
| PUT | `/api/telemt/config` | admin | `{changes, restart?, restart_confirmed?, dangerous_confirmed?, revision?}` |
| GET | `/api/telemt/config/history` | вход | `{history, page, page_size}` |
| POST | `/api/telemt/config/rollback` | admin | `{history_id, restart_confirmed?}` |
| GET | `/api/telemt/config/export` | вход | TOML-файл |
| POST | `/api/telemt/config/import` | admin | `{toml, apply?, restart_confirmed?}` |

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
| GET | `/api/clients` | вход | `search`, `enabled`, `sort` (`username`/`created_at`/`updated_at`/`last_seen`), `order`, `page`, `page_size` |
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
  "last_seen_at": "...", "last_ip": "203.0.113.10",
  "country_code": "DE", "country_name": "Germany", "operator": "Hetzner",
  "unique_ips": 3
}
```

## Телеметрия

| Метод | Путь | Ответ |
| --- | --- | --- |
| GET | `/api/telemetry/summary` | `{clients_total, clients_enabled, countries, foreign_clients, new_countries_24h, risk_events, traffic_in, traffic_out, traffic_total, telemt, collector?}` |
| GET | `/api/telemetry/countries` | `{countries: [{CountryCode, CountryName, Count}]}` |
| GET | `/api/telemetry/timeseries?days=30` | `{series: [{day, bytes_in, bytes_out, connections}]}` |
| GET | `/api/telemetry/map` | `{points: MapPoint[]}` (IP скрыт для viewer) |
| GET | `/api/telemetry/collector` | `{collector?, last_success_at?, last_error?, summary?, geo_available?, geo_build_time?}` |

## Аудит

Только `admin`.

| Метод | Путь | Параметры |
| --- | --- | --- |
| GET | `/api/audit` | `action`, `actor`, `target`, `from`, `to` (RFC3339), `page`, `page_size` |
| GET | `/api/audit/export.csv` | — |

Событие: `{ID, TS (unix), ActorID, ActorUsername, ActorIP, ActorCountry, Action, Target, Details}`.

## Риски

| Метод | Путь | Доступ | Тело / ответ |
| --- | --- | --- | --- |
| GET | `/api/risk/events` | вход | `{events, page, page_size}` |
| GET | `/api/risk/thresholds` | вход | `{thresholds: [{ID, Name, Value, UpdatedAt}]}` |
| PUT | `/api/risk/thresholds` | admin | `{thresholds: {"unique_ips_24h": 10, "connections_1h": 100, "traffic_24h_mb": 1024}}` |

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
`client.secret_rotated`, `telemt.config.updated`, `risk.detected`, `test`, `*`.
Пустой список событий = все события.

## Резервные копии и квоты

Только `admin`.

| Метод | Путь | Тело / ответ |
| --- | --- | --- |
| GET | `/api/backups` | `{schedule, status, quota_reset}` |
| PUT | `/api/backups` | `{enabled, interval_secs, keep}` |
| POST | `/api/backups/run` | `{ok, path, finished_at}` |
| GET | `/api/quota/reset` | `{Enabled, IntervalSecs, UpdatedAt}` |
| PUT | `/api/quota/reset` | `{enabled, interval_secs}` |
| POST | `/api/quota/reset/run` | `{results: [{id, username, ok, error?}]}` |

## Прочее

| Метод | Путь | Ответ |
| --- | --- | --- |
| GET | `/api/version` | `{version}` |
| GET | `/metrics` | Prometheus (если включён) |
| GET | `/healthz` | `ok` |

## Особенности JSON

Часть DTO отдаётся с заглавными ключами, потому что структуры объявлены без
json-тегов: `LinkSettings` (`Host`, `Port`, `Source`), `ConfigHistoryEntry`,
`CountryCount`, `TrafficDaily`, `TrafficTotals`, `RiskThreshold`, `AuditEvent`,
`WebhookLog`, `BackupSchedule`, `BackupStatus`, `QuotaResetSchedule`,
`ContainerState`. Остальные DTO — `snake_case`.
