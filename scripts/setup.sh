#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NPM_CACHE_DIR="${ROOT_DIR}/.npm-cache"
WITH_DOCKER=0
DOCKER_ALL=0

usage() {
  cat <<'EOF'
Usage: ./scripts/setup.sh [--with-docker] [--docker-all]

Options:
  --with-docker  Start only postgres + redis containers after installing deps.
  --docker-all   Build and start the full Docker stack after installing deps.
  -h, --help     Show this help message.
EOF
}

require_cmd() {
  local cmd="$1"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Missing required command: $cmd" >&2
    exit 1
  fi
}

copy_if_missing() {
  local src="$1"
  local dst="$2"
  if [[ ! -f "$dst" ]]; then
    cp "$src" "$dst"
    echo "Created $dst from $(basename "$src")"
  fi
}

npm_install() {
  local dir="$1"
  pushd "$ROOT_DIR/$dir" >/dev/null
  if [[ -f package-lock.json ]]; then
    npm ci --cache "$NPM_CACHE_DIR"
  else
    npm install --cache "$NPM_CACHE_DIR"
  fi
  popd >/dev/null
}

for arg in "$@"; do
  case "$arg" in
    --with-docker)
      WITH_DOCKER=1
      ;;
    --docker-all)
      WITH_DOCKER=1
      DOCKER_ALL=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $arg" >&2
      usage
      exit 1
      ;;
  esac
done

require_cmd npm
require_cmd go

mkdir -p "$NPM_CACHE_DIR"

copy_if_missing "$ROOT_DIR/backend/.env.example" "$ROOT_DIR/backend/.env"
copy_if_missing "$ROOT_DIR/world-server/.env.example" "$ROOT_DIR/world-server/.env"

echo "Installing frontend dependencies..."
npm_install "frontend"

echo "Installing backend dependencies..."
npm_install "backend"

echo "Downloading Go modules..."
pushd "$ROOT_DIR/world-server" >/dev/null
go mod download
popd >/dev/null

if [[ "$WITH_DOCKER" -eq 1 ]]; then
  require_cmd docker
  if ! docker info >/dev/null 2>&1; then
    echo "Docker daemon is not running. Start Docker Desktop and re-run." >&2
    exit 1
  fi

  if [[ "$DOCKER_ALL" -eq 1 ]]; then
    echo "Building and starting full Docker stack..."
    docker compose -f "$ROOT_DIR/docker-compose.yml" up -d --build
  else
    echo "Starting postgres + redis..."
    docker compose -f "$ROOT_DIR/docker-compose.yml" up -d postgres redis
  fi
fi

cat <<'EOF'
Setup complete.

Docker-only runtime:
  docker compose up -d --build

Local runtime:
  cd frontend && npm run dev
  cd backend && npm run dev
  cd world-server && go run .
EOF
