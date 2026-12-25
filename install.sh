#!/usr/bin/env bash
# telemt-ui installer: deploy telemt + telemt-ui in exactly two containers.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEPLOY_DIR="$ROOT_DIR/deploy"
ENV_FILE="$DEPLOY_DIR/.env"
COMPOSE_FILE="$DEPLOY_DIR/docker-compose.yml"
TELEMT_DIR="$DEPLOY_DIR/telemt"
TELEMT_CONFIG="$TELEMT_DIR/telemt.toml"
TELEMT_TEMPLATE="$TELEMT_DIR/telemt.toml.example"
PROXY_SECRET="$TELEMT_DIR/secret"

NON_INTERACTIVE=0
FORCE=0
NO_START=0

# Должно совпадать с auth.MinPasswordLen в internal/auth/password.go.
MIN_PASSWORD_LEN=5

usage() {
  cat <<'EOF'
Использование: ./install.sh [--non-interactive] [--force] [--no-start]

  --non-interactive  не задавать вопросы, брать значения из env/дефолтов
  --force            перегенерировать telemt.toml и selfsigned-сертификат
                     (секреты и рабочие ключи сохраняются)
  --no-start         подготовить файлы, но не запускать контейнеры
  -h, --help         показать эту справку

Переменные для --non-interactive:
  TELEMT_UI_PORT, TELEMT_UI_CONTAINER_PORT, TELEMT_UI_BASE_URL,
  TELEMT_PUBLIC_HOST, TELEMT_PUBLIC_PORT, TELEMT_API_URL,
  TELEMT_UI_ALLOWED_CIDRS, TELEMT_UI_TLS_MODE (selfsigned|custom),
  TELEMT_UI_TLS_CERT_SRC, TELEMT_UI_TLS_KEY_SRC, TELEMT_UI_ADMIN_PASSWORD.

Сертификаты: панель всегда работает только по HTTPS. Установщик ищет
готовую пару PEM в ./ssl (fullchain.pem+privkey.pem, cert.pem+privkey.pem
или cert.pem+key.pem) и копирует её в deploy/data/tls/custom-*.pem.
Если пары нет — генерируется самоподписанный сертификат в deploy/data/tls/.
EOF
}

log() { printf '[install] %s\n' "$*"; }
die() { printf '[install] ошибка: %s\n' "$*" >&2; exit 1; }

trim() {
  local s="$1"
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]}"}"
  printf '%s' "$s"
}

is_ipv4() {
  local ip="$1" o
  [[ "$ip" =~ ^([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})$ ]] || return 1
  for o in "${BASH_REMATCH[@]:1}"; do
    [ "$((10#$o))" -le 255 ] || return 1
  done
  return 0
}

is_ipv6() {
  local h="$1" left right
  [[ "$h" == *:* ]] || return 1
  [[ "$h" =~ ^[0-9A-Fa-f:.]+$ ]] || return 1
  case "$h" in *:::* ) return 1 ;; esac
  if [[ "$h" == *::* ]]; then
    left="${h%%::*}"
    right="${h#*::}"
    case "$right" in *::*) return 1 ;; esac
    [ -z "$left" ] || [[ "$left" =~ ^[0-9A-Fa-f]+(:[0-9A-Fa-f]+)*$ ]] || return 1
    [ -z "$right" ] || [[ "$right" =~ ^[0-9A-Fa-f]+(:[0-9A-Fa-f]+)*$ ]] || return 1
    return 0
  fi
  [[ "$h" =~ ^[0-9A-Fa-f]+(:[0-9A-Fa-f]+)+$ ]]
}

valid_hostname() {
  local h="$1"
  [ -n "$h" ] && [ "${#h}" -le 253 ] || return 1
  [[ "$h" =~ ^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$ ]]
}

valid_host() {
  local h="$1" bare
  [ -n "$h" ] || return 1
  if is_ipv4 "$h" || is_ipv6 "$h"; then
    return 0
  fi
  case "$h" in
    \[*\])
      bare="${h#[}"
      bare="${bare%]}"
      is_ipv6 "$bare"
      return
      ;;
  esac
  valid_hostname "$h"
}

valid_domain() {
  valid_hostname "$1"
}

valid_cidr() {
  local item="$1" addr prefix
  case "$item" in
    */*) ;;
    *) return 1 ;;
  esac
  addr="${item%/*}"
  prefix="${item##*/}"
  case "$prefix" in
    ''|*[!0-9]*) return 1 ;;
  esac
  if is_ipv4 "$addr"; then
    [ "$((10#$prefix))" -le 32 ]
    return
  fi
  if is_ipv6 "$addr"; then
    [ "$((10#$prefix))" -le 128 ]
    return
  fi
  return 1
}

validate_cidr_list() {
  local name="$1" raw="$2" item
  [ -n "$raw" ] || return 0
  local IFS=','
  for item in $raw; do
    item="$(trim "$item")"
    [ -n "$item" ] || continue
    valid_cidr "$item" || die "$name: некорректный CIDR «$item»"
  done
}

src_pair_valid() {
  [ -n "${TLS_SRC_CERT:-}" ] && [ -n "${TLS_SRC_KEY:-}" ] &&
    [ -f "$TLS_SRC_CERT" ] && [ -r "$TLS_SRC_CERT" ] && [ -s "$TLS_SRC_CERT" ] &&
    [ -f "$TLS_SRC_KEY" ] && [ -r "$TLS_SRC_KEY" ] && [ -s "$TLS_SRC_KEY" ]
}

