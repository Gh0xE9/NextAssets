#!/bin/sh
# First-run helper: generate .env if missing, then start the stack.
set -e
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
"$ROOT/scripts/gen-env.sh" "$ROOT/.env" "$ROOT/.env.example"
cd "$ROOT"
exec docker compose up "$@"
