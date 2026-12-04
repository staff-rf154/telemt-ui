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

usage() {
  cat <<'EOF'
Использование: ./install.sh [--non-interactive] [--force] [--no-start]

  --non-interactive  не задавать вопросы, брать значения из env/дефолтов
  --force            перегенерировать секреты и telemt.toml
  --no-start         подготовить файлы, но не запускать контейнеры
  -h, --help         показать эту справку

Переменные для --non-interactive:
  TELEMT_UI_BASE_URL, TELEMT_PUBLIC_HOST, TELEMT_PUBLIC_PORT, TELEMT_API_URL,
  TELEMT_UI_ALLOWED_CIDRS, TELEMT_UI_TLS_MODE (none|selfsigned|custom),
  TELEMT_UI_TLS_CERT_SRC, TELEMT_UI_TLS_KEY_SRC, TELEMT_UI_ADMIN_PASSWORD.
EOF
}

log() { printf '[install] %s\n' "$*"; }
die() { printf '[install] ошибка: %s\n' "$*" >&2; exit 1; }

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

if [ -f "$ENV_FILE" ]; then
  set -a
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  set +a
fi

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
TELEMT_UI_BASE_URL="$(ask TELEMT_UI_BASE_URL 'Внешний адрес UI' 'http://localhost:8080')"
LINK_HOST="$(ask TELEMT_PUBLIC_HOST 'Адрес для ссылок (домен или IP)' "$(detect_host)")"
LINK_PORT="$(ask TELEMT_PUBLIC_PORT 'Порт для ссылок' '443')"
TELEMT_API_URL="$(ask TELEMT_API_URL 'Адрес Control API telemt' 'http://telemt:9091')"
TELEMT_UI_ALLOWED_CIDRS="$(ask TELEMT_UI_ALLOWED_CIDRS 'Разрешённые сети для UI' '127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16')"
TLS_MODE="$(ask TELEMT_UI_TLS_MODE 'TLS (none|selfsigned|custom)' 'none')"
TLS_DOMAIN="$(ask TELEMT_TLS_DOMAIN 'Домен маскировки Fake-TLS' 'petrovich.ru')"

case "$LINK_PORT" in
  ''|*[!0-9]*) die "TELEMT_PUBLIC_PORT должен быть числом" ;;
esac
if [ "$LINK_PORT" -lt 1 ] || [ "$LINK_PORT" -gt 65535 ]; then
  die "TELEMT_PUBLIC_PORT вне диапазона 1..65535"
fi
case "$TLS_MODE" in
  none|selfsigned|custom) ;;
  *) die "TELEMT_UI_TLS_MODE должен быть none|selfsigned|custom" ;;
esac

gen_secret() { openssl rand -base64 32 | tr -d '\n'; }

if [ "$FORCE" -eq 1 ] || [ -z "$(current TELEMT_UI_SECRET_KEY)" ]; then
  TELEMT_UI_SECRET_KEY="$(gen_secret)"
fi
if [ "$FORCE" -eq 1 ] || [ -z "$(current TELEMT_UI_TOTP_KEY)" ]; then
  TELEMT_UI_TOTP_KEY="$(gen_secret)"
fi
if [ "$FORCE" -eq 1 ] || [ -z "$(current TELEMT_API_TOKEN)" ]; then
  TELEMT_API_TOKEN="$(gen_secret)"
fi
if [ "$FORCE" -eq 1 ] || [ -z "$(current TELEMT_DEFAULT_USER_SECRET)" ]; then
  TELEMT_DEFAULT_USER_SECRET="$(openssl rand -hex 16)"
fi