find_ssl_pair() {
  local pair cand_cert cand_key
  for pair in \
    "$ROOT_DIR/ssl/fullchain.pem:$ROOT_DIR/ssl/privkey.pem" \
    "$ROOT_DIR/ssl/cert.pem:$ROOT_DIR/ssl/privkey.pem" \
    "$ROOT_DIR/ssl/cert.pem:$ROOT_DIR/ssl/key.pem"; do
    cand_cert="${pair%%:*}"
    cand_key="${pair#*:}"
    if [ -f "$cand_cert" ] && [ -r "$cand_cert" ] && [ -s "$cand_cert" ] &&
       [ -f "$cand_key" ] && [ -r "$cand_key" ] && [ -s "$cand_key" ]; then
      TLS_SRC_CERT="$cand_cert"
      TLS_SRC_KEY="$cand_key"
      return 0
    fi
  done
  return 1
}

load_env_defaults() {
  [ -f "$ENV_FILE" ] || return 0
  local -A __install_saved=()
  local __install_key
  while IFS= read -r __install_key; do
    case "$__install_key" in
      TELEMT_*|TGADMIN_*|DOCKER_GID)
        __install_saved["$__install_key"]="${!__install_key}"
        ;;
    esac
  done < <(compgen -e)
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
  if [ "${#__install_saved[@]}" -gt 0 ]; then
    for __install_key in "${!__install_saved[@]}"; do
      printf -v "$__install_key" '%s' "${__install_saved[$__install_key]}"
      export "${__install_key?}"
    done
  fi
}

while [ $# -gt 0 ]; do
  case "$1" in
    --non-interactive) NON_INTERACTIVE=1 ;;
    --force) FORCE=1 ;;
    --no-start) NO_START=1 ;;
    -h|--help) usage; exit 0 ;;
    *) printf 'Неизвестный аргумент: %s\n\n' "$1" >&2; usage; exit 2 ;;
  esac
  shift
done

command -v docker >/dev/null 2>&1 || die "не найден docker"
docker compose version >/dev/null 2>&1 || die "не найден docker compose"
command -v openssl >/dev/null 2>&1 || die "не найден openssl"

mkdir -p "$DEPLOY_DIR" "$TELEMT_DIR"

# Migrate keys from the old TGADMIN_* prefix, keeping their values.
if [ -f "$ENV_FILE" ] && grep -q '^TGADMIN_' "$ENV_FILE"; then
  sed -i 's/^TGADMIN_/TELEMT_UI_/' "$ENV_FILE"
  log "Ключи TGADMIN_* в $ENV_FILE переименованы в TELEMT_UI_*"
fi

if [ -n "${TELEMT_UI_TLS_MODE:-}" ]; then
  TLS_MODE_FROM_ENV=1
else
  TLS_MODE_FROM_ENV=0
fi
load_env_defaults

current() {
  local key="$1" legacy value
  value="${!key:-}"
  if [ -z "$value" ]; then
    case "$key" in
      TELEMT_UI_*) legacy="TGADMIN_${key#TELEMT_UI_}" ;;
      *) legacy="" ;;
    esac
    if [ -n "$legacy" ]; then
      value="${!legacy:-}"
    fi
  fi
  printf '%s' "$value"
}

sh_quote() {
  local s="$1"
  s="${s//\\/\\\\}"
  s="${s//\"/\\\"}"
  s="${s//\$/\\\$}"
  s="${s//\`/\\\`}"
  printf '"%s"' "$s"
}

