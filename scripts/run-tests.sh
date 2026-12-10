#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
go_bin=${GO_BIN:-go}
if ! command -v "$go_bin" >/dev/null; then
  printf 'Go is required. Add it to PATH or set GO_BIN.\n' >&2
  exit 1
fi
case "${1:-all}" in
  integration)
    "$go_bin" test -count=1 -p=1 -timeout=15m ./internal/scenarios/integration/...
    ;;
  e2e)
    "$go_bin" test -count=1 -timeout=10m ./internal/scenarios -run '^TestUserJourney$'
    ;;
  all)
    "$go_bin" test -count=1 -p=1 -timeout=15m ./internal/scenarios/integration/...
    "$go_bin" test -count=1 -timeout=10m ./internal/scenarios -run '^TestUserJourney$'
    ;;
  *)
    printf 'Usage: %s [all|integration|e2e]\n' "$0" >&2
    exit 2
    ;;
esac
