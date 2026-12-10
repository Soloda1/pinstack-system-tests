#!/usr/bin/env bash
set -euo pipefail

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
workspace=$(dirname -- "$repo")
cd "$repo"

export USER_SERVICE_CONTEXT="$workspace/pinstack-user-service"
export AUTH_SERVICE_CONTEXT="$workspace/pinstack-auth-service"
export POST_SERVICE_CONTEXT="$workspace/pinstack-post-service"
export RELATION_SERVICE_CONTEXT="$workspace/pinstack-relation-service"
export NOTIFICATION_SERVICE_CONTEXT="$workspace/pinstack-notification-service"
export API_GATEWAY_CONTEXT="$workspace/pinstack-api-gateway"
for context in "$USER_SERVICE_CONTEXT" "$AUTH_SERVICE_CONTEXT" "$POST_SERVICE_CONTEXT" \
  "$RELATION_SERVICE_CONTEXT" "$NOTIFICATION_SERVICE_CONTEXT" "$API_GATEWAY_CONTEXT"; do
  if [[ ! -f "$context/Dockerfile" ]]; then
    printf 'Missing local service repository: %s\n' "$context" >&2
    exit 1
  fi
done

compose=(docker compose -f docker-compose.test.yml)
"${compose[@]}" config --quiet
if ! docker network inspect pinstack-test >/dev/null 2>&1; then
  docker network create pinstack-test >/dev/null
fi
"${compose[@]}" up -d --build --wait --wait-timeout 180

for (( attempt=1; attempt<=40; attempt++ )); do
  if curl --silent --fail --max-time 3 'http://localhost:42080/api/v1/posts/list?limit=1' >/dev/null; then
    printf 'Test Gateway and Post Service are ready.\n'
    exit 0
  fi
  sleep 1
done
"${compose[@]}" ps -a >&2
printf 'Test Gateway did not answer the readiness request.\n' >&2
exit 1