# Read an active "key = \"value\"" from a TOML section (first match).
toml_section_value() {
  local file="$1" section="$2" key="$3"
  [ -f "$file" ] || return 0
  awk -v section="$section" -v key="$key" '
    { sub(/\r$/, "", $0) }
    /^[ \t]*\[/ {
      hdr = $0
      sub(/[ \t]*#.*$/, "", hdr)
      sub(/^[ \t]+/, "", hdr)
      sub(/[ \t]+$/, "", hdr)
      in_section = (hdr == section)
      next
    }
    in_section && $0 ~ ("^[ \t]*" key "[ \t]*=") {
      v = $0
      sub(/^[^=]*=[ \t]*/, "", v)
      sub(/[ \t]+#.*$/, "", v)
      gsub(/^"/, "", v)
      gsub(/"$/, "", v)
      print v
      exit
    }
  ' "$file"
}

set_env_value() {
  local file="$1" key="$2" value="$3" tmp line found=0
  [ -f "$file" ] || return 0
  tmp="$(mktemp "${file}.XXXXXX")"
  while IFS= read -r line || [ -n "$line" ]; do
    if [ "${line%%=*}" = "$key" ]; then
      printf '%s=%s\n' "$key" "$(sh_quote "$value")"
      found=1
    else
      printf '%s\n' "$line"
    fi
  done <"$file" >"$tmp"
  if [ "$found" -eq 0 ]; then
    printf '%s=%s\n' "$key" "$(sh_quote "$value")" >>"$tmp"
  fi
  mv "$tmp" "$file"
  chmod 600 "$file"
}

read_secret() {
  local prompt="$1" value
  if ! read -rsp "$prompt: " value; then
    printf '\n' >&2
    return 1
  fi
  printf '\n' >&2
  printf '%s' "$value"
}

ask() {
  local var="$1" prompt="$2" def="$3" cur ans
  cur="$(current "$var")"
  [ -n "$cur" ] && def="$cur"
  if [ "$NON_INTERACTIVE" -eq 1 ] || [ ! -t 0 ]; then
    printf '%s' "$def"
    return
  fi
  read -rp "$prompt [$def]: " ans || true
  printf '%s' "${ans:-$def}"
}

detect_host() {
  if [ -n "$(current TELEMT_PUBLIC_HOST)" ]; then
    current TELEMT_PUBLIC_HOST
    return
  fi
  if command -v curl >/dev/null 2>&1; then
    local ip
    ip="$(curl -fsS --max-time 5 https://api.ipify.org 2>/dev/null || true)"
    if [ -n "$ip" ]; then
      printf '%s' "$ip"
      return
    fi
  fi
  hostname -I 2>/dev/null | awk '{print $1}'
}

log "Сбор параметров"
DEFAULT_CONTAINER_PORT="$(current TELEMT_UI_CONTAINER_PORT)"
[ -n "$DEFAULT_CONTAINER_PORT" ] || DEFAULT_CONTAINER_PORT=8080
CONTAINER_PORT="$(ask TELEMT_UI_CONTAINER_PORT 'Порт UI внутри контейнера' "$DEFAULT_CONTAINER_PORT")"
DEFAULT_UI_PORT="$(current TELEMT_UI_PORT)"
[ -n "$DEFAULT_UI_PORT" ] || DEFAULT_UI_PORT="$CONTAINER_PORT"
UI_PORT="$(ask TELEMT_UI_PORT 'Порт UI на хосте (публикация)' "$DEFAULT_UI_PORT")"
TELEMT_UI_BASE_URL="$(ask TELEMT_UI_BASE_URL 'Внешний адрес UI' "https://localhost:$UI_PORT")"
TELEMT_UI_BASE_URL="$(trim "$TELEMT_UI_BASE_URL")"
base_rest=""
if [[ "$TELEMT_UI_BASE_URL" == *://* ]]; then
  base_scheme="${TELEMT_UI_BASE_URL%%://*}"
  base_scheme="${base_scheme,,}"
  if [ "$base_scheme" = "http" ] || [ "$base_scheme" = "https" ]; then
    base_rest="${TELEMT_UI_BASE_URL#*://}"
  fi
else
  base_rest="${TELEMT_UI_BASE_URL#//}"
fi
base_host="${base_rest%%/*}"
base_path="${base_rest#"$base_host"}"
while [ "${base_path%/}" != "$base_path" ]; do
  base_path="${base_path%/}"
done
case "$base_host" in
  ''|:*|*[[:space:]]*) base_host="" ;;
esac
if [ -z "$base_host" ]; then
  if [ -n "$TELEMT_UI_BASE_URL" ]; then
    log "Некорректный TELEMT_UI_BASE_URL — используется https://localhost:$UI_PORT"
  fi
  TELEMT_UI_BASE_URL="https://localhost:$UI_PORT"
else
  TELEMT_UI_BASE_URL="https://${base_host}${base_path}"
fi
LINK_HOST="$(ask TELEMT_PUBLIC_HOST 'Адрес для ссылок (домен или IP)' "$(detect_host)")"
LINK_PORT="$(ask TELEMT_PUBLIC_PORT 'Порт для ссылок' '443')"
TELEMT_API_URL="$(ask TELEMT_API_URL 'Адрес Control API telemt' 'http://telemt:9091')"
TELEMT_UI_ALLOWED_CIDRS="$(ask TELEMT_UI_ALLOWED_CIDRS 'Разрешённые сети для UI' '127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16')"
TRUSTED_PROXIES="$(current TELEMT_UI_TRUSTED_PROXIES)"
# Панель всегда работает только по HTTPS. Готовая пара ищется в ./ssl
# (или в TELEMT_UI_TLS_CERT_SRC/KEY_SRC), иначе генерируется самоподписанная.
TLS_SRC_CERT="$(current TELEMT_UI_TLS_CERT_SRC)"
TLS_SRC_KEY="$(current TELEMT_UI_TLS_KEY_SRC)"
REQUESTED_TLS_MODE=""
if [ "$TLS_MODE_FROM_ENV" -eq 1 ]; then
  REQUESTED_TLS_MODE="$(trim "$(current TELEMT_UI_TLS_MODE)")"
  REQUESTED_TLS_MODE="${REQUESTED_TLS_MODE,,}"
  case "$REQUESTED_TLS_MODE" in
    selfsigned|custom) ;;
    *) die "TELEMT_UI_TLS_MODE должен быть selfsigned|custom" ;;
  esac
fi
case "$REQUESTED_TLS_MODE" in
  selfsigned)
    TLS_MODE=selfsigned
    TLS_SRC_CERT=""
    TLS_SRC_KEY=""
    ;;
  custom)
    if ! src_pair_valid; then
      TLS_SRC_CERT=""
      TLS_SRC_KEY=""
      if ! find_ssl_pair; then
        die "TELEMT_UI_TLS_MODE=custom: не найдена пара сертификат/ключ в TELEMT_UI_TLS_CERT_SRC/KEY_SRC или ./ssl"
      fi
    fi
    TLS_MODE=custom
    log "Сертификат и ключ найдены: $TLS_SRC_CERT, $TLS_SRC_KEY"
    ;;
  *)
    if [ -n "$TLS_SRC_CERT" ] || [ -n "$TLS_SRC_KEY" ]; then
      if ! src_pair_valid; then
        log "Предупреждение: TELEMT_UI_TLS_CERT_SRC/KEY_SRC не читаются — ищу ./ssl или selfsigned"
        TLS_SRC_CERT=""
        TLS_SRC_KEY=""
      fi
    fi
    if [ -n "$TLS_SRC_CERT" ] && [ -n "$TLS_SRC_KEY" ]; then
      TLS_MODE=custom
      log "Сертификат и ключ найдены: $TLS_SRC_CERT, $TLS_SRC_KEY"
    elif find_ssl_pair; then
      TLS_MODE=custom
      log "Сертификат и ключ найдены: $TLS_SRC_CERT, $TLS_SRC_KEY"
    else
      TLS_MODE=selfsigned
    fi
    ;;
esac
TLS_DOMAIN="$(ask TELEMT_TLS_DOMAIN 'Домен маскировки Fake-TLS' 'petrovich.ru')"

LINK_HOST="$(trim "$LINK_HOST")"
if [[ "$LINK_HOST" == \[*\] ]]; then
  LINK_HOST="${LINK_HOST#[}"
  LINK_HOST="${LINK_HOST%]}"
fi
TLS_DOMAIN="$(trim "$TLS_DOMAIN")"
TELEMT_API_URL="$(trim "$TELEMT_API_URL")"
TELEMT_UI_ALLOWED_CIDRS="$(trim "$TELEMT_UI_ALLOWED_CIDRS")"
TRUSTED_PROXIES="$(trim "$TRUSTED_PROXIES")"
valid_host "$LINK_HOST" || die "TELEMT_PUBLIC_HOST должен быть корректным доменом или IP"
valid_domain "$TLS_DOMAIN" || die "TELEMT_TLS_DOMAIN должен быть корректным доменом"
case "$TELEMT_API_URL" in
  http://?*|https://?*) ;;
  *) die "TELEMT_API_URL должен начинаться с http:// или https://" ;;
