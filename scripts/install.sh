#!/usr/bin/env bash
# Modified by Multica community fork contributors.
# Run from a trusted source tree. No CLI, server checkout or release is fetched.
set -euo pipefail

SOURCE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
INSTALL_DIR="${MULTICA_INSTALL_DIR:-$SOURCE_DIR}"
BIN_DIR="${MULTICA_BIN_DIR:-$HOME/.multica-lab/bin}"
SELFHOST_BACKEND_PORT=""
SELFHOST_FRONTEND_PORT=""

info() { printf '%s\n' "$*"; }
ok() { info "$@"; }
warn() { printf '%s\n' "$*" >&2; }
fail() { warn "$@"; exit 1; }

install_cli() {
  command -v go >/dev/null || fail "Install Go 1.26.9 or newer first."
  [ -f "$SOURCE_DIR/server/cmd/multica/main.go" ] || fail "The complete Multica source checkout is required."
  mkdir -p "$BIN_DIR"
  local tmp
  tmp="$(mktemp "$BIN_DIR/.multica.XXXXXXXX")"
  if ! go build -C "$SOURCE_DIR/server" -trimpath -buildvcs=false -mod=readonly -o "$tmp" ./cmd/multica || [ ! -s "$tmp" ]; then
    rm -f "$tmp"
    fail "CLI build failed. Existing CLI preserved."
  fi
  chmod +x "$tmp"
  mv -f "$tmp" "$BIN_DIR/multica"
  ok "Installed Multica CLI in $BIN_DIR"
  printf 'To use this build in your current shell, run\n  export PATH=%q:$PATH\n' "$BIN_DIR"
}

compose_published_port() {
  local service=$1 container_port=$2 published

  published="$(docker compose -f docker-compose.selfhost.yml port "$service" "$container_port" 2>/dev/null | tail -n 1)"
  published="${published##*:}"
  published="${published%$'\r'}"

  case "$published" in
    "" | *[!0-9]*) return 1 ;;
  esac

  printf "%s" "$published"
}

setup_server() {
  command -v docker >/dev/null && docker info >/dev/null 2>&1 || fail "Start Docker with Compose first."
  cd "$INSTALL_DIR"
  [ -f docker-compose.selfhost.yml ] || fail "Missing docker-compose.selfhost.yml in $INSTALL_DIR"
  # Generate .env if needed
  if [ ! -f .env ]; then
    info "Creating .env with random secrets..."
    umask 077
    command -v openssl >/dev/null || fail "OpenSSL is required to generate local secrets."
    cp .env.example .env
    local jwt pgpass
    jwt=$(openssl rand -hex 32)
    pgpass=$(openssl rand -hex 24)
    if [ "$(uname -s)" = "Darwin" ]; then
      sed -i '' "s/^JWT_SECRET=.*/JWT_SECRET=$jwt/" .env
      sed -i '' "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$pgpass/" .env
      sed -i '' -E "s#^(DATABASE_URL=postgres://[^:]+:)[^@]*(@.*)#\1$pgpass\2#" .env
    else
      sed -i "s/^JWT_SECRET=.*/JWT_SECRET=$jwt/" .env
      sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$pgpass/" .env
      sed -i -E "s#^(DATABASE_URL=postgres://[^:]+:)[^@]*(@.*)#\1$pgpass\2#" .env
    fi
    ok "Generated .env with random JWT_SECRET and POSTGRES_PASSWORD"
  else
    ok "Using existing .env"
  fi

  docker compose -f docker-compose.selfhost.yml up -d --build
  # Read the ports Compose actually published, once, and reuse them for both the
  # health check and the summary so the two can never disagree.
  if ! SELFHOST_BACKEND_PORT="$(compose_published_port backend 8080)"; then
    fail "Started the stack but could not read the backend host port from Docker Compose.
  Check it with: cd $INSTALL_DIR && docker compose -f docker-compose.selfhost.yml ps"
  fi
  if ! SELFHOST_FRONTEND_PORT="$(compose_published_port frontend 3000)"; then
    fail "Started the stack but could not read the frontend host port from Docker Compose.
  Check it with: cd $INSTALL_DIR && docker compose -f docker-compose.selfhost.yml ps"
  fi

  # Wait for health check
  info "Waiting for backend to be ready..."
  local ready=false
  for i in $(seq 1 45); do
    if curl -sf --max-time 2 "http://localhost:${SELFHOST_BACKEND_PORT}/health" >/dev/null 2>&1; then
      ready=true
      break
    fi
    sleep 2
  done

  [ "$ready" = true ] || fail "Backend health check timed out. Inspect docker compose -f docker-compose.selfhost.yml logs."
  info "Frontend: http://localhost:$SELFHOST_FRONTEND_PORT"
  info "Backend: http://localhost:$SELFHOST_BACKEND_PORT"
  info "Stop services with bash scripts/install.sh --stop"
}

[ "$#" -le 1 ] || fail "Expected one mode at most."
case "${1:-}" in
  "") install_cli ;;
  --with-server|--local) install_cli; setup_server ;;
  --stop)
    cd "$INSTALL_DIR"
    docker compose -f docker-compose.selfhost.yml down
    info "To stop a separately started daemon, run multica --profile lab daemon stop."
    exit 0 ;;
  --help|-h)
    info "Usage: bash scripts/install.sh [--with-server | --stop]"
    info "MULTICA_BIN_DIR sets the CLI directory. MULTICA_INSTALL_DIR selects a local Compose checkout."
    exit 0 ;;
  *) fail "Unknown installation mode: $1" ;;
esac
if [ -z "$SELFHOST_BACKEND_PORT" ]; then
  info 'For the isolated .env.lab deployment, run the following command only when you want to connect this machine.'
  info '  multica --profile lab setup self-host --server-url http://127.0.0.1:8400 --app-url http://127.0.0.1:3400'
else
  info "Connect when ready (starts the daemon after login)"
info "  multica --profile lab setup self-host --server-url http://localhost:${SELFHOST_BACKEND_PORT:-8080} --app-url http://localhost:${SELFHOST_FRONTEND_PORT:-3000}"
fi
if [ -n "${SSH_CONNECTION:-}${SSH_CLIENT:-}${SSH_TTY:-}" ]; then
  info "For SSH, configure the intended server and app URLs first. Use multica --profile lab login --token to enter a token at the prompt."
fi
