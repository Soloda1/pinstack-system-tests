#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
case "${1:-}" in
  '') docker compose -f docker-compose.test.yml down ;;
  --volumes) docker compose -f docker-compose.test.yml down --volumes ;;
  *) printf 'Usage: %s [--volumes]\n' "$0" >&2; exit 2 ;;
esac