esac
case "$TELEMT_API_URL" in
  *[[:space:]]*) die "TELEMT_API_URL не должен содержать пробелы" ;;
esac
case "$TELEMT_API_URL" in
  *'"'*) die "TELEMT_API_URL содержит недопустимые символы" ;;
esac
case "$TELEMT_API_URL" in
  *"'"*) die "TELEMT_API_URL содержит недопустимые символы" ;;
esac
case "$TELEMT_API_URL" in
  *"\\"*) die "TELEMT_API_URL содержит недопустимые символы" ;;
esac
validate_cidr_list TELEMT_UI_ALLOWED_CIDRS "$TELEMT_UI_ALLOWED_CIDRS"
validate_cidr_list TELEMT_UI_TRUSTED_PROXIES "$TRUSTED_PROXIES"

case "$LINK_PORT" in
  ''|*[!0-9]*) die "TELEMT_PUBLIC_PORT должен быть числом" ;;
esac
if [ "$LINK_PORT" -lt 1 ] || [ "$LINK_PORT" -gt 65535 ]; then
  die "TELEMT_PUBLIC_PORT вне диапазона 1..65535"
fi
for pair in "TELEMT_UI_PORT:$UI_PORT" "TELEMT_UI_CONTAINER_PORT:$CONTAINER_PORT"; do
  name="${pair%%:*}"
  value="${pair#*:}"
  case "$value" in
    ''|*[!0-9]*) die "$name должен быть числом" ;;
  esac
  if [ "$value" -lt 1 ] || [ "$value" -gt 65535 ]; then
    die "$name вне диапазона 1..65535"
  fi
done
case "$TLS_MODE" in
  selfsigned|custom) ;;
  *) die "TELEMT_UI_TLS_MODE должен быть selfsigned|custom" ;;
esac

gen_secret() { openssl rand -base64 32 | tr -d '\n'; }

# Working keys from an existing telemt.toml are authoritative: keep them so a
# reinstall/--force does not break the running proxy or Control API auth.
EXISTING_AUTH=""
EXISTING_DEFAULT=""
if [ -s "$TELEMT_CONFIG" ]; then
  EXISTING_AUTH="$(toml_section_value "$TELEMT_CONFIG" "[server.api]" "auth_header")"
  EXISTING_DEFAULT="$(toml_section_value "$TELEMT_CONFIG" "[access.users]" "default")"
  if [ "$EXISTING_AUTH" = "..." ]; then EXISTING_AUTH=""; fi
  if [ "$EXISTING_DEFAULT" = "..." ]; then EXISTING_DEFAULT=""; fi
fi

TELEMT_UI_SECRET_KEY="$(current TELEMT_UI_SECRET_KEY)"
if [ -z "$TELEMT_UI_SECRET_KEY" ]; then
  TELEMT_UI_SECRET_KEY="$(gen_secret)"
fi
TELEMT_UI_TOTP_KEY="$(current TELEMT_UI_TOTP_KEY)"
if [ -z "$TELEMT_UI_TOTP_KEY" ]; then
  TELEMT_UI_TOTP_KEY="$(gen_secret)"
