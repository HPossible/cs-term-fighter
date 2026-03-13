#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "==> Backend battle logic/integration checks"
pushd "$ROOT_DIR" >/dev/null
go test ./backend/internal/battle/... ./backend/internal/http/handlers/... ./backend/internal/http/middleware/... ./backend/internal/realtime/... -count=1
popd >/dev/null

echo "==> Frontend battle behavior checks"
pushd "$ROOT_DIR/frontend" >/dev/null
npm run test:battle
popd >/dev/null

echo "==> World-server battle invite integration checks"
pushd "$ROOT_DIR/world-server" >/dev/null
go test -run '^TestWorldHub_BattleInvite' -count=1 .
popd >/dev/null

echo "Battle suites passed."
