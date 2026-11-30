#!/bin/sh
# Generate a first-run .env with random secrets. Existing .env files are left untouched.
set -e
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
DEST=${1:-"$ROOT/.env"}
EXAMPLE=${2:-"$ROOT/.env.example"}

if [ -f "$DEST" ]; then
  echo "$DEST already exists; leaving it unchanged"
  exit 0
fi

# Prefer a local platform binary, then Go, then a one-shot golang container.
if [ -x "$ROOT/backend/nextassets" ]; then
  "$ROOT/backend/nextassets" gen-env "$DEST" "$EXAMPLE"
  exit $?
fi
if command -v go >/dev/null 2>&1; then
  (cd "$ROOT/backend" && go run . gen-env "$DEST" "$EXAMPLE")
  exit $?
fi

echo "Go is required once to generate NATS callout keys. Install Go, or run:" >&2
echo "  docker compose run --rm --no-deps --entrypoint /app/nextassets backend gen-env /tmp/out.env" >&2
echo "and copy the result to $DEST (this script will not overwrite an existing file)." >&2
exit 1