fi

if [ -n "$EXISTING_AUTH" ]; then
  TELEMT_API_TOKEN="$EXISTING_AUTH"
else
  TELEMT_API_TOKEN="$(current TELEMT_API_TOKEN)"
  if [ -z "$TELEMT_API_TOKEN" ]; then
    TELEMT_API_TOKEN="$(gen_secret)"
  fi
fi
if [ -n "$EXISTING_DEFAULT" ]; then
  TELEMT_DEFAULT_USER_SECRET="$EXISTING_DEFAULT"
else
  TELEMT_DEFAULT_USER_SECRET="$(current TELEMT_DEFAULT_USER_SECRET)"
  if [ -z "$TELEMT_DEFAULT_USER_SECRET" ]; then
    TELEMT_DEFAULT_USER_SECRET="$(openssl rand -hex 16)"
  fi
fi

TELEMT_UI_TLS_CERT=""
TELEMT_UI_TLS_KEY=""
src_cert=""
src_key=""
TLS_DIR_CONTAINER="$(trim "$(current TELEMT_UI_TLS_DIR)")"
[ -n "$TLS_DIR_CONTAINER" ] || TLS_DIR_CONTAINER="/var/lib/telemt-ui/tls"
while [ "${TLS_DIR_CONTAINER%/}" != "$TLS_DIR_CONTAINER" ] && [ "$TLS_DIR_CONTAINER" != "/" ]; do
  TLS_DIR_CONTAINER="${TLS_DIR_CONTAINER%/}"
