# 010 — Проверки: реальный IP клиента и NAT

## Пересборка web

```bash
cd /data/telemt-ui/deploy
docker compose build web
docker compose up -d web
docker compose ps web
curl -fsS http://127.0.0.1:8080/healthz
```

Результат: контейнер `tgadmin` пересоздан, статус `healthy`, `/healthz` — `ok`.

## Цепочка данных IP

1. SQLite, таблица `ip_history`:

```bash
sqlite3 -header -column deploy/data/tgadmin.db \
  "select c.username, h.ip, h.country_code,
          datetime(h.first_seen,'unixepoch') as first_seen,
          datetime(h.last_seen,'unixepoch') as last_seen
   from ip_history h left join clients c on c.id = h.client_id
   order by h.last_seen desc limit 30;"
```

Результат: у `Andrey` и `default` единственный IP `10.54.5.254`,
`country_code = local`.

2. Control API telemt:

```bash
TOKEN=$(awk -F'"' '/auth_header =/{print $2; exit}' deploy/telemt/telemt.toml)
curl -fsS -H "Authorization: $TOKEN" \
  http://172.22.0.2:9091/v1/stats/users/active-ips
curl -fsS -H "Authorization: $TOKEN" \
  http://172.22.0.2:9091/v1/users
```

Результат:

- `/v1/stats/users/active-ips`: `Andrey → ["10.54.5.254"]`;
- `/v1/users`: `active_unique_ips_list = ["10.54.5.254"]`,
  `recent_unique_ips_list = []`.

Значит, telemt уже получает соединение с `10.54.5.254`; UI и collector
ничего не подменяют.

3. Логи telemt:

```bash
docker logs --since=24h telemt 2>&1 | grep '10.54.5.254'
```

Результат: входящие соединения имеют `peer=10.54.5.254:<port>`.

4. Сеть хоста:

```bash
ip -br addr
ip route
ip neigh show 10.54.5.254
```

Результат:

- хост: `10.54.5.40/24`;
- шлюз по умолчанию: `10.54.5.254`;
- MAC шлюза `e4:8d:8c:2d:99:12` — OUI `Routerboard.com` (MikroTik).

5. NAT на хосте и в Docker:

```bash
iptables-save
nft list ruleset
```

Результат: для входящего 443 есть только Docker DNAT
(`443 → 172.22.0.2:443`) и MASQUERADE для docker-подсетей. Правила,
которое меняло бы source IP внешних клиентов на `10.54.5.254`, на хосте нет.
Следовательно, source NAT выполняется на роутере `10.54.5.254`.

6. Косвенное подтверждение по web-аудиту:

```bash
sqlite3 -header -column deploy/data/tgadmin.db \
  "select actor_ip, count(*) as n from audit_events group by actor_ip order by n desc;"
```

Результат: LAN-доступы имеют `10.54.5.45`, а часть внешних — `10.54.5.254`.
То есть роутер подменяет source IP и для других проброшенных портов.

## Вывод проверки

Проблема не в UI, API или collector: они показывают ровно то, что сообщает
telemt. Реальный IP клиента теряется до telemt на NAT-роутере MikroTik
`10.54.5.254`.
