#!/usr/bin/env bash
# Runs the provider's acceptance tests against a local sbomify built from source.
# Usage: scripts/run-acceptance-tests.sh <path to a sbomify/sbomify checkout>
# Leaves the sbomify stack running; stop it with: docker compose ... down -v (same -f files, in the checkout).
set -euo pipefail

sbomify_checkout=$(cd "${1:?usage: $0 <sbomify checkout>}" && pwd)
provider_dir=$(cd "$(dirname "$0")/.." && pwd)
# Own project name and loopback-only ports, so the stack coexists with other local stacks on the default ports.
export COMPOSE_PROJECT_NAME=sbomify-tf-acc HTTP_PORT=${HTTP_PORT:-58000} HTTPS_PORT=${HTTPS_PORT:-58443}
export POSTGRES_PORT=127.0.0.1:55432 REDIS_PORT=127.0.0.1:56379 S3_API_PORT=127.0.0.1:59000
compose=(docker compose --project-directory "$sbomify_checkout" -f "$sbomify_checkout/docker-compose.yml" -f "$sbomify_checkout/docker-compose.dev.yml")

[ -f "$sbomify_checkout/.env" ] || cp "$sbomify_checkout/.env.example" "$sbomify_checkout/.env"
"${compose[@]}" build sbomify-backend >&2
"${compose[@]}" up -d sbomify-db sbomify-redis sbomify-s3 >&2
"${compose[@]}" run --rm sbomify-migrations >&2
# --no-deps: the API needs neither the Vite dev server nor Keycloak.
"${compose[@]}" up -d --no-deps sbomify-backend sbomify-caddy >&2

sbomify_host=http://127.0.0.1:${HTTP_PORT:-8000}
for _ in $(seq 60); do
  [ "$(curl -s -o /dev/null -w '%{http_code}' "$sbomify_host/api/v2/openapi.json")" = 200 ] && break
  sleep 2
done

token_line=$("${compose[@]}" exec -T sbomify-backend python manage.py shell < "$provider_dir/scripts/seed_acceptance_workspace.py" | grep '^SBOMIFY_TOKEN=')
export SBOMIFY_HOST=$sbomify_host SBOMIFY_TOKEN=${token_line#SBOMIFY_TOKEN=} TF_ACC=1
cd "$provider_dir" && go test -count=1 -v ./...