done
case "$TLS_DIR_CONTAINER" in
  *[[:space:]]*) die "TELEMT_UI_TLS_DIR не должен содержать пробелы" ;;
  /var/lib/telemt-ui/*) ;;
  *) die "TELEMT_UI_TLS_DIR должен находиться внутри /var/lib/telemt-ui (монтируется ./data)" ;;
esac
case "/$TLS_DIR_CONTAINER/" in
  */../*|*/./*) die "TELEMT_UI_TLS_DIR содержит недопустимый путь" ;;
esac
TLS_DIR_HOST="$DEPLOY_DIR/data/${TLS_DIR_CONTAINER#/var/lib/telemt-ui/}"
mkdir -p "$TLS_DIR_HOST"
case "$TLS_MODE" in
  selfsigned)
    cert="$TLS_DIR_HOST/cert.pem"
    key="$TLS_DIR_HOST/key.pem"
    if [ "$FORCE" -eq 1 ] || [ ! -s "$cert" ] || [ ! -s "$key" ]; then
      log "Генерация самоподписанного сертификата в $TLS_DIR_HOST"
      host_for_san="$LINK_HOST"
      san="DNS:$host_for_san"
      if is_ipv4 "$host_for_san" || is_ipv6 "$host_for_san"; then
        san="IP:$host_for_san"
      fi
      openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 825 \
        -keyout "$key" -out "$cert" \
        -subj "/CN=$host_for_san" \
        -addext "subjectAltName=$san" >/dev/null 2>&1
      chmod 644 "$cert"
      chmod 600 "$key"
    fi
    TELEMT_UI_TLS_CERT="$TLS_DIR_CONTAINER/cert.pem"
    TELEMT_UI_TLS_KEY="$TLS_DIR_CONTAINER/key.pem"
    ;;
  custom)
    src_cert="$TLS_SRC_CERT"
    src_key="$TLS_SRC_KEY"
    if ! openssl x509 -in "$src_cert" -noout >/dev/null 2>&1; then
      die "не удалось прочитать PEM-сертификат: $src_cert"
    fi
    if ! openssl pkey -in "$src_key" -noout >/dev/null 2>&1; then
      die "не удалось прочитать PEM-ключ: $src_key"
    fi
    cert_pub="$(openssl x509 -in "$src_cert" -noout -pubkey 2>/dev/null | openssl pkey -pubin -outform DER 2>/dev/null | openssl dgst -sha256 2>/dev/null || true)"
    key_pub="$(openssl pkey -in "$src_key" -pubout -outform DER 2>/dev/null | openssl dgst -sha256 2>/dev/null || true)"
    if [ -z "$cert_pub" ] || [ "$cert_pub" != "$key_pub" ]; then
      die "сертификат и ключ не подходят друг другу"
    fi
    copied_cert="$TLS_DIR_HOST/custom-cert.pem"
    copied_key="$TLS_DIR_HOST/custom-key.pem"
    log "Копирование сертификата в $TLS_DIR_HOST"
    cp -f -- "$src_cert" "$copied_cert"
    cp -f -- "$src_key" "$copied_key"
    chmod 644 "$copied_cert"
    chmod 600 "$copied_key"
    TELEMT_UI_TLS_CERT="$TLS_DIR_CONTAINER/custom-cert.pem"
    TELEMT_UI_TLS_KEY="$TLS_DIR_CONTAINER/custom-key.pem"
    ;;
esac

if [ "$(id -u)" -eq 0 ]; then
  TELEMT_UI_UID="$(current TELEMT_UI_UID)"; [ -n "$TELEMT_UI_UID" ] || TELEMT_UI_UID=65532
  TELEMT_UI_GID="$(current TELEMT_UI_GID)"; [ -n "$TELEMT_UI_GID" ] || TELEMT_UI_GID=65532
else
  TELEMT_UI_UID="$(id -u)"
  TELEMT_UI_GID="$(id -g)"
fi
DOCKER_GID="$(stat -c '%g' /var/run/docker.sock 2>/dev/null || echo 999)"

log "Запись $ENV_FILE"
LOG_LEVEL="$(current TELEMT_UI_LOG_LEVEL)"; [ -n "$LOG_LEVEL" ] || LOG_LEVEL=info
COLLECT_INTERVAL="$(current TELEMT_UI_COLLECT_INTERVAL)"; [ -n "$COLLECT_INTERVAL" ] || COLLECT_INTERVAL=60s
RETENTION="$(current TELEMT_UI_RETENTION)"; [ -n "$RETENTION" ] || RETENTION=720h
CONTAINER_NAME="$(current TELEMT_CONTAINER_NAME)"; [ -n "$CONTAINER_NAME" ] || CONTAINER_NAME=telemt
RESTART_MODE="$(current TELEMT_RESTART_MODE)"; [ -n "$RESTART_MODE" ] || RESTART_MODE=docker
VERSION="$(current TELEMT_UI_VERSION)"; [ -n "$VERSION" ] || VERSION=dev
ADMIN_PASSWORD="$(current TELEMT_UI_ADMIN_PASSWORD)"
SESSION_TTL="$(current TELEMT_UI_SESSION_TTL)"; [ -n "$SESSION_TTL" ] || SESSION_TTL=168h
DOCKER_SOCKET="$(current TELEMT_UI_DOCKER_SOCKET)"; [ -n "$DOCKER_SOCKET" ] || DOCKER_SOCKET=/var/run/docker.sock
TELEMT_TIMEOUT="$(current TELEMT_UI_TELEMT_TIMEOUT)"; [ -n "$TELEMT_TIMEOUT" ] || TELEMT_TIMEOUT=10s
TELEMT_RESTART_TIMEOUT="$(current TELEMT_UI_TELEMT_RESTART_TIMEOUT)"; [ -n "$TELEMT_RESTART_TIMEOUT" ] || TELEMT_RESTART_TIMEOUT=60s
GEOIP_DIR="$(current TELEMT_UI_GEOIP_DIR)"; [ -n "$GEOIP_DIR" ] || GEOIP_DIR=/var/lib/telemt-ui/geoip
GEOIP_BUNDLED_DIR="$(current TELEMT_UI_GEOIP_BUNDLED_DIR)"; [ -n "$GEOIP_BUNDLED_DIR" ] || GEOIP_BUNDLED_DIR=/usr/share/telemt-ui/geoip
GEOIP_CITY="$(current TELEMT_UI_GEOIP_CITY)"
GEOIP_ASN="$(current TELEMT_UI_GEOIP_ASN)"
GEOIP_UPDATE_URL="$(current TELEMT_UI_GEOIP_UPDATE_URL)"; [ -n "$GEOIP_UPDATE_URL" ] || GEOIP_UPDATE_URL="https://github.com/sapics/ip-location-db/releases/download/latest"
GEOIP_UPDATE_FALLBACK_URL="$(current TELEMT_UI_GEOIP_UPDATE_FALLBACK_URL)"
GEOIP_UPDATE_INTERVAL="$(current TELEMT_UI_GEOIP_UPDATE_INTERVAL)"; [ -n "$GEOIP_UPDATE_INTERVAL" ] || GEOIP_UPDATE_INTERVAL=24h
umask 077
cat >"$ENV_FILE.tmp" <<EOF
# Сгенерировано install.sh $(date -u +%Y-%m-%dT%H:%M:%SZ)
TELEMT_UI_LISTEN=$(sh_quote ":$CONTAINER_PORT")
TELEMT_UI_PORT=$UI_PORT
TELEMT_UI_CONTAINER_PORT=$CONTAINER_PORT
TELEMT_UI_BASE_URL=$(sh_quote "$TELEMT_UI_BASE_URL")
TELEMT_UI_ALLOWED_CIDRS=$(sh_quote "$TELEMT_UI_ALLOWED_CIDRS")
TELEMT_UI_TRUSTED_PROXIES=$(sh_quote "$TRUSTED_PROXIES")
TELEMT_UI_LOG_LEVEL=$(sh_quote "$LOG_LEVEL")
TELEMT_UI_SESSION_TTL=$(sh_quote "$SESSION_TTL")
TELEMT_UI_DB_PATH=$(sh_quote "/var/lib/telemt-ui/telemt-ui.db")
TELEMT_UI_BACKUP_DIR=$(sh_quote "/var/lib/telemt-ui/backups")
TELEMT_UI_DOCKER_SOCKET=$(sh_quote "$DOCKER_SOCKET")
TELEMT_UI_TELEMT_TIMEOUT=$(sh_quote "$TELEMT_TIMEOUT")
TELEMT_UI_TELEMT_RESTART_TIMEOUT=$(sh_quote "$TELEMT_RESTART_TIMEOUT")
TELEMT_UI_ADMIN_PASSWORD=$(sh_quote "$ADMIN_PASSWORD")
TELEMT_UI_SECRET_KEY=$(sh_quote "$TELEMT_UI_SECRET_KEY")
TELEMT_UI_TOTP_KEY=$(sh_quote "$TELEMT_UI_TOTP_KEY")
TELEMT_UI_TLS_MODE=$(sh_quote "$TLS_MODE")
TELEMT_UI_TLS_CERT=$(sh_quote "$TELEMT_UI_TLS_CERT")
TELEMT_UI_TLS_KEY=$(sh_quote "$TELEMT_UI_TLS_KEY")
TELEMT_UI_TLS_DIR=$(sh_quote "$TLS_DIR_CONTAINER")
TELEMT_UI_TLS_CERT_SRC=$(sh_quote "$src_cert")
TELEMT_UI_TLS_KEY_SRC=$(sh_quote "$src_key")
TELEMT_UI_COLLECT_INTERVAL=$(sh_quote "$COLLECT_INTERVAL")
TELEMT_UI_RETENTION=$(sh_quote "$RETENTION")
TELEMT_UI_GEOIP_DIR=$(sh_quote "$GEOIP_DIR")
TELEMT_UI_GEOIP_BUNDLED_DIR=$(sh_quote "$GEOIP_BUNDLED_DIR")
TELEMT_UI_GEOIP_CITY=$(sh_quote "$GEOIP_CITY")
TELEMT_UI_GEOIP_ASN=$(sh_quote "$GEOIP_ASN")
TELEMT_UI_GEOIP_UPDATE_URL=$(sh_quote "$GEOIP_UPDATE_URL")
TELEMT_UI_GEOIP_UPDATE_FALLBACK_URL=$(sh_quote "$GEOIP_UPDATE_FALLBACK_URL")
TELEMT_UI_GEOIP_UPDATE_INTERVAL=$(sh_quote "$GEOIP_UPDATE_INTERVAL")
TELEMT_API_URL=$(sh_quote "$TELEMT_API_URL")
TELEMT_API_TOKEN=$(sh_quote "$TELEMT_API_TOKEN")
TELEMT_DEFAULT_USER_SECRET=$(sh_quote "$TELEMT_DEFAULT_USER_SECRET")
TELEMT_CONFIG_PATH=$(sh_quote "/etc/telemt/telemt.toml")
TELEMT_CONTAINER_NAME=$(sh_quote "$CONTAINER_NAME")
TELEMT_RESTART_MODE=$(sh_quote "$RESTART_MODE")
TELEMT_PUBLIC_HOST=$(sh_quote "$LINK_HOST")
TELEMT_PUBLIC_PORT=$LINK_PORT
TELEMT_TLS_DOMAIN=$(sh_quote "$TLS_DOMAIN")
TELEMT_UI_UID=$TELEMT_UI_UID
TELEMT_UI_GID=$TELEMT_UI_GID
DOCKER_GID=$DOCKER_GID
TELEMT_UI_VERSION=$(sh_quote "$VERSION")
EOF
mv "$ENV_FILE.tmp" "$ENV_FILE"
chmod 600 "$ENV_FILE"

if [ ! -s "$PROXY_SECRET" ]; then
  if command -v curl >/dev/null 2>&1; then
    log "Загрузка proxy-secret из Telegram"
    if curl -fsS --max-time 15 https://core.telegram.org/getProxySecret -o "$PROXY_SECRET.tmp"; then
      mv "$PROXY_SECRET.tmp" "$PROXY_SECRET"
    else
      rm -f "$PROXY_SECRET.tmp"
      log "не удалось скачать proxy-secret — telemt загрузит его сам при старте"
    fi
  fi
fi

if [ ! -r "$TELEMT_TEMPLATE" ]; then
  die "не найден шаблон telemt: $TELEMT_TEMPLATE"
fi
if [ "$FORCE" -eq 1 ] || [ ! -s "$TELEMT_CONFIG" ]; then
  log "Генерация $TELEMT_CONFIG"
  cp -f "$TELEMT_TEMPLATE" "$TELEMT_CONFIG"
  chmod 640 "$TELEMT_CONFIG"
fi

# Set/ensure a key inside a TOML section.
#   mode=force  — always overwrite (or append if missing)
#   mode=ensure — overwrite only empty/placeholder values, keep working ones
sync_telemt_toml() {
  local file="$1" section="$2" key="$3" value="$4" mode="${5:-force}"
  [ -f "$file" ] || return 0
  [ -n "$value" ] || return 0
  local tmp
  tmp="$(mktemp)"
  awk -v section="$section" -v key="$key" -v value="$value" -v mode="$mode" '
    function is_placeholder(v,   s) {
      s = v
      gsub(/^[ \t"]+/, "", s)
      gsub(/[ \t"]+$/, "", s)
      return (s == "" || s == "..." || s == "__API_TOKEN__" || s == "__DEFAULT_USER_SECRET__")
    }
    BEGIN { in_section = 0; header_seen = 0; found = 0 }
    { sub(/\r$/, "", $0) }
    /^[ \t]*\[/ {
      if (in_section && !found) { print key " = " value; found = 1 }
      hdr = $0
      sub(/[ \t]*#.*$/, "", hdr)
      sub(/^[ \t]+/, "", hdr)
      sub(/[ \t]+$/, "", hdr)
      in_section = (hdr == section)
      if (in_section) header_seen = 1
      print
      next
    }
    {
      if (in_section && $0 ~ ("^[ \t]*" key "[ \t]*=")) {
        found = 1
        if (mode == "force") {
          print key " = " value
        } else {
          cur = $0
          sub(/^[^=]*=[ \t]*/, "", cur)
          sub(/[ \t]+#.*$/, "", cur)
          if (is_placeholder(cur)) { print key " = " value } else { print }
        }
        next
      }
      print
    }
    END {
      if (in_section && !found) { print key " = " value; found = 1 }
      if (!header_seen) { print ""; print section; print key " = " value }
    }
  ' "$file" >"$tmp"
  mv "$tmp" "$file"
}

