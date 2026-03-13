#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_CACHE_DIR="$ROOT_DIR/.cache/go-build"
GO_PATH_DIR="$ROOT_DIR/.cache/go"
GO_MOD_CACHE_DIR="$GO_PATH_DIR/pkg/mod"

require_cmd() {
  local cmd="$1"
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Missing required command: $cmd" >&2
    exit 1
  fi
}

run_step() {
  local label="$1"
  shift

  echo "==> $label"
  "$@"
  echo
}

run_frontend_tests() {
  cd "$ROOT_DIR/frontend"
  npm test
}

run_backend_tests() {
  cd "$ROOT_DIR/backend"
  go test ./... | awk 'index($0, "[no test files]") == 0'
}

run_world_server_tests() {
  cd "$ROOT_DIR/world-server"
  go test ./... | awk 'index($0, "[no test files]") == 0'
}

require_cmd npm
require_cmd go
mkdir -p "$GO_CACHE_DIR"
mkdir -p "$GO_MOD_CACHE_DIR"

run_step "Running frontend tests" run_frontend_tests
GOCACHE="$GO_CACHE_DIR" GOPATH="$GO_PATH_DIR" GOMODCACHE="$GO_MOD_CACHE_DIR" run_step "Running backend tests" run_backend_tests
GOCACHE="$GO_CACHE_DIR" GOPATH="$GO_PATH_DIR" GOMODCACHE="$GO_MOD_CACHE_DIR" run_step "Running world-server tests" run_world_server_tests

echo "All automated tests passed."