TELEMT_UI_TLS_CERT=""
TELEMT_UI_TLS_KEY=""
case "$TLS_MODE" in
  none)
    ;;
  selfsigned)
    mkdir -p "$DEPLOY_DIR/data/tls"
    cert="$DEPLOY_DIR/data/tls/cert.pem"
    key="$DEPLOY_DIR/data/tls/key.pem"
    if [ "$FORCE" -eq 1 ] || [ ! -s "$cert" ] || [ ! -s "$key" ]; then
      log "Генерация самоподписанного сертификата"
      openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days 825 \
        -keyout "$key" -out "$cert" \
        -subj "/CN=${LINK_HOST:-localhost}" >/dev/null 2>&1
    fi
    TELEMT_UI_TLS_CERT="/var/lib/telemt-ui/tls/cert.pem"
    TELEMT_UI_TLS_KEY="/var/lib/telemt-ui/tls/key.pem"
    ;;
  custom)
    src_cert="$(ask TELEMT_UI_TLS_CERT_SRC 'Путь к сертификату (PEM)' '')"
    src_key="$(ask TELEMT_UI_TLS_KEY_SRC 'Путь к ключу (PEM)' '')"
    [ -r "$src_cert" ] || die "не читается сертификат: $src_cert"
    [ -r "$src_key" ] || die "не читается ключ: $src_key"
    mkdir -p "$DEPLOY_DIR/data/tls"
    cp -f "$src_cert" "$DEPLOY_DIR/data/tls/custom-cert.pem"
    cp -f "$src_key" "$DEPLOY_DIR/data/tls/custom-key.pem"
    chmod 600 "$DEPLOY_DIR/data/tls/custom-key.pem"
    TELEMT_UI_TLS_CERT="/var/lib/telemt-ui/tls/custom-cert.pem"
    TELEMT_UI_TLS_KEY="/var/lib/telemt-ui/tls/custom-key.pem"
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
umask 077
cat >"$ENV_FILE.tmp" <<EOF
# Сгенерировано install.sh $(date -u +%Y-%m-%dT%H:%M:%SZ)
TELEMT_UI_LISTEN=:8080
TELEMT_UI_PORT=8080
TELEMT_UI_BASE_URL=$TELEMT_UI_BASE_URL
TELEMT_UI_ALLOWED_CIDRS=$TELEMT_UI_ALLOWED_CIDRS
TELEMT_UI_TRUSTED_PROXIES=$(current TELEMT_UI_TRUSTED_PROXIES)
TELEMT_UI_LOG_LEVEL=$LOG_LEVEL
TELEMT_UI_DB_PATH=/var/lib/telemt-ui/telemt-ui.db
TELEMT_UI_ADMIN_PASSWORD=$(sh_quote "$ADMIN_PASSWORD")
TELEMT_UI_SECRET_KEY=$TELEMT_UI_SECRET_KEY
TELEMT_UI_TOTP_KEY=$TELEMT_UI_TOTP_KEY
TELEMT_UI_TLS_CERT=$TELEMT_UI_TLS_CERT
TELEMT_UI_TLS_KEY=$TELEMT_UI_TLS_KEY
TELEMT_UI_COLLECT_INTERVAL=$COLLECT_INTERVAL
TELEMT_UI_RETENTION=$RETENTION
TELEMT_UI_GEOIP_CITY=$(current TELEMT_UI_GEOIP_CITY)
TELEMT_UI_GEOIP_ASN=$(current TELEMT_UI_GEOIP_ASN)
TELEMT_API_URL=$TELEMT_API_URL
TELEMT_API_TOKEN=$TELEMT_API_TOKEN
TELEMT_DEFAULT_USER_SECRET=$TELEMT_DEFAULT_USER_SECRET
TELEMT_CONFIG_PATH=/etc/telemt/telemt.toml
TELEMT_CONTAINER_NAME=$CONTAINER_NAME
TELEMT_RESTART_MODE=$RESTART_MODE
TELEMT_PUBLIC_HOST=$LINK_HOST
TELEMT_PUBLIC_PORT=$LINK_PORT
TELEMT_TLS_DOMAIN=$TLS_DOMAIN
TELEMT_UI_UID=$TELEMT_UI_UID
TELEMT_UI_GID=$TELEMT_UI_GID
DOCKER_GID=$DOCKER_GID
TELEMT_UI_VERSION=$VERSION
EOF
mv "$ENV_FILE.tmp" "$ENV_FILE"
chmod 600 "$ENV_FILE"

if [ "$FORCE" -eq 1 ] || [ ! -s "$PROXY_SECRET" ]; then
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

