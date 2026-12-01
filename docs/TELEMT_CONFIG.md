# Конфигурация telemt

Справочник сгенерирован из схемы `internal/telemtconfig/schema.go`.
Перегенерировать: `go run ./hack/gen-config-docs docs/TELEMT_CONFIG.md`.

Всего параметров: **474**.

## Содержание

- [Доступ и пользователи](#доступ-и-пользователи) — 34
- [Цензура/маскировка TLS](#цензурамаскировка-tls) — 35
- [TLS fetch](#tls-fetch) — 8
- [Переопределения DC](#переопределения-dc) — 2
- [Прочее](#прочее) — 19
- [Общие](#общие) — 147
- [Ссылки](#ссылки) — 4
- [Режимы](#режимы) — 4
- [Телеметрия](#телеметрия) — 4
- [Логирование](#логирование) — 7
- [Сеть](#сеть) — 11
- [Сервер](#сервер) — 38
- [Control API](#control-api) — 14
- [Conntrack](#conntrack) — 9
- [Таймауты](#таймауты) — 11
- [Web (маскировка)](#web-маскировка) — 34
- [Отладка web](#отладка-web) — 12
- [Лимиты web](#лимиты-web) — 55
- [Таймауты web](#таймауты-web) — 26

## Доступ и пользователи

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `access` | User authentication secrets and admission policy. | User authentication secrets and admission policy. | `map` | `—` | только чтение |
| `access.cidr_rate_limits` | Лимиты скорости для подсетей источников, применяются поверх пользовательских ограничений. | Лимиты скорости для подсетей источников, применяются поверх пользовательских ограничений. Explicit CIDR-правила используют longest-prefix-wins и имеют приоритет над auto-template. Auto-template создают bucket’ы лениво по matched source subnet: `*4/N` для IPv4, `*6/N` для IPv6, а `*/N` является dual-stack shorthand, где IPv4 использует `/N`, а IPv6 — `/(N * 4)`. | `map` | `{}` | только чтение |
| `access.cidr_rate_limits.{cidr}` | Configuration value for access.cidr_rate_limits.{cidr}. | Configuration value for access.cidr_rate_limits.{cidr}. | `map` | `—` | только чтение |
| `access.cidr_rate_limits.{cidr}.down_bps` | Download limit in bits-per-second within `0..=100_000_000_000`; | Download limit in bits-per-second within `0..=100_000_000_000`; `0` means unlimited. | `int` | `—` | только чтение |
| `access.cidr_rate_limits.{cidr}.up_bps` | Upload limit in bits-per-second within `0..=100_000_000_000`; | Upload limit in bits-per-second within `0..=100_000_000_000`; `0` means unlimited. | `int` | `—` | только чтение |
| `access.ignore_time_skew` | Отключает проверку расхождения | Отключает проверку расхождения (смещения) времени между клиентом и сервером в валидации защиты от повторной отправки (replay) | `bool` | `false` | только чтение |
| `access.replay_check_len` | Количество последних сообщений/запросов, которое система запоминает, чтобы не допустить… | Количество последних сообщений/запросов, которое система запоминает, чтобы не допустить их повторной отправки (replay). | `int` | `65536` | только чтение |
| `access.replay_window_secs` | Как долго система "помнит" уже обработанные запросы, чтобы не принять их повторно | Как долго система "помнит" уже обработанные запросы, чтобы не принять их повторно (в секундах). | `int` | `120` | только чтение |
| `access.user_ad_tags` | Переопределение рекламного тега спонсируемого канала для каждого пользователя. | Переопределение рекламного тега спонсируемого канала для каждого пользователя. Когда у пользователя есть запись здесь, она имеет приоритет над `general.ad_tag`. | `map` | `{}` | только чтение |
| `access.user_ad_tags.{username}` | Configuration value for access.user_ad_tags.{username}. | Configuration value for access.user_ad_tags.{username}. | `string` | `—` | только чтение |
| `access.user_data_quota` | Квота трафика на пользователя в байтах. | Квота трафика на пользователя в байтах. | `map` | `{}` | только чтение |
| `access.user_data_quota.{username}` | Configuration value for access.user_data_quota.{username}. | Configuration value for access.user_data_quota.{username}. | `int` | `—` | только чтение |
| `access.user_enabled` | Необязательные per-user overrides. | Необязательные per-user overrides. Пользователь без записи включён. `false` запрещает новые sessions; `true` допустим, но эквивалентен удалению override. API enable удаляет override, а disable записывает `false`. | `map` | `{}` | только чтение |
| `access.user_enabled.{username}` | Configuration value for access.user_enabled.{username}. | Configuration value for access.user_enabled.{username}. | `bool` | `—` | только чтение |
| `access.user_expirations` | Временные метки истечения срока действия учетной записи пользователя | Временные метки истечения срока действия учетной записи пользователя (UTC). | `map` | `{}` | только чтение |
| `access.user_expirations.{username}` | Configuration value for access.user_expirations.{username}. | Configuration value for access.user_expirations.{username}. | `string` | `—` | только чтение |
| `access.user_max_tcp_conns` | Максимальное количество одновременных TCP-соединений для каждого пользователя. | Максимальное количество одновременных TCP-соединений для каждого пользователя. | `map` | `{}` | только чтение |
| `access.user_max_tcp_conns.{username}` | Configuration value for access.user_max_tcp_conns.{username}. | Configuration value for access.user_max_tcp_conns.{username}. | `int` | `—` | только чтение |
| `access.user_max_tcp_conns_global_each` | Глобальное максимальное количество одновременных TCP-соединений для каждого пользовател… | Глобальное максимальное количество одновременных TCP-соединений для каждого пользователя, применяется, когда у пользователя **нет** записи в `[access.user_max_tcp_conns]` (отсутствующее или равное `0` значения подпадают под это условие). Ограничения на пользователя, превышающие `0` в параметре `user_max_tcp_conns`, имеют приоритет. | `int` | `0` | только чтение |
| `access.user_max_unique_ips` | Ограничение на количество уникальных IP-адресов, с которых выполняется подключение, для… | Ограничение на количество уникальных IP-адресов, с которых выполняется подключение, для каждого пользователя. | `map` | `{}` | только чтение |
| `access.user_max_unique_ips.{username}` | Configuration value for access.user_max_unique_ips.{username}. | Configuration value for access.user_max_unique_ips.{username}. | `int` | `—` | только чтение |
| `access.user_max_unique_ips_global_each` | Глобальный лимит на количество уникальных IP-адресов, с которых выполняется подключение… | Глобальный лимит на количество уникальных IP-адресов, с которых выполняется подключение, для каждого пользователя, когда у пользователя нет индивидуального переопределения в `[access.user_max_unique_ips]`. | `int` | `0` | только чтение |
| `access.user_max_unique_ips_mode` | Режим учета лимита уникальных IP-адресов. | Режим учета лимита уникальных IP-адресов. | `enum` | `"active_window"` | только чтение |
| `access.user_max_unique_ips_window_secs` | Размер временного окна | Размер временного окна (в секундах), используемого режимами учёта уникальных IP, которые работают с ограничением по времени (значения `"time_window"` и `"combined"`). | `int` | `30` | только чтение |
| `access.user_quota_periods` | Необязательный UTC-календарь периодов квоты для пользователей с положительной квотой тр… | Необязательный UTC-календарь периодов квоты для пользователей с положительной квотой трафика. | `map` | `{}` | только чтение |
| `access.user_quota_periods.{username}` | Configuration value for access.user_quota_periods.{username}. | Configuration value for access.user_quota_periods.{username}. | `enum` | `—` | только чтение |
| `access.user_rate_limits` | Персональные лимиты скорости по пользователям в битах/сек для отправки | Персональные лимиты скорости по пользователям в битах/сек для отправки (`up_bps`) и получения (`down_bps`). | `map` | `{}` | только чтение |
| `access.user_rate_limits.{username}` | Configuration value for access.user_rate_limits.{username}. | Configuration value for access.user_rate_limits.{username}. | `map` | `—` | только чтение |
| `access.user_rate_limits.{username}.down_bps` | Download limit in bits-per-second within `0..=100_000_000_000`; | Download limit in bits-per-second within `0..=100_000_000_000`; `0` means unlimited. | `int` | `—` | только чтение |
| `access.user_rate_limits.{username}.up_bps` | Upload limit in bits-per-second within `0..=100_000_000_000`; | Upload limit in bits-per-second within `0..=100_000_000_000`; `0` means unlimited. | `int` | `—` | только чтение |
| `access.user_source_deny` | Deny-list исходных IP/CIDR для конкретного пользователя, применяемый **после успешной а… | Deny-list исходных IP/CIDR для конкретного пользователя, применяемый **после успешной аутентификации** в TLS- и MTProto-handshake путях. Совпавший source IP отклоняется тем же fail-closed путём, что и невалидная аутентификация. | `map` | `{}` | только чтение |
| `access.user_source_deny.{username}` | Configuration value for access.user_source_deny.{username}. | Configuration value for access.user_source_deny.{username}. | `array` | `—` | только чтение |
| `access.users` | Учетные данные пользователей, используемые для аутентификации клиентов. | Учетные данные пользователей, используемые для аутентификации клиентов. Ключи — это имена пользователей; значения являются секретами MTProxy. | `map` | `—` | опасно, только чтение |
| `access.users.{username}` | Configuration value for access.users.{username}. | Configuration value for access.users.{username}. | `string` | `—` | опасно, только чтение |

## Цензура/маскировка TLS

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `censorship` | Anti-censorship behavior and traffic shaping configuration. | Anti-censorship behavior and traffic shaping configuration. | `map` | `—` |  |
| `censorship.alpn_enforce` | Принудительно изменяет поведение возврата ALPN в соответствии с предпочтениями клиента. | Принудительно изменяет поведение возврата ALPN в соответствии с предпочтениями клиента. | `bool` | `true` |  |
| `censorship.exclusive_mask` | Per-SNI TCP targets для fallback-трафика. | Per-SNI TCP targets для fallback-трафика. Если SNI в TLS ClientHello совпадает с ключом, Telemt проксирует это неаутентифицированное соединение на указанный target. Остальной fallback-трафик продолжает использовать существующий `mask_host`/`mask_port` или SNI-aware default masking behavior. | `map` | `{}` |  |
| `censorship.exclusive_mask.{hostname}` | Configuration value for censorship.exclusive_mask.{hostname}. | Configuration value for censorship.exclusive_mask.{hostname}. | `string` | `—` |  |
| `censorship.fake_cert_len` | Длина синтетического сертификатного payload’а, используемого при отсутствии данных для… | Длина синтетического сертификатного payload’а, используемого при отсутствии данных для эмуляции. | `int` | `2048` |  |
| `censorship.mask` | Включает режим masking/fronting relay. | Включает режим masking/fronting relay. | `bool` | `true` |  |
| `censorship.mask_classifier_prefetch_timeout_ms` | Лимит времени ожидания | Лимит времени ожидания (в миллисекундах) для расширения первых входящих данных в режиме fallback-маскировки. | `int` | `5` |  |
| `censorship.mask_dynamic` | Когда не заданы ни `mask_host`, ни `mask_unix_sock`, совпадающий с `tls_domain`/`tls_do… | Когда не заданы ни `mask_host`, ни `mask_unix_sock`, совпадающий с `tls_domain`/`tls_domains` SNI из ClientHello используется как TCP mask target; при отсутствии совпадения применяется основной `tls_domain`. Совпавший `exclusive_mask` всегда имеет приоритет над обычными целями. | `bool` | `true` |  |
| `censorship.mask_host` | Явный upstream host для TLS-fronting relay. | Явный upstream host для TLS-fronting relay. Если он задан, dynamic SNI target selection отключён, кроме переопределений `exclusive_mask`. | `string` | `—` |  |
| `censorship.mask_port` | Порт маскирующего upstream для TLS fronting. | Порт маскирующего upstream для TLS fronting. | `int` | `443` |  |
| `censorship.mask_proxy_protocol` | Отправляет заголовок PROXY protocol при подключении к mask-бэкенду, позволяя бэкенду ви… | Отправляет заголовок PROXY protocol при подключении к mask-бэкенду, позволяя бэкенду видеть реальный IP клиента. | `int` | `0` | расширенный |
| `censorship.mask_relay_idle_timeout_ms` | Таймаут простоя одного чтения при маскировке и сливе соединения. | Таймаут простоя одного чтения при маскировке и сливе соединения. Защищает от slowloris и сканеров портов; зависшее чтение считается брошенным соединением. | `int` | `5000` |  |
| `censorship.mask_relay_max_bytes` | Максимальное количество байт, передаваемых в каждом направлении, на неаутентифицированн… | Максимальное количество байт, передаваемых в каждом направлении, на неаутентифицированной fallback маскировке. | `int` | `5242880` |  |
| `censorship.mask_relay_timeout_ms` | Общий лимит времени на маскирующее соединение для не-MTProto запросов. | Общий лимит времени на маскирующее соединение для не-MTProto запросов. Увеличьте, если маска ведёт на долгоживущий сервис, например WebSocket. | `int` | `60000` |  |
| `censorship.mask_shape_above_cap_blur` | Добавляет ограниченное количество случайных байтов в конец данных | Добавляет ограниченное количество случайных байтов в конец данных (tail), даже если передаваемый размер уже превышает лимит. | `bool` | `false` | расширенный |
| `censorship.mask_shape_above_cap_blur_max_bytes` | Максимальное количество случайных дополнительных байтов, добавляемых сверх лимита, когд… | Максимальное количество случайных дополнительных байтов, добавляемых сверх лимита, когда включено размытие данных(blur). | `int` | `512` | расширенный |
| `censorship.mask_shape_bucket_cap_bytes` | Максимальный размер группы данных, используемого для усиления канала формирования/маски… | Максимальный размер группы данных, используемого для усиления канала формирования/маскировки трафика (shape-channel); трафик, превышающий этот лимит, больше не подвергается bucket-padding'у. | `int` | `4096` | расширенный |
| `censorship.mask_shape_bucket_floor_bytes` | Минимальный размер группы данных, используемый при усилении канала формирования/маскиро… | Минимальный размер группы данных, используемый при усилении канала формирования/маскировки трафика (shape-channel). | `int` | `512` | расширенный |
| `censorship.mask_shape_hardening` | Усиливает защиту канала формирования/маскировки | Усиливает защиту канала формирования/маскировки (shape-channel) трафика client->mask за счёт контролируемого добавления хвостового padding'а к границам групп данных при завершении работы mask relay. | `bool` | `true` | расширенный |
| `censorship.mask_shape_hardening_aggressive_mode` | Опциональный агрессивный профиль формирования трафика | Опциональный агрессивный профиль формирования трафика (более сильное противодействие классификаторам с изменённой логикой шейпинга). | `bool` | `false` | расширенный |
| `censorship.mask_timing_normalization_ceiling_ms` | Минимально допустимое значение таймингов/задержек, к которому система “приводит” | Минимально допустимое значение таймингов/задержек, к которому система “приводит” (нормализует) поведение маскированного трафика. | `int` | `0` | расширенный |
| `censorship.mask_timing_normalization_enabled` | Включает выравнивание и сглаживание временных паттернов | Включает выравнивание и сглаживание временных паттернов (таймингов) трафика после применения маскировки. | `bool` | `false` | расширенный |
| `censorship.mask_timing_normalization_floor_ms` | Lower bound | Lower bound (ms) for masking outcome normalization target. | `int` | `0` | расширенный |
| `censorship.mask_unix_sock` | Путь к Unix-сокету для mask-бэкенда вместо использования TCP `mask_host`/`mask_port`. | Путь к Unix-сокету для mask-бэкенда вместо использования TCP `mask_host`/`mask_port`. | `path` | `—` |  |
| `censorship.server_hello_delay_max_ms` | Максимальная задержка `server_hello` | Максимальная задержка `server_hello` (в миллисекундах) для защиты от идентификации по fingerprint'у. | `int` | `24` |  |
| `censorship.server_hello_delay_min_ms` | Минимальная задержка `server_hello` | Минимальная задержка `server_hello` (в миллисекундах) для защиты от идентификации по fingerprint'у. | `int` | `8` |  |
| `censorship.serverhello_compact` | Включает компактный профиль ServerHello/Fake-TLS для снижения сигнатуры размера ответа. | Включает компактный профиль ServerHello/Fake-TLS для снижения сигнатуры размера ответа. | `bool` | `false` |  |
| `censorship.tls_domain` | Основной TLS-домен, используемый в профиле FakeTLS handshake и как домен SNI по умолчанию. | Основной TLS-домен, используемый в профиле FakeTLS handshake и как домен SNI по умолчанию. | `string` | `"petrovich.ru"` |  |
| `censorship.tls_domains` | Дополнительные домены TLS для создания нескольких прокси-ссылок. | Дополнительные домены TLS для создания нескольких прокси-ссылок. | `array` | `[]` |  |
| `censorship.tls_emulation` | Включает эмуляцию поведения сертификата/TLS из кэшированных реальных сайтов. | Включает эмуляцию поведения сертификата/TLS из кэшированных реальных сайтов. | `bool` | `true` |  |
| `censorship.tls_fetch_scope` | Тег области upstream, используемый для TLS-front метаданных при их получении. | Тег области upstream, используемый для TLS-front метаданных при их получении. Пустое значение сохраняет стандартное поведение маршрутизации upstream. | `string` | `""` | расширенный |
| `censorship.tls_front_dir` | Путь к директории для хранения кэша сайтов. | Путь к директории для хранения кэша сайтов. | `path` | `"tlsfront"` |  |
| `censorship.tls_full_cert_ttl_secs` | TTL для отправки полного сертификатного payload’а для каждой пары | TTL для отправки полного сертификатного payload’а для каждой пары (домен, IP клиента). | `int` | `90` |  |
| `censorship.tls_new_session_tickets` | Количество сообщений `NewSessionTicket`, отправляемых после рукопожатия. | Количество сообщений `NewSessionTicket`, отправляемых после рукопожатия. | `int` | `0` |  |
| `censorship.unknown_sni_action` | Политика для ClientHello с SNI, отсутствующим в `tls_domain` и `tls_domains`. | Политика для ClientHello с SNI, отсутствующим в `tls_domain` и `tls_domains`. | `enum` | `"drop"` |  |

## TLS fetch

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `censorship.tls_fetch` | Настройки стратегии получения TLS-front метаданных | Настройки стратегии получения TLS-front метаданных (поведение загрузки и обновления bootstrap и данных эмуляции TLS). | `map` | `—` | расширенный |
| `censorship.tls_fetch.attempt_timeout_ms` | Лимит таймаута на одну попытку получения профиля TLS | Лимит таймаута на одну попытку получения профиля TLS (мс). | `int` | `5000` | расширенный |
| `censorship.tls_fetch.deterministic` | Включает детерминированную случайность ClientHello для отладки и тестов. | Включает детерминированную случайность ClientHello для отладки и тестов. Dместо настоящей случайности в TLS ClientHello используется фиксированная (повторяемая) “псевдослучайность”, чтобы поведение можно было воспроизводить. | `bool` | `false` | расширенный |
| `censorship.tls_fetch.grease_enabled` | Включает случайные GREASE-style значения в выбранных расширениях ClientHello для получе… | Включает случайные GREASE-style значения в выбранных расширениях ClientHello для получения трафика. | `bool` | `false` | расширенный |
| `censorship.tls_fetch.profile_cache_ttl_secs` | Время жизни | Время жизни (TTL) записей кэша “победившего профиля” (winner-profile), используемых для получения данных через TLS. | `int` | `600` | расширенный |
| `censorship.tls_fetch.profiles` | Упорядоченная цепочка fallback-профилей ClientHello для получения TLS-front метаданных. | Упорядоченная цепочка fallback-профилей ClientHello для получения TLS-front метаданных. | `array` | `["modern_chrome_like","modern_firefox_like","compat_tls12","legacy_minimal"]` | расширенный |
| `censorship.tls_fetch.strict_route` | Если значние `true` и настроен upstream-маршрут, то при ошибках подключения к upstream… | Если значние `true` и настроен upstream-маршрут, то при ошибках подключения к upstream TLS-запрос завершается с ошибкой вместо перехода на прямое TCP-соединение. | `bool` | `true` | расширенный |
| `censorship.tls_fetch.total_budget_ms` | Общий бюджет “реального времени” | Общий бюджет “реального времени” (wall-clock) на все попытки получения данных через TLS (в миллисекундах). | `int` | `15000` | расширенный |

## Переопределения DC

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `dc_overrides` | Переопределяет DC эндпоинты для запросов с нестандартными DC; | Переопределяет DC эндпоинты для запросов с нестандартными DC; задается в виде строки с индексом DC, значение — один или несколько адресов `ip:port`. | `map` | `{}` | расширенный |
| `dc_overrides.{dc}` | Configuration value for dc_overrides.{dc}. | Configuration value for dc_overrides.{dc}. | `array` | `—` | расширенный |

## Прочее

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `default_dc` | DC по умолчанию, используемый для нестандартных DC. | DC по умолчанию, используемый для нестандартных DC. Когда клиент запрашивает неизвестный/нестандартный DC без переопределения, telemt направляет его в этот кластер по умолчанию. | `int` | `—` | только чтение |
| `include` | Включает еще один файл TOML с помощью `include = "relative/or/absolute/path.toml"`; | Включает еще один файл TOML с помощью `include = "relative/or/absolute/path.toml"`; добавленные файлы обрабатываются рекурсивно. | `string` | `—` | только чтение |
| `show_link` | Устаревший селектор видимости ссылок | Устаревший селектор видимости ссылок (`«*»` для всех пользователей или списка имен пользователей). | `string` | `[]` | только чтение |
| `upstreams` | Прямые апстримы Telegram, используемые вместо или вместе с middle-proxy. | Прямые апстримы Telegram, используемые вместо или вместе с middle-proxy. | `array` | `[]` | расширенный |
| `upstreams[].address` | Configuration value for upstreams[].address. | Configuration value for upstreams[].address. | `string` | `—` | расширенный |
| `upstreams[].bind_addresses` | Configuration value for upstreams[].bind_addresses. | Configuration value for upstreams[].bind_addresses. | `array` | `—` | расширенный |
| `upstreams[].bindtodevice` | Configuration value for upstreams[].bindtodevice. | Configuration value for upstreams[].bindtodevice. | `string` | `—` | расширенный |
| `upstreams[].enabled` | Configuration value for upstreams[].enabled. | Configuration value for upstreams[].enabled. | `bool` | `true` | расширенный |
| `upstreams[].interface` | Configuration value for upstreams[].interface. | Configuration value for upstreams[].interface. | `string` | `—` | расширенный |
| `upstreams[].ipv4` | Allow IPv4 DC targets for this upstream. | Allow IPv4 DC targets for this upstream. `None` means auto-detect from runtime connectivity state. | `bool` | `—` | расширенный |
| `upstreams[].ipv6` | Allow IPv6 DC targets for this upstream. | Allow IPv6 DC targets for this upstream. `None` means auto-detect from runtime connectivity state. | `bool` | `—` | расширенный |
| `upstreams[].password` | Configuration value for upstreams[].password. | Configuration value for upstreams[].password. | `string` | `—` | опасно, расширенный |
| `upstreams[].prefer` | Per-upstream IP family preference for Telegram DC targets. | Per-upstream IP family preference for Telegram DC targets. `None` inherits the effective global `[network].prefer` decision. | `enum` | `—` | расширенный |
| `upstreams[].scopes` | Configuration value for upstreams[].scopes. | Configuration value for upstreams[].scopes. | `string` | `""` | расширенный |
| `upstreams[].type` | Configuration value for upstreams[].type. | Configuration value for upstreams[].type. | `enum` | `—` | расширенный |
| `upstreams[].url` | Configuration value for upstreams[].url. | Configuration value for upstreams[].url. | `string` | `—` | опасно, расширенный |
| `upstreams[].user_id` | Configuration value for upstreams[].user_id. | Configuration value for upstreams[].user_id. | `string` | `—` | опасно, расширенный |
| `upstreams[].username` | Configuration value for upstreams[].username. | Configuration value for upstreams[].username. | `string` | `—` | опасно, расширенный |
| `upstreams[].weight` | Configuration value for upstreams[].weight. | Configuration value for upstreams[].weight. | `int` | `1` | расширенный |

## Общие

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `general` | General runtime options shared across proxy subsystems. | General runtime options shared across proxy subsystems. | `map` | `—` |  |
| `general.ad_tag` | Глобальный резервный спонсируемый канал `ad_tag` | Глобальный резервный спонсируемый канал `ad_tag` (используется, когда у пользователя нет переопределения в `access.user_ad_tags`). Тег со всеми нулями принимается, но не имеет никакого эффекта, пока не будет заменен реальным тегом от `@MTProxybot`. | `string` | `—` |  |
| `general.auto_degradation_enabled` | Зарезервировано для будущего использования. | Зарезервировано для будущего использования. Сейчас параметр читается, но не используется системой. | `bool` | `true` |  |
| `general.beobachten` | Включает "криминалистическое" наблюдения для каждого IP-адреса. | Включает "криминалистическое" наблюдения для каждого IP-адреса. Анализирует поведение всех подключений, записывает возможные типы клиентов, которые посылают active-probing запросы, и добавляет snapshot’ы TLS JA3/JA4 fingerprint’ов в Beobachten output, когда есть данные. | `bool` | `true` | расширенный |
| `general.beobachten_file` | Путь к выходному снэпшоту наблюдения. | Путь к выходному снэпшоту наблюдения. | `path` | `"beobachten.txt"` | расширенный |
| `general.beobachten_flush_secs` | Время удаления моментального снимка | Время удаления моментального снимка (в секундах) для файла наблюдения. | `int` | `15` | расширенный |
| `general.beobachten_minutes` | Время хранения | Время хранения (минуты) для сегментов наблюдения по каждому IP-адресу и in-memory bucket’ов TLS fingerprint’ов. | `int` | `10` | расширенный |
| `general.config_strict` | Отклоняет неизвестные TOML-ключи во время загрузки конфигурации. | Отклоняет неизвестные TOML-ключи во время загрузки конфигурации. При запуске процесс завершается с ошибкой; при hot-reload новый снимок отклоняется, а текущая конфигурация сохраняется. | `bool` | `false` |  |
| `general.crypto_pending_buffer` | Максимальный объём ожидающих | Максимальный объём ожидающих (неотправленных) зашифрованных данных в буфере client writer (в байтах). | `int` | `262144` |  |
| `general.data_path` | Необязательный путь к каталогу данных состояния telemt. | Необязательный путь к каталогу данных состояния telemt. | `path` | `—` | перезапуск |
| `general.degradation_min_unavailable_dc_groups` | Зарезервировано для будущего использования. | Зарезервировано для будущего использования. Сейчас параметр читается, но не используется системой. | `int` | `2` |  |
| `general.desync_all_full` | Создавать полные журналы крипто-рассинхронизации для каждого события | Создавать полные журналы крипто-рассинхронизации для каждого события | `bool` | `false` |  |
| `general.direct_relay_buffer_budget_max_bytes` | Process-wide жёсткий предел памяти Direct relay copy buffers; | Process-wide жёсткий предел памяти Direct relay copy buffers; `0` вычисляет его при запуске по ограничениям памяти cgroup/хоста. Изменение откладывается до перезапуска процесса. | `string` | `0` | перезапуск |
| `general.direct_relay_copy_buf_c2s_bytes` | Размер буфера копирования для направления client > DC в режиме прямой пересылки | Размер буфера копирования для направления client > DC в режиме прямой пересылки (direct relay). | `int` | `65536` |  |
| `general.direct_relay_copy_buf_s2c_bytes` | CoРазмер буфера копирования для направления DC > клиент в режиме прямой пересылки | CoРазмер буфера копирования для направления DC > клиент в режиме прямой пересылки (direct relay). | `int` | `262144` |  |
| `general.disable_colors` | Отключает ANSI-цвета в логах. | Отключает ANSI-цвета в логах. Это влияет только на форматирование вывода и не меняет уровень логирования и фильтрацию сообщений.. | `bool` | `false` | перезапуск |
| `general.fast_mode` | Включает оптимизированные маршруты для обработки трафика. | Включает оптимизированные маршруты для обработки трафика. | `bool` | `true` |  |
| `general.fast_mode_min_tls_record` | Минимальный размер TLS-записи при включённой агрегации fast-mode. | Минимальный размер TLS-записи при включённой агрегации fast-mode. | `int` | `0` |  |
| `general.hardswap` | Включить стратегию ME-hardswap на основе генерации. | Включить стратегию ME-hardswap на основе генерации. | `bool` | `true` | расширенный |
| `general.log_level` | Уровень детализации логов во время работы системы, который используется только если пер… | Уровень детализации логов во время работы системы, который используется только если переменная окружения `RUST_LOG` не задана. Если `RUST_LOG` задана, она имеет приоритет и переопределяет этот параметр. | `enum` | `"normal"` |  |
| `general.max_client_frame` | Максимально допустимый размер кадра MTProto клиента | Максимально допустимый размер кадра MTProto клиента (в байтах). | `int` | `16777216` |  |
| `general.me2dc_fallback` | Разрешает fallback на прямой DC, когда ME недоступен. | Разрешает fallback на прямой DC, когда ME недоступен. При `use_middle_proxy = true` запуск сначала открывает маршрутизацию через Direct-DC, а новые сеансы переводятся на ME после подтверждения готовности ME. | `bool` | `true` |  |
| `general.me2dc_fast` | Быстрый fallback ME->Direct для новых сеансов после того, как ME уже был готов хотя бы… | Быстрый fallback ME->Direct для новых сеансов после того, как ME уже был готов хотя бы один раз. Начальный direct-first fallback управляется `me2dc_fallback`. | `bool` | `true` |  |
| `general.me_adaptive_floor_cpu_cores_override` | Переопределить количество логических CPU-ядер, используемых при расчёте адаптивного ниж… | Переопределить количество логических CPU-ядер, используемых при расчёте адаптивного нижнего порога (adaptive floor). | `int` | `0` | расширенный |
| `general.me_adaptive_floor_idle_secs` | Время простоя, после которого адаптивный нижний порог | Время простоя, после которого адаптивный нижний порог (adaptive floor) может уменьшить целевой лимит writer’а для единственного endpoint’а. | `int` | `90` | расширенный |
| `general.me_adaptive_floor_max_active_writers_global` | Глобальный лимит количества ME writer-процессов. | Глобальный лимит количества ME writer-процессов. | `int` | `256` | расширенный |
| `general.me_adaptive_floor_max_active_writers_per_core` | Лимит количества ME writer-процессов на одно логическое CPU-ядро. | Лимит количества ME writer-процессов на одно логическое CPU-ядро. | `int` | `64` | расширенный |
| `general.me_adaptive_floor_max_extra_writers_multi_per_core` | Максимальное количество дополнительных writer-процессов на одно CPU-ядро сверх базового… | Максимальное количество дополнительных writer-процессов на одно CPU-ядро сверх базового требуемого уровня для DC-групп с несколькими endpoint’ами. | `int` | `2` | расширенный |
| `general.me_adaptive_floor_max_extra_writers_single_per_core` | Максимальное количество дополнительных writer-процессов на одно CPU-ядро сверх базового… | Максимальное количество дополнительных writer-процессов на одно CPU-ядро сверх базового требуемого уровня для DC-групп с единственным endpoint’ом. | `int` | `1` | расширенный |
| `general.me_adaptive_floor_max_warm_writers_global` | Глобальный лимит количества “разогретых” | Глобальный лимит количества “разогретых” (warm) ME writer-процессов. | `int` | `256` | расширенный |
| `general.me_adaptive_floor_max_warm_writers_per_core` | Лимит количества “разогретых” | Лимит количества “разогретых” (warm) ME writer-процессов на одно логическое CPU-ядро. | `int` | `64` | расширенный |
| `general.me_adaptive_floor_min_writers_multi_endpoint` | Минимально допустимое количество writer’ов в DC-группах с несколькими endpoint’ами в ре… | Минимально допустимое количество writer’ов в DC-группах с несколькими endpoint’ами в режиме адаптивного нижнего порога (adaptive floor). | `int` | `1` | расширенный |
| `general.me_adaptive_floor_min_writers_single_endpoint` | Минимально допустимое количество writer’ов в DC-группах с одним endpoint’ом в режиме ад… | Минимально допустимое количество writer’ов в DC-группах с одним endpoint’ом в режиме адаптивного нижнего порога (adaptive floor). | `int` | `1` | расширенный |
| `general.me_adaptive_floor_recover_grace_secs` | Период “льготного ожидания”, в течение которого сохраняется фиксированный | Период “льготного ожидания”, в течение которого сохраняется фиксированный (static) нижний порог после появления активности в адаптивном режиме | `int` | `180` | расширенный |
| `general.me_adaptive_floor_writers_per_core_total` | Глобальный лимит записи ME writer’а на каждое логическое CPU-ядро в адаптивном режиме. | Глобальный лимит записи ME writer’а на каждое логическое CPU-ядро в адаптивном режиме. | `int` | `48` | расширенный |
| `general.me_admission_poll_ms` | Интервал опроса | Интервал опроса (polling interval) для проверки состояния приема при выполнении условий (conditional admission). | `int` | `1000` | расширенный |
| `general.me_bind_stale_mode` | Политика новых binds на stale draining writers в непокрытых DC-family groups. | Политика новых binds на stale draining writers в непокрытых DC-family groups. Значение по умолчанию `never` требует полного покрытия groups перед частичным hardswap commit; `ttl` и `always` разрешают ограниченный policy fallback. | `enum` | `"never"` | расширенный |
| `general.me_bind_stale_ttl_secs` | TTL для разрешения binds к stale writers в режиме `ttl`; | TTL для разрешения binds к stale writers в режиме `ttl`; `0` отключает TTL expiry для разрешённых draining writers. | `int` | `90` | расширенный |
| `general.me_c2me_channel_capacity` | Емкость очереди команд для каждого клиента | Емкость очереди команд для каждого клиента (client reader -> ME sender). | `int` | `1024` | расширенный |
| `general.me_c2me_send_timeout_ms` | Максимальное ожидание постановки в очередь команд client->ME, если очередь для каждого… | Максимальное ожидание постановки в очередь команд client->ME, если очередь для каждого клиента заполнена (`0` сохраняет устаревшее неограниченное ожидание). | `int` | `4000` | расширенный |
| `general.me_config_apply_cooldown_secs` | Время восстановления между примененными обновлениями карты конечных точек ME. | Время восстановления между примененными обновлениями карты конечных точек ME. `0` отключает время восстановления. | `int` | `300` | расширенный |
| `general.me_config_stable_snapshots` | Количество одинаковых подряд снимков конфигурации ME, необходимых для применения измене… | Количество одинаковых подряд снимков конфигурации ME, необходимых для применения изменений. | `int` | `2` | расширенный |
| `general.me_d2c_ack_flush_immediate` | Сбрасывать буфер записи клиента сразу после быстрой отправки подтверждения | Сбрасывать буфер записи клиента сразу после быстрой отправки подтверждения (quick-ack). | `bool` | `true` | расширенный |
| `general.me_d2c_flush_batch_max_bytes` | Максимальный объём данных | Максимальный объём данных (в байтах) от ME к клиенту, который можно объединить перед отправкой. | `int` | `131072` | расширенный |
| `general.me_d2c_flush_batch_max_delay_us` | Максимальное время ожидания | Максимальное время ожидания (в миллисекундах) для накопления дополнительных фреймов от ME к клиенту перед отправкой (0 = без ожидания). | `int` | `500` | расширенный |
| `general.me_d2c_flush_batch_max_frames` | Максимальное количество кадров | Максимальное количество кадров (фреймов) от ME к клиенту, объединяемых перед отправкой. | `int` | `32` | расширенный |
| `general.me_d2c_frame_buf_shrink_threshold_bytes` | Порог, при котором слишком большие буферы агрегации фреймов ME>client уменьшаются | Порог, при котором слишком большие буферы агрегации фреймов ME>client уменьшаются (сжимаются) после отправки. | `int` | `262144` | расширенный |
| `general.me_deterministic_writer_sort` | Включить детерминированную сортировку кандидатов при выборе writer’а. | Включить детерминированную сортировку кандидатов при выборе writer’а. | `bool` | `true` | расширенный |
| `general.me_floor_mode` | Режим политики нижнего порога | Режим политики нижнего порога (минимального ограничения) для целевых узлов/получателей ME writer’а. | `enum` | `"adaptive"` | расширенный |
| `general.me_hardswap_warmup_delay_max_ms` | Верхняя граница задержки между шагами "прогрева" при "принудительном" изменении состояния. | Верхняя граница задержки между шагами "прогрева" при "принудительном" изменении состояния. | `int` | `2000` | расширенный |
| `general.me_hardswap_warmup_delay_min_ms` | Нижняя граница задержки между шагами "прогрева" при "принудительном" изменении состояния. | Нижняя граница задержки между шагами "прогрева" при "принудительном" изменении состояния. | `int` | `1000` | расширенный |
| `general.me_hardswap_warmup_extra_passes` | Количество дополнительных циклов "прогрева" сверх базового при "принудительном" изменен… | Количество дополнительных циклов "прогрева" сверх базового при "принудительном" изменении состояния. | `int` | `3` | расширенный |
| `general.me_hardswap_warmup_pass_backoff_base_ms` | Базовая задержка повторной попытки между дополнительными проходами "прогрева" при "прин… | Базовая задержка повторной попытки между дополнительными проходами "прогрева" при "принудительном" изменении состояния, если нижний порог ещё не достигнут. | `int` | `500` | расширенный |
| `general.me_health_interval_ms_healthy` | Интервал проверки состояния | Интервал проверки состояния (health monitoring), который используется, когда покрытие ME-writer’ов стабильно. | `int` | `3000` | расширенный |
| `general.me_health_interval_ms_unhealthy` | Интервал проверки состояния | Интервал проверки состояния (health monitoring), который используется, когда покрытие ME-writer’ов ухудшено (деградировало). | `int` | `1000` | расширенный |
| `general.me_init_retry_attempts` | Количество повторных попыток инициализации пула ME. | Количество повторных попыток инициализации пула ME. | `int` | `0` | расширенный |
| `general.me_instadrain` | Принудительно удаляет устаревшие writer’ы на следующем цикле очистки, обходя TTL и тайм… | Принудительно удаляет устаревшие writer’ы на следующем цикле очистки, обходя TTL и таймаут ожидания. | `bool` | `false` | расширенный |
| `general.me_keepalive_enabled` | Включает периодическое добавление дополнительных кадров для ME keepalive-сообщений. | Включает периодическое добавление дополнительных кадров для ME keepalive-сообщений. | `bool` | `true` | расширенный |
| `general.me_keepalive_interval_secs` | Базовый интервал ME keepalive-сообщений в секундах. | Базовый интервал ME keepalive-сообщений в секундах. | `int` | `8` | расширенный |
| `general.me_keepalive_jitter_secs` | Случайная задержка | Случайная задержка (джиттер) keepalive-сообщений в секундах, которая используется для уменьшения синхронных "всплесков" нагрузки. | `int` | `2` | расширенный |
| `general.me_keepalive_payload_random` | Заполняет данные | Заполняет данные (payload) keepalive-пакетов случайными байтами вместо фиксированных нулей. | `bool` | `true` | расширенный |
| `general.me_pool_drain_soft_evict_budget_per_core` | Лимиты работы мягкого удаления на одно CPU-ядро за один проход. | Лимиты работы мягкого удаления на одно CPU-ядро за один проход. | `int` | `16` | расширенный |
| `general.me_pool_drain_soft_evict_cooldown_ms` | Время восстановления между повторяющимися мягкими удалениями одного и того же writer’а. | Время восстановления между повторяющимися мягкими удалениями одного и того же writer’а. | `int` | `1000` | расширенный |
| `general.me_pool_drain_soft_evict_enabled` | Включает постепенное удаление устаревших writer’ов во время очистки/повторной инициализ… | Включает постепенное удаление устаревших writer’ов во время очистки/повторной инициализации вместо их немедленного закрытия. | `bool` | `true` | расширенный |
| `general.me_pool_drain_soft_evict_grace_secs` | Дополнительный период ожидания после TTL перед началом этапа мягкого удаления. | Дополнительный период ожидания после TTL перед началом этапа мягкого удаления. | `int` | `10` | расширенный |
| `general.me_pool_drain_soft_evict_per_writer` | Максимальное количество устаревших маршрутов, вытесняемых за один проход мягкого удален… | Максимальное количество устаревших маршрутов, вытесняемых за один проход мягкого удаления на один writer. | `int` | `2` | расширенный |
| `general.me_pool_drain_threshold` | Максимальное количество устаревших writer’ов, после которого самые старые принудительно… | Максимальное количество устаревших writer’ов, после которого самые старые принудительно закрываются в пакетном режиме. | `int` | `32` | расширенный |
| `general.me_pool_drain_ttl_secs` | Возрастной порог предупреждений о долгом drain после изменения endpoint map и нижняя гр… | Возрастной порог предупреждений о долгом drain после изменения endpoint map и нижняя граница нормализации force-close timeout. Разрешение stale binds отдельно задают `me_bind_stale_mode` и `me_bind_stale_ttl_secs`. | `int` | `90` | расширенный |
| `general.me_pool_min_fresh_ratio` | Минимальная доля fresh DC-family coverage при generation commit. | Минимальная доля fresh DC-family coverage при generation commit. При `me_bind_stale_mode = "never"` отсутствующие groups блокируют commit, даже если эта доля достигнута. | `float` | `0.800000011920929` | расширенный |
| `general.me_quota_soft_overshoot_bytes` | Дополнительный допустимый объём | Дополнительный допустимый объём (в байтах) на маршрут, который разрешён сверх квоты, прежде чем механизм записи начнёт принудительно отбрасывать данные этого маршрута. | `int` | `65536` | расширенный |
| `general.me_reader_route_data_wait_ms` | Ограничение времени ожидания при маршрутизации данных ME в очереди конкретного соединения | Ограничение времени ожидания при маршрутизации данных ME в очереди конкретного соединения (0 = без ожидания). | `int` | `2` | расширенный |
| `general.me_reconnect_backoff_base_ms` | Базовая задержка повторного подключения в миллисекундах. | Базовая задержка повторного подключения в миллисекундах. | `int` | `500` | расширенный |
| `general.me_reconnect_backoff_cap_ms` | Максимальная задержка повторного подключения в миллисекундах. | Максимальная задержка повторного подключения в миллисекундах. | `int` | `30000` | расширенный |
| `general.me_reconnect_fast_retry_count` | Лимит немедленных повторных попыток подключения перед тем, как включается долгий backoff | Лимит немедленных повторных попыток подключения перед тем, как включается долгий backoff (увеличивающаяся задержка между попытками). | `int` | `16` | расширенный |
| `general.me_reconnect_max_concurrent_per_dc` | Ограничить количество одновременно работающих процессов переподключения | Ограничить количество одновременно работающих процессов переподключения (reconnect workers) к DC во время восстановления работоспособности. | `int` | `8` | расширенный |
| `general.me_reinit_coalesce_window_ms` | Время объединения | Время объединения (coalescing) триггеров перед запуском переинициализации (в мс). | `int` | `200` | расширенный |
| `general.me_reinit_drain_timeout_secs` | Таймаут принудительного закрытия draining stale writers. | Таймаут принудительного закрытия draining stale writers. Effective value равен максимуму из заданного ненулевого значения (или 300 секунд при `0`) и drain TTL. | `int` | `90` | расширенный |
| `general.me_reinit_every_secs` | Интервал повторной инициализации ME. | Интервал повторной инициализации ME. Сохранение соединений зависит от политики смены поколения и завершения старых соединений. | `int` | `900` | расширенный |
| `general.me_reinit_max_concurrency` | Ограничивает число одновременных прогревов поколений ME; | Ограничивает число одновременных прогревов поколений ME; лишние триггеры объединяются в один ожидающий повторный запуск. | `int` | `2` | расширенный |
| `general.me_reinit_singleflight` | Упорядочивать циклы повторной инициализации ME, поступающие от разных источников тригге… | Упорядочивать циклы повторной инициализации ME, поступающие от разных источников триггеров. | `bool` | `true` | расширенный |
| `general.me_reinit_trigger_channel` | Ёмкость очереди triggers для reinit scheduler. | Ёмкость очереди triggers для reinit scheduler. Новая runtime generation создаёт канал из этого значения; один file watcher не изменяет размер активного канала. | `int` | `64` | расширенный |
| `general.me_route_backpressure_base_timeout_ms` | Базовый таймаут | Базовый таймаут (в миллисекундах) ожидания при режиме **backpressure** (ситуация, при которой данные обрабатываются медленне, чем получаются) для отправки через ME route-channel. | `int` | `25` | расширенный |
| `general.me_route_backpressure_enabled` | Включает адаптивные таймауты записи маршрута в зависимости от заполнения канала. | Включает адаптивные таймауты записи маршрута в зависимости от заполнения канала. | `bool` | `false` | расширенный |
| `general.me_route_backpressure_high_timeout_ms` | Увеличенный таймаут ожидания | Увеличенный таймаут ожидания (в миллисекундах) при режиме **backpressure**, когда заполненность очереди превышает порог. | `int` | `120` | расширенный |
| `general.me_route_backpressure_high_watermark_pct` | Порог заполненности очереди | Порог заполненности очереди (в процентах), при превышении которого система переключается на увеличенный таймаут **backpressure**. | `int` | `80` | расширенный |
| `general.me_route_blocking_send_timeout_ms` | Максимальное время ожидания для блокировки отправки через канал маршрутизации при fallb… | Максимальное время ожидания для блокировки отправки через канал маршрутизации при fallback. | `int` | `250` | расширенный |
| `general.me_route_channel_capacity` | Количество ответов от ME, которое может одновременно находиться “в пути” или в очереди… | Количество ответов от ME, которое может одновременно находиться “в пути” или в очереди для одного соединения. | `int` | `768` | расширенный |
| `general.me_route_fairshare_enabled` | Включает справедливое распределение нагрузки маршрутизации между writer-потоками. | Включает справедливое распределение нагрузки маршрутизации между writer-потоками. | `bool` | `false` | расширенный |
| `general.me_route_hybrid_max_wait_ms` | Максимальное суммарное время ожидания в гибридном режиме без writer’а перед failfast fa… | Максимальное суммарное время ожидания в гибридном режиме без writer’а перед failfast fallback. | `int` | `3000` | расширенный |
| `general.me_route_inline_recovery_attempts` | Количество попыток inline-восстановления в legacy-режиме | Количество попыток inline-восстановления в legacy-режиме | `int` | `3` | расширенный |
| `general.me_route_inline_recovery_wait_ms` | Максимальное время ожидания inline-восстановления в legacy-режиме. | Максимальное время ожидания inline-восстановления в legacy-режиме. | `int` | `3000` | расширенный |
| `general.me_route_no_writer_mode` | Поведение ME-маршрута, когда ни один writer не доступен. | Поведение ME-маршрута, когда ни один writer не доступен. | `enum` | `"hybrid_async_persistent"` | расширенный |
| `general.me_route_no_writer_wait_ms` | Максимальное время ожидания, используемое в режиме **async-recovery failfast** перед пе… | Максимальное время ожидания, используемое в режиме **async-recovery failfast** перед переходом к fallback. | `int` | `250` | расширенный |
| `general.me_secret_atomic_snapshot` | Сохраняет селекторные и секретные байты из одного и того же снимка атомарно. | Сохраняет селекторные и секретные байты из одного и того же снимка атомарно. Если `general.use_middle_proxy = true`, автоматически включается при загрузке конфигурации для согласованности KDF-данных ME. | `bool` | `true` | опасно, расширенный |
| `general.me_single_endpoint_outage_backoff_max_ms` | Максимальная задержка между попытками переподключения | Максимальная задержка между попытками переподключения (reconnect backoff) в режиме сбоя с единственным endpoint’ом. | `int` | `3000` | расширенный |
| `general.me_single_endpoint_outage_backoff_min_ms` | Минимальная задержка между повторными попытками переподключения | Минимальная задержка между повторными попытками переподключения (reconnect backoff) в режиме сбоя с единственным endpoint’ом. | `int` | `250` | расширенный |
| `general.me_single_endpoint_outage_disable_quarantine` | Игнорировать карантин endpoint’а в режиме сбоя, когда доступен только один endpoint. | Игнорировать карантин endpoint’а в режиме сбоя, когда доступен только один endpoint. | `bool` | `true` | расширенный |
| `general.me_single_endpoint_outage_mode_enabled` | Включает агрессивный режим восстановления после сбоя для групп DC, когда доступен тольк… | Включает агрессивный режим восстановления после сбоя для групп DC, когда доступен только один endpoint. | `bool` | `true` | расширенный |
| `general.me_single_endpoint_shadow_rotate_every_secs` | Интервал периодической ротации резервного | Интервал периодической ротации резервного (shadow) writer’а для DC-групп с единственным endpoint’ом | `int` | `900` | расширенный |
| `general.me_single_endpoint_shadow_writers` | Количество дополнительных резервных writer-процессов для групп DC, у которых есть тольк… | Количество дополнительных резервных writer-процессов для групп DC, у которых есть только один конечный узел (endpoint). | `int` | `2` | расширенный |
| `general.me_snapshot_min_proxy_for_lines` | Минимальное количество проанализированных строк `proxy_for`, необходимое для принятия с… | Минимальное количество проанализированных строк `proxy_for`, необходимое для принятия снимка. | `int` | `1` | расширенный |
| `general.me_snapshot_reject_empty_map` | Отклоняет пустые snapshot-конфигурации ME | Отклоняет пустые snapshot-конфигурации ME (без endpoint’ов). Если установлено значение `false`, пустой snapshot может быть применён (при выполнении других условий), что может временно очистить или уменьшить карту ME. | `bool` | `true` | расширенный |
| `general.me_snapshot_require_http_2xx` | Требовать HTTP-ответы **2xx** для применения снимков конфигурации ME. | Требовать HTTP-ответы **2xx** для применения снимков конфигурации ME. Если `false`, **не-2xx** ответы также могут быть проанализированы/учтены программой обновления. | `bool` | `true` | расширенный |
| `general.me_socks_kdf_policy` | Политика fallback-поведения KDF, привязанная к SOCKS, для Middle-End-handshake. | Политика fallback-поведения KDF, привязанная к SOCKS, для Middle-End-handshake. | `enum` | `"strict"` | расширенный |
| `general.me_warmup_stagger_enabled` | Распределить во времени дополнительные стадии "прогрева" ME, чтобы избежать всплесков н… | Распределить во времени дополнительные стадии "прогрева" ME, чтобы избежать всплесков нагрузки на соединения. | `bool` | `true` | расширенный |
| `general.me_warmup_step_delay_ms` | Базовая задержка в миллисекундах между этапами "прогрева". | Базовая задержка в миллисекундах между этапами "прогрева". | `int` | `500` | расширенный |
| `general.me_warmup_step_jitter_ms` | Дополнительная случайная задержка | Дополнительная случайная задержка (джиттер) в миллисекундах для шагов "прогрева". | `int` | `300` | расширенный |
| `general.me_warn_rate_limit_ms` | Период "затухания" | Период "затухания" (cooldown) для повторяющихся предупреждающих логов ME, чтобы ограничить их частоту. | `int` | `5000` | расширенный |
| `general.me_writer_byte_budget_bytes` | Бюджет резидентной памяти для очереди данных каждого ME writer. | Бюджет резидентной памяти для очереди данных каждого ME writer. File watcher не пересоздаёт существующие writer для этого поля; значение применяется при построении нового поколения ME/runtime через API либо после перезапуска. | `int` | `33570816` | расширенный |
| `general.me_writer_cmd_channel_capacity` | Ёмкость | Ёмкость (размер) канала команд для каждого отправителя. | `int` | `4096` | расширенный |
| `general.me_writer_pick_mode` | Режим выбора writer’а для бинда маршрута. | Режим выбора writer’а для бинда маршрута. | `enum` | `"p2c"` | расширенный |
| `general.me_writer_pick_sample_size` | Количество кандидатов, отобранных сборщиком в режиме p2c. | Количество кандидатов, отобранных сборщиком в режиме p2c. | `int` | `3` | расширенный |
| `general.middle_proxy_nat_ip` | При установке этого параметра указанное значение публичного IP-адреса NAT используется… | При установке этого параметра указанное значение публичного IP-адреса NAT используется в качестве адреса ME. | `string` | `—` |  |
| `general.middle_proxy_nat_probe` | Позволяет проверить NAT на основе STUN для обнаружения общедоступного IP, используемого… | Позволяет проверить NAT на основе STUN для обнаружения общедоступного IP, используемого при получении ключа ME в средах NAT. | `bool` | `true` |  |
| `general.middle_proxy_nat_stun` | Устаревший сервер STUN для проверки NAT. | Устаревший сервер STUN для проверки NAT. Во время загрузки конфигурации он объединяется с `network.stun_servers`, если `network.stun_servers` не задан явно. | `string` | `—` |  |
| `general.middle_proxy_nat_stun_servers` | Устаревший список STUN серверов для проверки NAT-fallback. | Устаревший список STUN серверов для проверки NAT-fallback. Во время загрузки конфигурации значение параметра объединяется с `network.stun_servers`, если `network.stun_servers` не задан явно. | `array` | `[]` |  |
| `general.middle_proxy_pool_size` | Не влияющий на enforcement compatibility input, который сейчас выводится в ME initializ… | Не влияющий на enforcement compatibility input, который сейчас выводится в ME initialization log. Active writer targets определяет DC-family floor policy, а не это значение. | `int` | `8` |  |
| `general.middle_proxy_warm_standby` | Количество предварительно инициализированных резервных подключений ME. | Количество предварительно инициализированных резервных подключений ME. | `int` | `16` |  |
| `general.ntp_check` | Зарезервировано для будущего использования. | Зарезервировано для будущего использования. Сейчас параметр читается, но не используется системой. | `bool` | `true` |  |
| `general.ntp_servers` | Зарезервировано для будущего использования. | Зарезервировано для будущего использования. Сейчас параметр читается, но не используется системой. | `array` | `["pool.ntp.org"]` |  |
| `general.prefer_ipv6` | Устаревший флаг предпочтения IPv6 перенесен в `network.prefer`. | Устаревший флаг предпочтения IPv6 перенесен в `network.prefer`. | `bool` | `false` |  |
| `general.proxy_config_auto_reload_secs` | Интервал обновления устаревшей конфигурации ME. | Интервал обновления устаревшей конфигурации ME. Используется только, если `general.update_every` не задан. | `int` | `3600` |  |
| `general.proxy_config_v4_cache_path` | Необязательный путь к кэшу для необработанного | Необязательный путь к кэшу для необработанного (raw) снимка getProxyConfig (IPv4). При запуске Telemt сначала пытается получить свежий снимок; в случае сбоя выборки или пустого снимка он возвращается к этому файлу кэша, если он присутствует и не пуст. | `path` | `"cache/proxy-config-v4.txt"` |  |
| `general.proxy_config_v4_url` | Необязательный URL для получения `getProxyConfig` | Необязательный URL для получения `getProxyConfig` (IPv4). Telemt при всегда пытается выполнить новую загрузку с этого URL (и если не задан, использует `https://core.telegram.org/getProxyConfig`). | `string` | `—` |  |
| `general.proxy_config_v6_cache_path` | Необязательный путь к кэшу для необработанного | Необязательный путь к кэшу для необработанного (raw) снимка getProxyConfigV6 (IPv6). При запуске Telemt сначала пытается получить свежий снимок; в случае сбоя выборки или пустого снимка он возвращается к этому файлу кэша, если он присутствует и не пуст. | `path` | `"cache/proxy-config-v6.txt"` |  |
| `general.proxy_config_v6_url` | Необязательный URL для получения `getProxyConfigV6` | Необязательный URL для получения `getProxyConfigV6` (IPv6). Telemt при всегда пытается выполнить новую загрузку с этого URL (и если не задан, использует `https://core.telegram.org/getProxyConfigV6`). | `string` | `—` |  |
| `general.proxy_secret_auto_reload_secs` | Интервал обновления устаревшего секрета прокси-сервера. | Интервал обновления устаревшего секрета прокси-сервера. Используется только, если `general.update_every` не задан. | `int` | `3600` | опасно |
| `general.proxy_secret_len_max` | Верхний предел длины | Верхний предел длины (в байтах) принимаемого proxy-secret во время запуска и обновления. | `int` | `256` | опасно |
| `general.proxy_secret_path` | Путь к файлу кэша `proxy-secret` инфраструктуры Telegram, используемому ME-handshake/ау… | Путь к файлу кэша `proxy-secret` инфраструктуры Telegram, используемому ME-handshake/аутентификацией RPC. Telemt всегда сначала пытается выполнить новую загрузку с https://core.telegram.org/getProxySecret (если не установлен `proxy_secret_url`), в случае успеха кэширует ее по этому пути и возвращается к чтению кэшированного файла в случае сбоя загрузки. | `path` | `"proxy-secret"` | опасно |
| `general.proxy_secret_rotate_runtime` | Включает ротацию proxy-secret на основе снапшотов, получаемых от обновляющего компонента. | Включает ротацию proxy-secret на основе снапшотов, получаемых от обновляющего компонента. | `bool` | `true` | опасно |
| `general.proxy_secret_stable_snapshots` | Количество идентичных снимков с секретом прокси-сервера, необходимых для ротации. | Количество идентичных снимков с секретом прокси-сервера, необходимых для ротации. | `int` | `2` | опасно |
| `general.proxy_secret_url` | Необязательный URL для получения файла `proxy-secret` используемого ME-handshake/аутент… | Необязательный URL для получения файла `proxy-secret` используемого ME-handshake/аутентификацией RPC. Telemt всегда сначала пытается выполнить новую загрузку с этого URL (если не задан, используется https://core.telegram.org/getProxySecret). | `string` | `—` | опасно |
| `general.quota_state_path` | JSON-файл состояния для сохранения runtime-расхода квот по пользователям. | JSON-файл состояния для сохранения runtime-расхода квот по пользователям. | `path` | `"telemt.limit.json"` | перезапуск |
| `general.rpc_proxy_req_every` | Интервал для отправки сигналов активности службы `RPC_PROXY_REQ` для ME | Интервал для отправки сигналов активности службы `RPC_PROXY_REQ` для ME (`0` отключает). | `string` | `0` |  |
| `general.rst_on_close` | Управляет поведением `SO_LINGER | Управляет поведением `SO_LINGER(0)` на принятых клиентских TCP-сокетах. | `enum` | `"off"` |  |
| `general.stun_iface_mismatch_ignore` | Флаг совместимости, зарезервированный для будущего использования. | Флаг совместимости, зарезервированный для будущего использования. Сейчас этот параметр читается (парсится), но не используется средой выполнения. | `bool` | `false` |  |
| `general.stun_nat_probe_concurrency` | Максимальное количество параллельных тестов STUN для обнаружения NAT/публичного эндпоинта. | Максимальное количество параллельных тестов STUN для обнаружения NAT/публичного эндпоинта. | `int` | `8` |  |
| `general.tg_connect` | Таймаут подключения к upstream-серверам Telegram. | Таймаут подключения к upstream-серверам Telegram. | `int` | `10` |  |
| `general.unknown_dc_file_log_enabled` | Включить файловое логирование неизвестных DC | Включить файловое логирование неизвестных DC (записывает строки вида `dc_idx=<N>`). Требует, чтобы был задан `unknown_dc_log_path`. На не-Unix платформах может не поддерживаться. Логирование очищается от дубликатов и имеет ограничения: записываются только первые ~1024 уникальных неизвестных DC-индексов. | `bool` | `false` |  |
| `general.unknown_dc_log_path` | Путь к файлу логов для неизвестных | Путь к файлу логов для неизвестных (нестандартных) DC-запросов, который используется только если `unknown_dc_file_log_enabled = true`. Чтобы отключить файловое логирование, не указывйте этот параметр. | `path` | `"unknown-dc.txt"` |  |
| `general.update_every` | Унифицированный интервал обновления задач ME-updater’а | Унифицированный интервал обновления задач ME-updater’а (getProxyConfig, getProxyConfigV6, getProxySecret). При установке переопределяет устаревшие интервалы автообновления прокси-сервера. | `int` | `300` |  |
| `general.upstream_connect_budget_ms` | Общий лимит времени | Общий лимит времени (в миллисекундах), измеряемый по реальному времени (wall-clock), на одну попытку подключения к upstream с учётом всех повторных попыток. | `int` | `3000` |  |
| `general.upstream_connect_failfast_hard_errors` | Если включено | Если включено (true), telemt пропускает дополнительные повторные попытки для постоянных ошибок подключения к upstream. | `bool` | `false` |  |
| `general.upstream_connect_retry_attempts` | Количество попыток подключения к выбранному upstream'у перед тем, как вернуть ошибку ил… | Количество попыток подключения к выбранному upstream'у перед тем, как вернуть ошибку или перейти к fallback. | `int` | `2` |  |
| `general.upstream_connect_retry_backoff_ms` | Задержка в миллисекундах между попытками подключения к upstream. | Задержка в миллисекундах между попытками подключения к upstream. | `int` | `100` |  |
| `general.upstream_unhealthy_fail_threshold` | Количество неудачных запросов подряд, после которого upstream помечается, как неработос… | Количество неудачных запросов подряд, после которого upstream помечается, как неработоспособный. | `int` | `5` |  |
| `general.use_middle_proxy` | Включает режим ME; | Включает режим ME; если значение `false`, telemt возвращается к прямой DC-маршрутизации. | `bool` | `true` |  |

## Ссылки

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `general.links` | [general.links] — proxy link generation overrides. | [general.links] — proxy link generation overrides. | `map` | `—` |  |
| `general.links.public_host` | Переопределение общедоступного имени хоста/IP-адреса, используемое для сгенерированных… | Переопределение общедоступного имени хоста/IP-адреса, используемое для сгенерированных ссылок `tg://` (перезаписывает автоматически определённый IP). | `string` | `—` |  |
| `general.links.public_port` | Публичный порт для генерации tg:// ссылок | Публичный порт для генерации tg:// ссылок (перезаписывает server.port). | `int` | `—` |  |
| `general.links.show` | Определяет пользователей, для которых показываются proxy-ссылки tg:// при запуске. | Определяет пользователей, для которых показываются proxy-ссылки tg:// при запуске. | `string` | `"*"` |  |

## Режимы

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `general.modes` | Configuration value for general.modes. | Configuration value for general.modes. | `map` | `—` |  |
| `general.modes.classic` | Включает классический режим MTProxy. | Включает классический режим MTProxy. | `bool` | `false` |  |
| `general.modes.secure` | Включает защищённый режим | Включает защищённый режим (dd-ссылки). | `bool` | `false` |  |
| `general.modes.tls` | Включает режим TLS | Включает режим TLS (ee-ссылки). | `bool` | `true` |  |

## Телеметрия

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `general.telemetry` | Runtime telemetry controls for counters/metrics in hot paths. | Runtime telemetry controls for counters/metrics in hot paths. | `map` | `—` |  |
| `general.telemetry.core_enabled` | Включает метрики ядра | Включает метрики ядра (hot-path telemetry counters). | `bool` | `true` |  |
| `general.telemetry.me_level` | Уровень детализации телеметрии Middle-End. | Уровень детализации телеметрии Middle-End. | `enum` | `"normal"` |  |
| `general.telemetry.user_enabled` | Включает счетчики телеметрии для каждого пользователя. | Включает счетчики телеметрии для каждого пользователя. | `bool` | `true` |  |

## Логирование

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `logging` | Runtime logging destination, rotation, and retention configuration. | Runtime logging destination, rotation, and retention configuration. | `map` | `—` | перезапуск, только чтение |
| `logging.destination` | Определяет, куда Telemt записывает логи. | Определяет, куда Telemt записывает логи. Параметры командной строки имеют приоритет. | `enum` | `"stderr"` | перезапуск, только чтение |
| `logging.max_age_secs` | Удаляет архивные файлы журнала старше указанного числа секунд по времени изменения. | Удаляет архивные файлы журнала старше указанного числа секунд по времени изменения. Активный файл при очистке не удаляется. | `int` | `0` | перезапуск, только чтение |
| `logging.max_files` | Сохраняет не более указанного числа файлов журнала, соответствующих настроенному имени,… | Сохраняет не более указанного числа файлов журнала, соответствующих настроенному имени, включая активный файл и архивы. Активный файл при очистке не удаляется. | `int` | `0` | перезапуск, только чтение |
| `logging.max_size_bytes` | Ротирует непустой активный файл перед записью следующей целой записи, если она превысит… | Ротирует непустой активный файл перед записью следующей целой записи, если она превысит этот предел в байтах. | `int` | `0` | перезапуск, только чтение |
| `logging.path` | Путь для файлового логирования. | Путь для файлового логирования. При ротации по времени имя файла используется как префикс имён создаваемых файлов. | `string` | `—` | перезапуск, только чтение |
| `logging.rotation` | Интервал ротации файлов по времени. | Интервал ротации файлов по времени. `weekly` выполняет ротацию на границе воскресенья по UTC. `never` пишет точно в `logging.path`, если ротация по размеру выключена. | `enum` | `"never"` | перезапуск, только чтение |

## Сеть

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `network` | Network binding, routing, and socket-level configuration. | Network binding, routing, and socket-level configuration. | `map` | `—` | только чтение |
| `network.cache_public_ip_path` | Путь к файлу, в котором кэшируется определённый публичный IP. | Путь к файлу, в котором кэшируется определённый публичный IP. | `path` | `"cache/public_ip.txt"` | только чтение |
| `network.dns_overrides` | Переопределяет будущие запросы `host:port` через резолвер поколения, не меняя системный… | Переопределяет будущие запросы `host:port` через резолвер поколения, не меняя системный DNS. Имена сравниваются без учёта регистра, порт должен совпадать; при повторении пары имя/порт действует последняя запись. Изменения публикует существующий watcher, а установленные соединения сохраняют свои адреса назначения. | `array` | `[]` |  |
| `network.http_ip_detect_urls` | HTTP-эндпоинты, используемые для определения публичного IP | HTTP-эндпоинты, используемые для определения публичного IP (резервный вариант после STUN). | `array` | `["https://ifconfig.me/ip","https://api.ipify.org"]` | только чтение |
| `network.ipv4` | Включает возможность подключения по IPv4. | Включает возможность подключения по IPv4. | `bool` | `true` | перезапуск, только чтение |
| `network.ipv6` | Включает возможность подключения по IPv6. | Включает возможность подключения по IPv6. Если не задан - используется значение `false`. | `bool` | `false` | перезапуск, только чтение |
| `network.multipath` | Включает многопоточное | Включает многопоточное (multipath) сетевое поведение, если оно поддерживается платформой и средой выполняния. | `bool` | `false` | только чтение |
| `network.prefer` | Предпочтительный IP-протокол | Предпочтительный IP-протокол (IPv4 или IPv6) при выборе, если доступны оба. | `enum` | `4` | только чтение |
| `network.stun_servers` | Список STUN-серверов для определения публичного IP-адреса. | Список STUN-серверов для определения публичного IP-адреса. | `array` | `["stun.l.google.com:5349","stun1.l.google.com:3478","stun.gmx.net:3478","stun.l.google.com:19302","stun.1und1.de:3478","stun1.l.google.com:19302","stun2.l.google.com:19302","stun3.l.google.com:19302","stun4.l.google.com:19302","stun.services.mozilla.com:3478","stun.stunprotocol.org:3478","stun.nextcloud.com:3478","stun.voip.eutelia.it:3478"]` | только чтение |
| `network.stun_tcp_fallback` | Включает резервный TCP для STUN в случае недоступности UDP-соединения. | Включает резервный TCP для STUN в случае недоступности UDP-соединения. | `bool` | `true` | только чтение |
| `network.stun_use` | Глобальный переключатель STUN; | Глобальный переключатель STUN; если установлено значение «false», проверка STUN отключается и остается только обнаружение без STUN. | `bool` | `true` | только чтение |

## Сервер

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `server` | Server-side listener, fallback, and API configuration. | Server-side listener, fallback, and API configuration. | `map` | `—` | только чтение |
| `server.accept_permit_timeout_ms` | Максимальное время ожидания получения разрешения на подключение, прежде чем принятое со… | Максимальное время ожидания получения разрешения на подключение, прежде чем принятое соединение будет разорвано. | `int` | `250` | только чтение |
| `server.client_mss` | Управляет размером сегментов в клиентских соединениях. | Управляет размером сегментов в клиентских соединениях. По умолчанию значение применяется к TCP listener и действует в течение всего соединения. Если в Linux также задан `client_mss_bulk`, listener работает на bulk MSS, а Telemt пишет начальный аутентифицированный FakeTLS-ответ (`ServerHello`) или выбранную [`client_mss_prefix`](#client_mss_prefix) его часть кусками из user space, каждый из которых помещается в один сегмент при `client_mss`. Настройка не влияет на API, metrics, Unix sockets, Telegram upstreams, ME sockets и mask backend connections. Изменение требует перезапуска или повторного создания listener. | `string` | `—` | перезапуск, только чтение |
| `server.client_mss_bulk` | Включает экспериментальный профиль с двумя размерами. | Включает экспериментальный профиль с двумя размерами. Listener использует `client_mss_bulk` с самого начала соединения, включая получение `ClientHello`. Начальный аутентифицированный FakeTLS-ответ (`ServerHello`) или выбранная [`client_mss_prefix`](#client_mss_prefix) его часть отправляется записями с `MSG_EOR`, каждая из которых помещается в один сегмент при `client_mss` (за вычетом опции TCP timestamps, если она согласована, и не больше текущего send MSS соединения); остаток пишется на bulk MSS. MSS сокета не меняется: на установленном Linux-сокете `TCP_MAXSEG` не влияет на исходящие сегменты. TCP является потоком байтов: `MSG_EOR`, TCP offloads, потери и ретрансляции могут менять наблюдаемые границы capture, поэтому packet-capture release gate остаётся определяющим. Если параметр пуст или отсутствует, `client_mss` остаётся kernel MSS для всего соединения. Изменение требует restart/rebind listener. | `string` | `—` | перезапуск, только чтение |
| `server.listen_addr_ipv4` | Прослушиваемый адрес в формате IPv4 | Прослушиваемый адрес в формате IPv4 (не задавайте этот параметр, если необходимо отключить прослушивание по IPv4). | `string` | `"0.0.0.0"` | перезапуск, только чтение |
| `server.listen_addr_ipv6` | Прослушиваемый адрес в формате  IPv6 | Прослушиваемый адрес в формате  IPv6 (не задавайте этот параметр, если необходимо отключить прослушивание по IPv6). | `string` | `"::"` | перезапуск, только чтение |
| `server.listen_backlog` | Значение backlog, передаваемое в `listen | Значение backlog, передаваемое в `listen(2)` для TCP-сокетов. | `int` | `1024` | перезапуск, только чтение |
| `server.listen_tcp` | Явное переопределение включения или отключения TCP-прослушивания. | Явное переопределение включения или отключения TCP-прослушивания. | `bool` | `—` | перезапуск, только чтение |
| `server.listen_unix_sock` | Путь к Unix-сокету для прослушивания. | Путь к Unix-сокету для прослушивания. Если этот параметр задан, `server.listen_tcp` по умолчанию устанавливается в `false` (если только не переопределён явно). | `path` | `—` | перезапуск, только чтение |
| `server.listen_unix_sock_perm` | Необязательные права доступа для Unix-сокета, применяемые после биндинга через chmod. | Необязательные права доступа для Unix-сокета, применяемые после биндинга через chmod. Если параметр не указан, права не изменяются и используются настройки umask. | `string` | `—` | перезапуск, только чтение |
| `server.listeners` | Список адресов и портов, которые слушает telemt. | Список адресов и портов, которые слушает telemt. | `array` | `[]` | перезапуск |
| `server.listeners[].announce` | IP address or hostname to announce in proxy links. | IP address or hostname to announce in proxy links. Takes precedence over `announce_ip` if both are set. | `string` | `—` | перезапуск |
| `server.listeners[].announce_ip` | Deprecated: | Deprecated: Use `announce` instead. IP address to announce in proxy links. Migrated to `announce` automatically if `announce` is not set. | `string` | `—` | перезапуск |
| `server.listeners[].client_mss` | Per-listener client-facing TCP MSS preset or custom value. | Per-listener client-facing TCP MSS preset or custom value. Empty string disables MSS shaping for this listener. | `string` | `—` | перезапуск |
| `server.listeners[].ip` | Configuration value for server.listeners[].ip. | Configuration value for server.listeners[].ip. | `string` | `—` | перезапуск |
| `server.listeners[].port` | Per-listener TCP port. | Per-listener TCP port. If omitted, falls back to legacy `server.port`. | `int` | `—` | перезапуск |
| `server.listeners[].proxy_protocol` | Per-listener PROXY protocol override. | Per-listener PROXY protocol override. When set, overrides global server.proxy_protocol. | `bool` | `—` | перезапуск, расширенный |
| `server.listeners[].reuse_allow` | Allow multiple telemt instances to listen on the same IP:port | Allow multiple telemt instances to listen on the same IP:port (SO_REUSEPORT). Default is false for safety. | `bool` | `false` | перезапуск |
| `server.listeners[].synlimit` | Per-listener SYN limiter mode. | Per-listener SYN limiter mode. | `string` | `false` | перезапуск, расширенный |
| `server.listeners[].synlimit_burst` | Generic SYN-fix token-bucket burst size. | Generic SYN-fix token-bucket burst size. | `int` | `24` | перезапуск, расширенный |
| `server.listeners[].synlimit_hashlimit_expire_ms` | Hashlimit entry expiration in milliseconds for iptables/ip6tables rules. | Hashlimit entry expiration in milliseconds for iptables/ip6tables rules. | `int` | `60000` | перезапуск, расширенный |
| `server.listeners[].synlimit_hashlimit_size` | Hashlimit table size for iptables/ip6tables rules. | Hashlimit table size for iptables/ip6tables rules. | `int` | `32768` | перезапуск, расширенный |
| `server.listeners[].synlimit_hitcount` | Generic SYN-fix token-bucket rate amount. | Generic SYN-fix token-bucket rate amount. | `int` | `48` | перезапуск, расширенный |
| `server.listeners[].synlimit_ios_burst` | iOS-like SYN-fix token-bucket burst size. | iOS-like SYN-fix token-bucket burst size. | `int` | `24` | перезапуск, расширенный |
| `server.listeners[].synlimit_ios_hitcount` | iOS-like SYN-fix token-bucket rate amount. | iOS-like SYN-fix token-bucket rate amount. | `int` | `12` | перезапуск, расширенный |
| `server.listeners[].synlimit_ios_seconds` | iOS-like SYN-fix token-bucket rate interval. | iOS-like SYN-fix token-bucket rate interval. | `int` | `1` | перезапуск, расширенный |
| `server.listeners[].synlimit_seconds` | Generic SYN-fix token-bucket rate interval. | Generic SYN-fix token-bucket rate interval. | `int` | `60` | перезапуск, расширенный |
| `server.listeners[].transport` | Application protocol accepted by this listener. | Application protocol accepted by this listener. | `enum` | `"mtproxy"` | перезапуск |
| `server.listeners[].web_client_ip_source` | L7 header policy used only by WEB listeners. | L7 header policy used only by WEB listeners. | `enum` | `"x_forwarded_for"` | перезапуск |
| `server.listeners[].web_trusted_proxy_cidrs` | Immediate socket peers allowed to provide the WEB client identity header. | Immediate socket peers allowed to provide the WEB client identity header. | `array` | `[]` | перезапуск |
| `server.max_connections` | Максимальное количество одновременных клиентских соединений, включая клиентские сессии ME. | Максимальное количество одновременных клиентских соединений, включая клиентские сессии ME. При значении `0` отдельный лимит сессий ME не вводится; ограничения ресурсов ОС и остальные настроенные лимиты продолжают действовать. Изменение требует перезапуска процесса. Этот параметр не задаёт количество исходящих TCP-соединений пула ME. | `int` | `10000` | перезапуск, только чтение |
| `server.metrics_listen` | Полный адрес привязки метрик | Полный адрес привязки метрик (`IP:PORT`), переопределяет `metrics_port` и запускает прослушивание только на указанном адресе.. | `string` | `—` | перезапуск, только чтение |
| `server.metrics_port` | Порт для Prometheus-совместимого endpoint’а метрик. | Порт для Prometheus-совместимого endpoint’а метрик. При задании включает прослушивание метрик (поведение прослушивания может быть переопределено через `metrics_listen`). | `int` | `—` | перезапуск, только чтение |
| `server.metrics_whitelist` | Белый список CIDR для доступа к endpoint’у метрик. | Белый список CIDR для доступа к endpoint’у метрик. | `array` | `["127.0.0.1/32","::1/128"]` | только чтение |
| `server.port` | Main proxy listen port | Main proxy listen port (TCP). | `int` | `443` | перезапуск, только чтение |
| `server.proxy_protocol` | Включает поддержку разбора PROXY protocol от HAProxy | Включает поддержку разбора PROXY protocol от HAProxy (v1/v2) на входящих соединениях. При включении исходный IP клиента берётся из PROXY-заголовка. | `bool` | `false` | перезапуск, расширенный, только чтение |
| `server.proxy_protocol_header_timeout_ms` | Таймаут чтения и анализа заголовков протокола PROXY | Таймаут чтения и анализа заголовков протокола PROXY (мс). | `int` | `500` | расширенный, только чтение |
| `server.proxy_protocol_trusted_cidrs` | Список доверенных CIDR-диапазонов, которым разрешено передавать PROXY protocol-заголовки | Список доверенных CIDR-диапазонов, которым разрешено передавать PROXY protocol-заголовки (механизм безопасности). | `array` | `["0.0.0.0/0","::/0"]` | расширенный, только чтение |

## Control API

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `server.api` | Configuration value for server.api. | Configuration value for server.api. | `map` | `—` | только чтение |
| `server.api.auth_header` | Точное ожидаемое значение заголовка `Authorization` | Точное ожидаемое значение заголовка `Authorization` (static shared secret). | `string` | `—` | опасно, только чтение |
| `server.api.enabled` | Включает возможность управления через REST API. | Включает возможность управления через REST API. | `bool` | `true` | перезапуск, только чтение |
| `server.api.gray_action` | Действует только для прямых TCP-клиентов вне `whitelist`: | Действует только для прямых TCP-клиентов вне `whitelist`: `"drop"` закрывает соединение без HTTP-ответа, `"api"` возвращает структурированный `403 forbidden`, а `"200"` — пустой `200 OK` с `text/html; charset=utf-8`. Этот параметр не разрешает доступ к API. Клиенты из whitelist по-прежнему проходят аутентификацию и проверку режима read-only; пустой ответ не является JSON-подтверждением успеха. | `enum` | `"drop"` | только чтение |
| `server.api.listen` | Адрес биндинга API в формате `IP:PORT`. | Адрес биндинга API в формате `IP:PORT`. | `string` | `"0.0.0.0:9091"` | перезапуск, только чтение |
| `server.api.minimal_runtime_cache_ttl_ms` | Время жизни минимальных runtime-снимков | Время жизни минимальных runtime-снимков (в мс). | `int` | `1000` |  |
| `server.api.minimal_runtime_enabled` | Включает логику минимальных runtime-снимков endpoint’а. | Включает логику минимальных runtime-снимков endpoint’а. | `bool` | `true` |  |
| `server.api.read_only` | Переводит API в режим "только чтение". | Переводит API в режим "только чтение". | `bool` | `false` | только чтение |
| `server.api.request_body_limit_bytes` | Максимальный принимаемый размер тела HTTP-запроса | Максимальный принимаемый размер тела HTTP-запроса (в байтах). | `int` | `65536` | только чтение |
| `server.api.runtime_edge_cache_ttl_ms` | Время жизни кэша | Время жизни кэша (в миллисекундах) для агрегированных данных (payload’ов) runtime edge. | `int` | `1000` |  |
| `server.api.runtime_edge_enabled` | Включает runtime endpoint’ы для edge-данных | Включает runtime endpoint’ы для edge-данных (статистики/метрик). | `bool` | `false` |  |
| `server.api.runtime_edge_events_capacity` | Ёмкость кольцевого буфера для runtime edge-событий. | Ёмкость кольцевого буфера для runtime edge-событий. | `int` | `256` | перезапуск, только чтение |
| `server.api.runtime_edge_top_n` | Размер выборки Top-N для snapshot’ов рейтинга edge-соединений и TLS fingerprint’ов. | Размер выборки Top-N для snapshot’ов рейтинга edge-соединений и TLS fingerprint’ов. | `int` | `10` |  |
| `server.api.whitelist` | Список CIDR-адресов, которым разрешён доступ к API. | Список CIDR-адресов, которым разрешён доступ к API. | `array` | `["127.0.0.0/8"]` | только чтение |

## Conntrack

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `server.conntrack_control` | Runtime conntrack control and pressure policy. | Runtime conntrack control and pressure policy. | `map` | `—` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.backend` | Выбор набора инструментов для применения notrack-правил. | Выбор набора инструментов для применения notrack-правил. | `enum` | `"auto"` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.delete_budget_per_sec` | Максимальное количество попыток удаления через `conntrack -D` в секунду во время режима… | Максимальное количество попыток удаления через `conntrack -D` в секунду во время режима **conntrack pressure mode**. Ограничение реализовано через токен-бакет; применяется только к событиям закрытия с причинами **timeout**, **pressure** или **reset**. | `int` | `4096` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.hybrid_listener_ips` | Явный список прослушиваемых IP-адресов, к которым применяется notrack в hybrid-режиме | Явный список прослушиваемых IP-адресов, к которым применяется notrack в hybrid-режиме (разделяется на IPv4 и IPv6 правила). | `array` | `[]` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.inline_conntrack_control` | Главный переключатель для задачи conntrack-control: | Главный переключатель для задачи conntrack-control: согласовывает правила сетевого фильтра **raw/notrack** для входяшего трафика (см. `mode`), раз в секунду измеряет нагрузку и при активном режиме нагрузки может выполнять удаления через **`conntrack -D`** для подходящих событий закрытия соединений (см. `delete_budget_per_sec`). Если отключён (`false`), notrack-правила удаляются, а удаление при нагрузке отключается. | `bool` | `false` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.mode` | Режим conntrack для входящего трафика слушателей. | Режим conntrack для входящего трафика слушателей. | `enum` | `"tracked"` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.pressure_high_watermark_pct` | Порог входа в **conntrack pressure mode**. | Порог входа в **conntrack pressure mode**. Переход происходит при любом из следующих условий: заполненность соединений относительно `server.max_connections` (в процентах, если `max_connections > 0`), **использование файловых дескрипторов** относительно мягкого лимита `RLIMIT_NOFILE`, **ненулевое** значение `accept_permit_timeout` или дельта относитель счетчика **ME c2me send-full**. Сравниваются соответствующие проценты с верхней отметкой указанных параметров (см. update_pressure_state в conntrack_control.rs). | `int` | `85` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.pressure_low_watermark_pct` | Режим **conntrack pressure mode** отключается только после **трех** последовательных од… | Режим **conntrack pressure mode** отключается только после **трех** последовательных односекундных выборок, когда все сигналы находятся на уровне этой нижней границы или ниже, а дельты времени ожидания приема/ME-очереди равны нулю (гистерезис). | `int` | `70` | перезапуск, расширенный, только чтение |
| `server.conntrack_control.profile` | При активном режиме **conntrack pressure mode** граничивает таймауты для снижения нагру… | При активном режиме **conntrack pressure mode** граничивает таймауты для снижения нагрузки: idle-время клиента, таймауты активности direct relay и политики idle middle relay. Более агрессивные профили используют более короткие ограничения. | `enum` | `"balanced"` | перезапуск, расширенный, только чтение |

## Таймауты

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `timeouts` | Timeout values used by client, fallback, and upstream operations. | Timeout values used by client, fallback, and upstream operations. | `map` | `—` |  |
| `timeouts.client_ack` | Таймаут подтверждения | Таймаут подтверждения (ACK) от клиента в секундах. | `int` | `90` |  |
| `timeouts.client_first_byte_idle_secs` | Максимальное ожидание первого байта клиента до разбора рукопожатия, после обязательного… | Максимальное ожидание первого байта клиента до разбора рукопожатия, после обязательного PROXY-заголовка, если он используется. Это отдельный предел от `client_handshake` и таймаутов простоя при передаче данных. | `int` | `300` |  |
| `timeouts.client_handshake` | Таймаут выполнения "рукопожатия" для клиента | Таймаут выполнения "рукопожатия" для клиента (в секундах). | `int` | `60` |  |
| `timeouts.client_keepalive` | Таймаут keepalive для клиента.. | Таймаут keepalive для клиента.. | `int` | `15` |  |
| `timeouts.me_one_retry` | Лимит быстрых попыток переподключения в сценариях DC с единственным endpoint'ом. | Лимит быстрых попыток переподключения в сценариях DC с единственным endpoint'ом. | `int` | `12` |  |
| `timeouts.me_one_timeout_ms` | Таймаут на одну быструю попытку переподключения | Таймаут на одну быструю попытку переподключения (в миллисекундах) в логике reconnect для DC с единственным endpoint'ом. | `int` | `1200` |  |
| `timeouts.relay_client_idle_hard_secs` | Жёсткий порог простоя | Жёсткий порог простоя (в секундах) для неактивности uplink клиента в промежуточном узле. При достижении этого порога сессия принудительно закрывается. | `int` | `360` |  |
| `timeouts.relay_client_idle_soft_secs` | Мягкий порог простоя | Мягкий порог простоя (в секундах) для неактивности uplink клиента в промежуточном узле. При достижении этого порога сессия помечается как кандидат на простой и может быть удалена в зависимости от политики. | `int` | `120` |  |
| `timeouts.relay_idle_grace_after_downstream_activity_secs` | Дополнительный период отсрочки жёсткого простоя | Дополнительный период отсрочки жёсткого простоя (в секундах), добавляемый после недавней активности downstream. | `int` | `30` |  |
| `timeouts.relay_idle_policy_v2_enabled` | Включает политику простоя клиента для промежуточного узла. | Включает политику простоя клиента для промежуточного узла. | `bool` | `true` |  |

## Web (маскировка)

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `web` | WEB carrier ingress and public-site fallback configuration. | WEB carrier ingress and public-site fallback configuration. | `map` | `—` |  |
| `web.allow_wildcard_hosts` | Разрешает автоматические suffix- и catch-all-хосты. | Разрешает автоматические suffix- и catch-all-хосты. Требует перезапуска процесса. | `bool` | `false` | перезапуск |
| `web.carrier` | Единственный транспорт WEB, когда согласование выключено, и последний fallback при вклю… | Единственный транспорт WEB, когда согласование выключено, и последний fallback при включённом согласовании. | `enum` | `"https"` |  |
| `web.carrier_learning` | Включает ограниченное обучение транспортам внутри процесса для автоматических сессий. | Включает ограниченное обучение транспортам внутри процесса для автоматических сессий. | `bool` | `true` |  |
| `web.carrier_method` | HTTP-метод страницы моста для uplink и downlink, включая повторы. | HTTP-метод страницы моста для uplink и downlink, включая повторы. | `enum` | `"post"` |  |
| `web.carrier_negotiation_aggressiveness` | Порог доказательств для автоматического ранжирования транспортов. | Порог доказательств для автоматического ранжирования транспортов. | `enum` | `"conservative"` |  |
| `web.carriers` | Упорядоченный список транспортов для серверного согласования перед fallback-транспортом. | Упорядоченный список транспортов для серверного согласования перед fallback-транспортом. | `string` | `false` |  |
| `web.conveyor` | Включает согласованный ограниченный конвейер HTTP-запросов для новых WEB-сессий. | Включает согласованный ограниченный конвейер HTTP-запросов для новых WEB-сессий. | `bool` | `true` |  |
| `web.decoy_fasttrack_mode` | Политика быстрого пропуска заведомо невозможных bridge-запросов. | Политика быстрого пропуска заведомо невозможных bridge-запросов. Требует перезапуска. | `enum` | `"off"` | перезапуск |
| `web.enabled` | Разрешает выдачу новых bridge- и session-credentials WEB. | Разрешает выдачу новых bridge- и session-credentials WEB. | `bool` | `false` |  |
| `web.http_connection_capacity_action` | Что делать при исчерпании лимита принятых HTTP-соединений: | Что делать при исчерпании лимита принятых HTTP-соединений: drop, wait или respond. | `enum` | `"drop"` |  |
| `web.retry_jitter` | Additive HTTP retry jitter frozen into each generated bridge page. | Additive HTTP retry jitter frozen into each generated bridge page. | `map` | `—` |  |
| `web.retry_jitter.distribution` | Распределение вероятностей для каждой повторной попытки. | Распределение вероятностей для каждой повторной попытки. | `enum` | `"uniform"` |  |
| `web.retry_jitter.enabled` | Заменяет старый jitter, сохраняя базовую задержку повтора. | Заменяет старый jitter, сохраняя базовую задержку повтора. | `bool` | `false` |  |
| `web.retry_jitter.max_ms` | Максимальная добавочная задержка, не больше 30000 мс. | Максимальная добавочная задержка, не больше 30000 мс. | `int` | `250` |  |
| `web.retry_jitter.min_ms` | Минимальная добавочная задержка в миллисекундах. | Минимальная добавочная задержка в миллисекундах. | `int` | `0` |  |
| `web.retry_jitter.peak_ms` | Мода треугольного распределения; | Мода треугольного распределения; если не задана, берётся середина интервала. | `int` | `—` |  |
| `web.vhosts` | Точные имена хостов и wildcard-группы, обслуживаемые WEB-слушателями. | Точные имена хостов и wildcard-группы, обслуживаемые WEB-слушателями. | `array` | `[]` | расширенный |
| `web.vhosts[].base_path` | Optional canonical WEB endpoint prefix without surrounding slashes. | Optional canonical WEB endpoint prefix without surrounding slashes. | `path` | `""` | расширенный |
| `web.vhosts[].decoy` | Ordinary-site fallback shared by every hostname in this group. | Ordinary-site fallback shared by every hostname in this group. | `map` | `—` | расширенный |
| `web.vhosts[].decoy.directory` | Configuration value for web.vhosts[].decoy.directory. | Configuration value for web.vhosts[].decoy.directory. | `string` | `—` | расширенный |
| `web.vhosts[].decoy.index` | Configuration value for web.vhosts[].decoy.index. | Configuration value for web.vhosts[].decoy.index. | `string` | `"index.html"` | расширенный |
| `web.vhosts[].decoy.mode` | Configuration value for web.vhosts[].decoy.mode. | Configuration value for web.vhosts[].decoy.mode. | `enum` | `—` | расширенный |
| `web.vhosts[].decoy.resolve` | Configuration value for web.vhosts[].decoy.resolve. | Configuration value for web.vhosts[].decoy.resolve. | `enum` | `"never"` | расширенный |
| `web.vhosts[].decoy.upstream` | Configuration value for web.vhosts[].decoy.upstream. | Configuration value for web.vhosts[].decoy.upstream. | `string` | `—` | расширенный |
| `web.vhosts[].host` | Single exact or opted-in wildcard selector, mutually exclusive with `hosts`. | Single exact or opted-in wildcard selector, mutually exclusive with `hosts`. | `string` | `—` | расширенный |
| `web.vhosts[].hosts` | Non-empty selector list, normalized to lowercase ACE during validation. | Non-empty selector list, normalized to lowercase ACE during validation. | `array` | `—` | расширенный |
| `web.vhosts[].profiles` | Access profiles whose limits apply independently to each hostname. | Access profiles whose limits apply independently to each hostname. | `array` | `[]` | расширенный |
| `web.vhosts[].profiles[].max_sessions` | Optional per-profile live session ceiling. | Optional per-profile live session ceiling. | `int` | `—` | расширенный |
| `web.vhosts[].profiles[].max_streams` | Optional per-profile live logical-stream ceiling. | Optional per-profile live logical-stream ceiling. | `int` | `—` | расширенный |
| `web.vhosts[].profiles[].max_streams_per_session` | Optional per-profile stream ceiling for one session. | Optional per-profile stream ceiling for one session. | `int` | `—` | расширенный |
| `web.vhosts[].profiles[].secret_mode` | Exact client-facing secret representation advertised in WEB links. | Exact client-facing secret representation advertised in WEB links. | `enum` | `—` | опасно, расширенный |
| `web.vhosts[].profiles[].user` | Existing `[access.users]` key authenticated by the inner MTProxy handshake. | Existing `[access.users]` key authenticated by the inner MTProxy handshake. | `string` | `—` | расширенный |
| `web.vhosts[].public_addr` | Stable public destination tuple used by inner relay routing and KDF metadata. | Stable public destination tuple used by inner relay routing and KDF metadata. | `string` | `—` | расширенный |

## Отладка web

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `web.debug` | Hot-reloadable bounded server-side debug policy. | Hot-reloadable bounded server-side debug policy. | `map` | `—` | расширенный |
| `web.debug.body_capture` | Режим хранения тел запросов и ответов. | Режим хранения тел запросов и ответов. | `enum` | `"metadata"` | расширенный |
| `web.debug.body_prefix_bytes` | Максимальный сохраняемый префикс тела распознанного WEB-запроса. | Максимальный сохраняемый префикс тела распознанного WEB-запроса. | `int` | `4096` | расширенный |
| `web.debug.capture_frames` | Разбирает тела транспорта на ограниченные метаданные кадров. | Разбирает тела транспорта на ограниченные метаданные кадров. | `bool` | `true` | расширенный |
| `web.debug.capture_headers` | Сохраняет разрешённые заголовки и имена остальных заголовков. | Сохраняет разрешённые заголовки и имена остальных заголовков. | `bool` | `true` | расширенный |
| `web.debug.capture_lifecycle` | Записывает типизированные события моста, сессии, потока, рукопожатия и ретрансляции. | Записывает типизированные события моста, сессии, потока, рукопожатия и ретрансляции. | `bool` | `true` | расширенный |
| `web.debug.capture_timings` | Сохраняет тайминги обслуживания запроса и чтения тела. | Сохраняет тайминги обслуживания запроса и чтения тела. | `bool` | `true` | расширенный |
| `web.debug.decoy_body_prefix_bytes` | Максимальный сохраняемый префикс тела обычного decoy-трафика. | Максимальный сохраняемый префикс тела обычного decoy-трафика. | `int` | `4096` | расширенный |
| `web.debug.default_window_secs` | Окно наблюдения по умолчанию на странице статуса. | Окно наблюдения по умолчанию на странице статуса. | `int` | `180` | расширенный |
| `web.debug.enabled` | Включает сбор отладочных данных WEB внутри процесса. | Включает сбор отладочных данных WEB внутри процесса. | `bool` | `false` | расширенный |
| `web.debug.max_window_secs` | Максимальное окно наблюдения, которое принимает страница статуса. | Максимальное окно наблюдения, которое принимает страница статуса. | `int` | `3600` | расширенный |
| `web.debug.sideband` | Включает диагностические отчёты сгенерированного моста через HTTPS sideband. | Включает диагностические отчёты сгенерированного моста через HTTPS sideband. | `bool` | `false` | расширенный |

## Лимиты web

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `web.limits` | Hard process and protocol limits. | Hard process and protocol limits. | `map` | `—` | перезапуск, расширенный |
| `web.limits.carrier_batch_bytes` | Максимальный размер закодированного downlink-пакета за один poll. | Максимальный размер закодированного downlink-пакета за один poll. | `int` | `2097152` | перезапуск, расширенный |
| `web.limits.control_bytes_global` | Процессный запас байт только для управляющих кадров. | Процессный запас байт только для управляющих кадров. | `int` | `16777216` | перезапуск, расширенный |
| `web.limits.control_bytes_per_session` | Запас байт на сессию только для управляющих кадров. | Запас байт на сессию только для управляющих кадров. | `int` | `262144` | перезапуск, расширенный |
| `web.limits.debug_bytes_global` | Процессный лимит байт отладочных данных WEB. | Процессный лимит байт отладочных данных WEB. | `int` | `67108864` | перезапуск, расширенный |
| `web.limits.debug_records_capacity` | Максимальное число хранимых отладочных записей WEB. | Максимальное число хранимых отладочных записей WEB. | `int` | `65536` | перезапуск, расширенный |
| `web.limits.max_body_bytes` | Максимальный размер собираемого тела запроса транспорта. | Максимальный размер собираемого тела запроса транспорта. | `int` | `2097152` | перезапуск, расширенный |
| `web.limits.max_body_bytes_global` | Процессный резерв байт для собираемых тел запросов. | Процессный резерв байт для собираемых тел запросов. | `int` | `67108864` | перезапуск, расширенный |
| `web.limits.max_body_readers` | Сколько тел запросов можно одновременно собирать в процессе. | Сколько тел запросов можно одновременно собирать в процессе. | `int` | `32` | перезапуск, расширенный |
| `web.limits.max_bootstraps_global` | Процессный лимит живых bootstrap-credentials. | Процессный лимит живых bootstrap-credentials. | `int` | `512` | перезапуск, расширенный |
| `web.limits.max_bootstraps_per_ip` | Лимит живых bootstrap-credentials на один forwarded IP. | Лимит живых bootstrap-credentials на один forwarded IP. | `int` | `64` | перезапуск, расширенный |
| `web.limits.max_carrier_learning_entries` | Процессный лимит записей обучения транспортам. | Процессный лимит записей обучения транспортам. | `int` | `4096` | перезапуск, расширенный |
| `web.limits.max_frame_payload_bytes` | Максимальная полезная нагрузка одного WEB-кадра. | Максимальная полезная нагрузка одного WEB-кадра. | `int` | `1048576` | перезапуск, расширенный |
| `web.limits.max_frames_per_body` | Максимальное число кадров в одном теле транспорта. | Максимальное число кадров в одном теле транспорта. | `int` | `4096` | перезапуск, расширенный |
| `web.limits.max_header_bytes` | Максимальный размер заголовков одного HTTP-запроса. | Максимальный размер заголовков одного HTTP-запроса. | `int` | `16384` | перезапуск, расширенный |
| `web.limits.max_http_connections` | Процессный лимит принятых HTTP-соединений WEB. | Процессный лимит принятых HTTP-соединений WEB. | `int` | `1024` | перезапуск, расширенный |
| `web.limits.max_http_handlers` | Процессный лимит одновременно работающих HTTP-обработчиков. | Процессный лимит одновременно работающих HTTP-обработчиков. | `int` | `512` | перезапуск, расширенный |
| `web.limits.max_http_overload_connections` | Сколько перегруженных сокетов могут ждать или получить ответ с retry. | Сколько перегруженных сокетов могут ждать или получить ответ с retry. | `int` | `64` | перезапуск, расширенный |
| `web.limits.max_lane_open_waits_per_session` | Лимит downlink-опросов на сессию, ожидающих OPEN линии. | Лимит downlink-опросов на сессию, ожидающих OPEN линии. | `int` | `16` | перезапуск, расширенный |
| `web.limits.max_profiles` | Максимум точных привязок плюс один общий набор профилей на wildcard-группу. | Максимум точных привязок плюс один общий набор профилей на wildcard-группу. | `int` | `32` | перезапуск, расширенный |
| `web.limits.max_sessions_global` | Процессный лимит живых WEB-сессий. | Процессный лимит живых WEB-сессий. | `int` | `128` | перезапуск, расширенный |
| `web.limits.max_sessions_per_ip` | Лимит живых WEB-сессий на один forwarded IP. | Лимит живых WEB-сессий на один forwarded IP. | `int` | `16` | перезапуск, расширенный |
| `web.limits.max_static_bytes` | Максимум байт статических снимков, считается один раз на группу источников. | Максимум байт статических снимков, считается один раз на группу источников. | `int` | `67108864` | перезапуск, расширенный |
| `web.limits.max_static_file_bytes` | Максимальный размер одного статического файла. | Максимальный размер одного статического файла. | `int` | `8388608` | перезапуск, расширенный |
| `web.limits.max_static_files` | Максимум записей статических снимков на группу источников. | Максимум записей статических снимков на группу источников. | `int` | `4096` | перезапуск, расширенный |
| `web.limits.max_stream_handshakes` | Процессный лимит внутренних MTProxy-рукопожатий, получивших первый байт. | Процессный лимит внутренних MTProxy-рукопожатий, получивших первый байт. | `int` | `256` | перезапуск, расширенный |
| `web.limits.max_streams_global` | Процессный лимит живых логических потоков. | Процессный лимит живых логических потоков. | `int` | `4096` | перезапуск, расширенный |
| `web.limits.max_streams_per_session` | Лимит живых логических потоков на одну WEB-сессию. | Лимит живых логических потоков на одну WEB-сессию. | `int` | `128` | перезапуск, расширенный |
| `web.limits.max_tombstones_per_session` | Сколько идентификаторов закрытых потоков хранит одна сессия. | Сколько идентификаторов закрытых потоков хранит одна сессия. | `int` | `4096` | перезапуск, расширенный |
| `web.limits.max_vhosts` | Максимум конкретных имён хостов во всех WEB-группах. | Максимум конкретных имён хостов во всех WEB-группах. | `int` | `8` | перезапуск, расширенный |
| `web.limits.max_websocket_evictions_in_flight` | Сколько вытеснений WebSocket может выполняться одновременно. | Сколько вытеснений WebSocket может выполняться одновременно. | `int` | `8` | перезапуск, расширенный |
| `web.limits.memory_envelope_bytes` | Заявленный бюджет памяти процесса на HTTP, очереди, capabilities, обучение и статически… | Заявленный бюджет памяти процесса на HTTP, очереди, capabilities, обучение и статические снимки. | `int` | `1342177280` | перезапуск, расширенный |
| `web.limits.new_bootstraps_burst` | Пиковый процессный лимит выдачи bootstrap-credentials. | Пиковый процессный лимит выдачи bootstrap-credentials. | `int` | `256` | перезапуск, расширенный |
| `web.limits.new_bootstraps_per_minute` | Устойчивая скорость выдачи bootstrap-credentials в минуту. | Устойчивая скорость выдачи bootstrap-credentials в минуту. | `int` | `1200` | перезапуск, расширенный |
| `web.limits.new_sessions_burst` | Пиковый процессный лимит создания сессий. | Пиковый процессный лимит создания сессий. | `int` | `128` | перезапуск, расширенный |
| `web.limits.new_sessions_per_minute` | Устойчивая скорость создания сессий в минуту. | Устойчивая скорость создания сессий в минуту. | `int` | `600` | перезапуск, расширенный |
| `web.limits.new_streams_burst` | Пиковый процессный лимит создания логических потоков. | Пиковый процессный лимит создания логических потоков. | `int` | `512` | перезапуск, расширенный |
| `web.limits.new_streams_per_minute` | Устойчивая скорость создания логических потоков в минуту. | Устойчивая скорость создания логических потоков в минуту. | `int` | `6000` | перезапуск, расширенный |
| `web.limits.pending_bytes_global` | Процессный лимит байт данных и управления в очередях. | Процессный лимит байт данных и управления в очередях. | `int` | `536870912` | перезапуск, расширенный |
| `web.limits.pending_bytes_per_lane` | Сколько байт DATA может ждать в одной независимой линии. | Сколько байт DATA может ждать в одной независимой линии. | `int` | `8388608` | перезапуск, расширенный |
| `web.limits.pending_bytes_per_session` | Лимит байт данных и управления в очереди одной сессии. | Лимит байт данных и управления в очереди одной сессии. | `int` | `33554432` | перезапуск, расширенный |
| `web.limits.pending_items_global` | Процессный лимит элементов данных и управления в очередях. | Процессный лимит элементов данных и управления в очередях. | `int` | `262144` | перезапуск, расширенный |
| `web.limits.pending_items_per_lane` | Лимит элементов DATA в одной независимой линии. | Лимит элементов DATA в одной независимой линии. | `int` | `1024` | перезапуск, расширенный |
| `web.limits.pending_items_per_session` | Лимит элементов данных и управления в очереди одной сессии. | Лимит элементов данных и управления в очереди одной сессии. | `int` | `16384` | перезапуск, расширенный |
| `web.limits.websocket_admission_watermark_pct` | Процент использования WebSocket, после которого обычный приём начинает заменять старые… | Процент использования WebSocket, после которого обычный приём начинает заменять старые соединения. | `int` | `75` | перезапуск, расширенный |
| `web.limits.websocket_bytes_global` | Процессный подбюджет временных байт WebSocket внутри pending bytes. | Процессный подбюджет временных байт WebSocket внутри pending bytes. | `int` | `268435456` | перезапуск, расширенный |
| `web.limits.websocket_eviction_watermark_pct` | Процент использования WebSocket, после которого начинается вытеснение. | Процент использования WebSocket, после которого начинается вытеснение. | `int` | `90` | перезапуск, расширенный |
| `web.limits.websocket_http_connection_reserve` | Сколько HTTP-соединений должно оставаться доступным для WebSocket upgrade. | Сколько HTTP-соединений должно оставаться доступным для WebSocket upgrade. | `int` | `64` | перезапуск, расширенный |
| `web.limits.wildcard` | Bounds automatic wildcard derivation and positive capability retention. | Bounds automatic wildcard derivation and positive capability retention. | `map` | `—` | перезапуск, расширенный |
| `web.limits.wildcard.cache_bytes` | Максимум заряженных байт кеша wildcard, включая записи после вытеснения. | Максимум заряженных байт кеша wildcard, включая записи после вытеснения. | `int` | `8388608` | перезапуск, расширенный |
| `web.limits.wildcard.cache_hosts` | Максимум успешно аутентифицированных хостов в кеше; | Максимум успешно аутентифицированных хостов в кеше; 0 отключает хранение. | `int` | `256` | перезапуск, расширенный |
| `web.limits.wildcard.cold_hmac_burst` | Пиковый лимит холодных HMAC-вычислений. | Пиковый лимит холодных HMAC-вычислений. | `int` | `65536` | перезапуск, расширенный |
| `web.limits.wildcard.cold_hmac_per_minute` | Устойчивый лимит HMAC-вычислений в минуту. | Устойчивый лимит HMAC-вычислений в минуту. | `int` | `1000000` | перезапуск, расширенный |
| `web.limits.wildcard.max_profiles_per_request` | Максимальная стоимость полного перебора профилей и холодного вывода для одного запроса. | Максимальная стоимость полного перебора профилей и холодного вывода для одного запроса. | `int` | `256` | перезапуск, расширенный |
| `web.limits.wildcard.max_rules` | Максимум suffix- и catch-all-селекторов во всех группах источников. | Максимум suffix- и catch-all-селекторов во всех группах источников. | `int` | `32` | перезапуск, расширенный |

## Таймауты web

| Ключ | Название | Описание | Тип | По умолчанию | Флаги |
| --- | --- | --- | --- | --- | --- |
| `web.timeouts` | WEB lifecycle deadlines. | WEB lifecycle deadlines. | `map` | `—` |  |
| `web.timeouts.body_secs` | Предельное время сбора одного тела аутентифицированного запроса. | Предельное время сбора одного тела аутентифицированного запроса. | `int` | `30` |  |
| `web.timeouts.bootstrap_lifetime_secs` | Время жизни неиспользованного bootstrap-credential и маркера повторного закрытия. | Время жизни неиспользованного bootstrap-credential и маркера повторного закрытия. | `int` | `120` |  |
| `web.timeouts.bridge_recovery_secs` | Абсолютный бюджет восстановления моста после commit. | Абсолютный бюджет восстановления моста после commit. | `int` | `15` |  |
| `web.timeouts.bridge_request_secs` | Предельное время одной HTTP-попытки моста и получения тела ответа. | Предельное время одной HTTP-попытки моста и получения тела ответа. | `int` | `10` |  |
| `web.timeouts.bridge_retry_secs` | Абсолютный бюджет повторяемой HTTP-операции моста. | Абсолютный бюджет повторяемой HTTP-операции моста. | `int` | `90` |  |
| `web.timeouts.carrier_health_secs` | Интервал наблюдения после commit, необходимый для успешного обучения. | Интервал наблюдения после commit, необходимый для успешного обучения. | `int` | `30` |  |
| `web.timeouts.carrier_learning_secs` | Время жизни доказательств обучения транспортам внутри процесса. | Время жизни доказательств обучения транспортам внутри процесса. | `int` | `600` |  |
| `web.timeouts.carrier_negotiation_deadlines_secs` | Суммарные дедлайны попыток для до четырёх уникальных транспортов. | Суммарные дедлайны попыток для до четырёх уникальных транспортов. | `array` | `[3,5,8,12]` |  |
| `web.timeouts.carrier_probe_coalesce_ms` | Необязательная задержка, чтобы объединить первый OPEN с немедленной передачей DATA. | Необязательная задержка, чтобы объединить первый OPEN с немедленной передачей DATA. | `int` | `0` |  |
| `web.timeouts.decoy_header_secs` | Предельное время подключения к HTTP-decoy и получения заголовков. | Предельное время подключения к HTTP-decoy и получения заголовков. | `int` | `30` |  |
| `web.timeouts.decoy_resolve_secs` | Максимальное ожидание разрешения каждого уникального decoy-хоста при подготовке. | Максимальное ожидание разрешения каждого уникального decoy-хоста при подготовке. | `int` | `5` |  |
| `web.timeouts.header_secs` | Предельное время получения полного HTTP-заголовка запроса. | Предельное время получения полного HTTP-заголовка запроса. | `int` | `10` |  |
| `web.timeouts.http_idle_secs` | Максимальное время простоя keep-alive HTTP-соединения WEB. | Максимальное время простоя keep-alive HTTP-соединения WEB. | `int` | `75` |  |
| `web.timeouts.http_overload_timeout_ms` | Дедлайн ожидания или ответа для перегруженных HTTP-сокетов. | Дедлайн ожидания или ответа для перегруженных HTTP-сокетов. | `int` | `250` |  |
| `web.timeouts.lane_open_wait_secs` | Запас времени для downlink-опроса, который соревнуется с OPEN линии. | Запас времени для downlink-опроса, который соревнуется с OPEN линии. | `int` | `2` |  |
| `web.timeouts.long_poll_secs` | Максимальное ожидание одного пустого downlink long poll. | Максимальное ожидание одного пустого downlink long poll. | `int` | `25` |  |
| `web.timeouts.reconnect_grace_secs` | Максимальное время неактивности проверенного peer до закрытия сессии. | Максимальное время неактивности проверенного peer до закрытия сессии. | `int` | `120` | расширенный |
| `web.timeouts.shutdown_secs` | Максимальное мягкое ожидание закрытия WEB-соединений и задач процесса. | Максимальное мягкое ожидание закрытия WEB-соединений и задач процесса. | `int` | `15` |  |
| `web.timeouts.stream_first_byte_secs` | Абсолютный дедлайн получения первого байта внутреннего MTProxy. | Абсолютный дедлайн получения первого байта внутреннего MTProxy. | `int` | `30` |  |
| `web.timeouts.stream_handshake_secs` | Дедлайн от первого внутреннего байта до аутентификации MTProxy. | Дедлайн от первого внутреннего байта до аутентификации MTProxy. | `int` | `10` |  |
| `web.timeouts.websocket_backpressure_secs` | Максимальное ожидание прогресса очереди или бюджета WebSocket. | Максимальное ожидание прогресса очереди или бюджета WebSocket. | `int` | `30` | расширенный |
| `web.timeouts.websocket_eviction_secs` | Максимальное мягкое ожидание закрытия вытесняемого WebSocket. | Максимальное мягкое ожидание закрытия вытесняемого WebSocket. | `int` | `1` |  |
| `web.timeouts.websocket_open_secs` | Абсолютный дедлайн первого бинарного сообщения после upgrade. | Абсолютный дедлайн первого бинарного сообщения после upgrade. | `int` | `15` |  |
| `web.timeouts.websocket_upgrade_secs` | Максимальное ожидание передачи принятого WebSocket upgrade в Hyper. | Максимальное ожидание передачи принятого WebSocket upgrade в Hyper. | `int` | `5` |  |
| `web.timeouts.websocket_write_secs` | Максимальное ожидание завершения одной записи WebSocket. | Максимальное ожидание завершения одной записи WebSocket. | `int` | `30` |  |

