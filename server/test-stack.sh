#!/bin/sh
#
# Runs a test stack beside production on the same VPS (server/README.md, Ambiente de teste):
# the full docker-compose.yml under its own project name, env file and volumes, with WireGuard
# inside its own container, so production's wg0, ports and Compose project stay untouched.
#
#   sudo ./test-stack.sh up -d --build
#   sudo ./test-stack.sh logs provisiond
#   sudo ./test-stack.sh down
set -eu

cd "$(dirname "$0")"

[ -f .env.test ] || {
    echo "create server/.env.test from .env.test.example first" >&2
    exit 1
}

# Without -p the project would be named after this folder, like production's, and Compose
# could treat production's containers as its own.
exec docker compose -p govpn-test --env-file .env.test -f docker-compose.yml "$@"
