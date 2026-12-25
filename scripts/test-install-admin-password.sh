#!/usr/bin/env bash
# Проверка задачи 007: пароль admin сохраняется в deploy/.env и переиспользуется.
# install.sh запускается с подменённым docker, поэтому контейнеры не создаются.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
pass() { printf 'ok: %s\n' "$*"; }

make_sandbox() {
  local dir="$1"
  mkdir -p "$dir/repo/deploy/telemt" "$dir/bin" "$dir/state"
  cp "$ROOT_DIR/install.sh" "$dir/repo/install.sh"
  cp "$ROOT_DIR/deploy/telemt/telemt.toml.example" \
    "$dir/repo/deploy/telemt/telemt.toml.example"
  printf 'test-proxy-secret\n' >"$dir/repo/deploy/telemt/secret"

  cat >"$dir/bin/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="${FAKE_DOCKER_STATE:?}"
case " $* " in
  *" compose version "*) echo "Docker Compose version v2.0.0-fake" ;;
  *" user list "*) cat "$state/users" 2>/dev/null || true ;;
  *" user add "*) cat >"$state/admin_password" ;;
  *" inspect "*) echo healthy ;;
  *" healthcheck "*) exit 0 ;;
  *" up "*) exit 0 ;;
  *) exit 0 ;;
esac
EOF
  chmod +x "$dir/bin/docker"
}

run_install() {
  local dir="$1"
  shift
  ( cd "$dir/repo" && env PATH="$dir/bin:$PATH" FAKE_DOCKER_STATE="$dir/state" "$@" \
      ./install.sh --non-interactive >"$dir/install.log" 2>&1 ) \
    || { cat "$dir/install.log" >&2; fail "install.sh завершился с ошибкой"; }
}

env_password() {
  ( set -a; . "$1/repo/deploy/.env"; printf '%s' "${TELEMT_UI_ADMIN_PASSWORD:-}" )
}

check_mode() {
  local mode
  mode="$(stat -c '%a' "$1/repo/deploy/.env")"
  [ "$mode" = "600" ] || fail "права .env = $mode, ожидалось 600"
}

# 1. Сгенерированный пароль сохраняется в .env и передаётся при создании admin.
s1="$TMP_DIR/generated"
make_sandbox "$s1"
run_install "$s1"
generated="$(env_password "$s1")"
[ -n "$generated" ] || fail "сгенерированный пароль пуст"
recorded="$(cat "$s1/state/admin_password")"
[ "$generated" = "$recorded" ] || fail "пароль в .env не совпадает с переданным в user add"
check_mode "$s1"
pass "сгенерированный пароль сохранён в .env"

# 2. Пароль со спецсимволами сохраняется и корректно читается из .env.
s2="$TMP_DIR/special"
make_sandbox "$s2"
special='p@ss w0rd'"'"'"$&;`x`'
run_install "$s2" TELEMT_UI_ADMIN_PASSWORD="$special"
[ "$(env_password "$s2")" = "$special" ] || fail "спецсимволы в .env искажены"
[ "$(cat "$s2/state/admin_password")" = "$special" ] || fail "admin создан с другим паролем"
check_mode "$s2"
pass "пароль со спецсимволами сохранён и читается"

# 3. Повторный запуск переиспользует сохранённый пароль (пользователи есть).
printf 'admin\n' >"$s2/state/users"
rm -f "$s2/state/admin_password"
run_install "$s2"
[ "$(env_password "$s2")" = "$special" ] || fail "пароль изменился при повторном запуске"
[ ! -e "$s2/state/admin_password" ] || fail "admin создавался повторно при наличии пользователей"
pass "повторный запуск переиспользует пароль"

printf 'ALL TESTS PASSED\n'