if [ "$FORCE" -eq 1 ] || [ ! -s "$TELEMT_CONFIG" ]; then
  log "Генерация $TELEMT_CONFIG"
  tmp="$(mktemp)"
  sed -e "s|__API_TOKEN__|${TELEMT_API_TOKEN}|g" \
      -e "s|__DEFAULT_USER_SECRET__|${TELEMT_DEFAULT_USER_SECRET}|g" \
      -e "s|__TLS_DOMAIN__|${TLS_DOMAIN}|g" \
      "$TELEMT_TEMPLATE" >"$tmp"
  if [ -n "$LINK_HOST" ]; then
    sed -i "s|# __PUBLIC_HOST_LINE__|public_host = \"${LINK_HOST}\"|" "$tmp"
  fi
  if [ -n "$LINK_PORT" ]; then
    sed -i "s|# __PUBLIC_PORT_LINE__|public_port = ${LINK_PORT}|" "$tmp"
  fi
  mv "$tmp" "$TELEMT_CONFIG"
  chmod 640 "$TELEMT_CONFIG"
fi

sync_telemt_toml() {
  local file="$1" section="$2" key="$3" value="$4"
  [ -f "$file" ] || return 0
  [ -n "$value" ] || return 0
  local tmp
  tmp="$(mktemp)"
  awk -v section="$section" -v key="$key" -v value="$value" '
    /^\[/ { in_section = ($0 == section) }
    in_section && $0 ~ ("^" key "[[:space:]]*=") {
      print key " = " value
      next
    }
    { print }
  ' "$file" >"$tmp"
  mv "$tmp" "$file"
}

if [ -s "$TELEMT_CONFIG" ]; then
  log "Синхронизация $TELEMT_CONFIG с .env"
  if [ -n "$LINK_HOST" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[general.links]" "public_host" "\"$LINK_HOST\""
  fi
  if [ -n "$LINK_PORT" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[general.links]" "public_port" "$LINK_PORT"
  fi
  if [ -n "$TLS_DOMAIN" ]; then
    sync_telemt_toml "$TELEMT_CONFIG" "[censorship]" "tls_domain" "\"$TLS_DOMAIN\""
  fi
fi

mkdir -p "$DEPLOY_DIR/data" "$TELEMT_DIR/tlsfront"
if [ "$(id -u)" -eq 0 ]; then
  chown -R "$TELEMT_UI_UID:$TELEMT_UI_GID" "$DEPLOY_DIR/data" "$TELEMT_DIR"
fi
chmod 750 "$DEPLOY_DIR/data" "$TELEMT_DIR"

if [ "$NO_START" -eq 1 ]; then
  log "Файлы подготовлены (--no-start). Запуск: docker compose -f deploy/docker-compose.yml up -d --build"
  exit 0
fi

log "Запуск контейнеров"
docker compose -f "$COMPOSE_FILE" up -d --build --remove-orphans

log "Проверка, есть ли пользователи UI"
users="$(docker compose -f "$COMPOSE_FILE" run --rm --no-deps -T telemt-ui user list 2>/dev/null || true)"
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
      if [ -z "$first" ]; then
        log "Пароль не может быть пустым"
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
  printf '%s\n' "$admin_pass" |
    docker compose -f "$COMPOSE_FILE" run --rm --no-deps -T telemt-ui user add admin --role admin --password-stdin
  set_env_value "$ENV_FILE" TELEMT_UI_ADMIN_PASSWORD "$admin_pass"
  log "Создан пользователь admin. Пароль сохранён в $ENV_FILE"
else
  log "Пользователи уже существуют — admin не создаётся"
fi

log "Ожидание /healthz"
healthy=0
for _ in $(seq 1 30); do
  if docker compose -f "$COMPOSE_FILE" exec -T telemt-ui /telemt-ui healthcheck >/dev/null 2>&1; then
    healthy=1
    break
  fi
  sleep 1
done
[ "$healthy" -eq 1 ] || die "healthz не отвечает; смотрите: docker compose -f deploy/docker-compose.yml logs telemt-ui"

log "Готово"
printf '\nUI:        %s\n' "$TELEMT_UI_BASE_URL"
printf 'Ссылки:    %s:%s\n' "${LINK_HOST:-<адрес>}" "$LINK_PORT"
printf 'Логи:      docker compose -f deploy/docker-compose.yml logs -f telemt-ui\n'
printf 'Обновить:  ./install.sh --force\n'