if [ -s "$TELEMT_CONFIG" ]; then
  log "Синхронизация $TELEMT_CONFIG с .env"
  if [ -n "$LINK_HOST" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[general.links]" "public_host" "\"$LINK_HOST\"" force
  fi
  if [ -n "$LINK_PORT" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[general.links]" "public_port" "$LINK_PORT" force
  fi
  if [ -n "$TLS_DOMAIN" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[censorship]" "tls_domain" "\"$TLS_DOMAIN\"" force
  fi
  if [ -n "$TELEMT_API_TOKEN" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[server.api]" "auth_header" "\"$TELEMT_API_TOKEN\"" ensure
  fi
  if [ -n "$TELEMT_DEFAULT_USER_SECRET" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[access.users]" "default" "\"$TELEMT_DEFAULT_USER_SECRET\"" ensure
  fi
fi

mkdir -p "$DEPLOY_DIR/data" "$TELEMT_DIR/tlsfront" "$TELEMT_DIR/backup"
if [ "$(id -u)" -eq 0 ]; then
  chown -R "$TELEMT_UI_UID:$TELEMT_UI_GID" "$DEPLOY_DIR/data" "$TELEMT_DIR"
fi
chmod 750 "$DEPLOY_DIR/data" "$TELEMT_DIR" "$TELEMT_DIR/backup"

if [ "$NO_START" -eq 1 ]; then
  log "Файлы подготовлены (--no-start). Запуск: docker compose -f deploy/docker-compose.yml up -d --build"
  exit 0
fi

log "Запуск контейнеров"
docker compose -f "$COMPOSE_FILE" up -d --build --remove-orphans

log "Ожидание готовности telemt"
telemt_ready=0
for _ in $(seq 1 90); do
  state="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$CONTAINER_NAME" 2>/dev/null || true)"
  if [ "$state" = "healthy" ]; then
    telemt_ready=1
    break
  fi
  case "$state" in
    unhealthy|exited|dead) break ;;
  esac
  sleep 1
done
if [ "$telemt_ready" -ne 1 ]; then
  docker compose -f "$COMPOSE_FILE" logs --tail 40 telemt >&2 || true
  die "telemt не готов; смотрите: docker compose -f deploy/docker-compose.yml logs telemt"
fi

log "Ожидание готовности telemt-ui"
ready=0
for _ in $(seq 1 60); do
  if docker compose -f "$COMPOSE_FILE" exec -T telemt-ui /telemt-ui healthcheck >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 1
done
[ "$ready" -eq 1 ] || die "telemt-ui не отвечает; смотрите: docker compose -f deploy/docker-compose.yml logs telemt-ui"

log "Проверка, есть ли пользователи UI"
users="$(docker compose -f "$COMPOSE_FILE" exec -T telemt-ui /telemt-ui user list 2>/dev/null || true)"
if [ -z "$users" ]; then
  admin_pass=""
  if [ -n "$(current TELEMT_UI_ADMIN_PASSWORD)" ]; then
    admin_pass="$(current TELEMT_UI_ADMIN_PASSWORD)"
  elif [ "$NON_INTERACTIVE" -eq 1 ] || [ ! -t 0 ]; then
    admin_pass="$(openssl rand -base64 18 | tr -d '\n')"
  else
    while :; do
      first="$(read_secret 'Пароль admin')" || die "ввод пароля прерван"
      second="$(read_secret 'Повторите пароль admin')" || die "ввод пароля прерван"
      if [ "${#first}" -lt "$MIN_PASSWORD_LEN" ]; then
        log "Пароль должен быть не короче $MIN_PASSWORD_LEN символов"
        continue
      fi
      if [ "$first" != "$second" ]; then
        log "Пароли не совпадают"
        continue
      fi
      admin_pass="$first"
      break
    done
  fi
  if [ "${#admin_pass}" -lt "$MIN_PASSWORD_LEN" ]; then
    die "пароль admin должен быть не короче $MIN_PASSWORD_LEN символов"
  fi
  printf '%s\n' "$admin_pass" |
    docker compose -f "$COMPOSE_FILE" exec -T telemt-ui /telemt-ui user add admin --role admin --password-stdin
  set_env_value "$ENV_FILE" TELEMT_UI_ADMIN_PASSWORD "$admin_pass"
  log "Создан пользователь admin. Пароль сохранён в $ENV_FILE"
else
  log "Пользователи уже существуют — admin не создаётся"
fi

log "Готово"
printf '\nUI:        %s\n' "$TELEMT_UI_BASE_URL"
printf 'Ссылки:    %s:%s\n' "${LINK_HOST:-<адрес>}" "$LINK_PORT"
printf 'Логи:      docker compose -f deploy/docker-compose.yml logs -f telemt-ui\n'
printf 'Обновить:  ./install.sh --force\n'
