#!/usr/bin/env bash
# Smoke test for the enterprise-intel API (/api/v1/intel) against a running platform.
#
#   NEXTASSETS_USER=admin NEXTASSETS_PASS='...' scripts/intel-smoke.sh
#
# Optional: NEXTASSETS_URL (default http://127.0.0.1:18080).
#
# Without intel credentials configured, it stores throw-away Qichacha keys to
# exercise the full path (the vendor rejects them, so nothing is billed) and
# removes them again. With credentials configured, it only runs the free
# credential test; set INTEL_SMOKE_LIVE=1 to also run one billed ICP lookup for
# INTEL_SMOKE_KEYWORD. The password and session token are never printed.
set -u
BASE="${NEXTASSETS_URL:-http://127.0.0.1:18080}"
U="${NEXTASSETS_USER:-}"
P="${NEXTASSETS_PASS:-}"
if [ -z "$U" ] || [ -z "$P" ]; then
  echo "usage: NEXTASSETS_USER=<user> NEXTASSETS_PASS=<password> scripts/intel-smoke.sh" >&2
  exit 2
fi
fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
CODE=0; BODY=""
req() { # method path [data] [token]
  local m="$1" p="$2" d="${3:-}" t="${4:-}"
  local args=(-sS -m 60 -o "$TMP/body" -w '%{http_code}' -X "$m" -H 'Content-Type: application/json')
  [ -n "$t" ] && args+=(-H "Authorization: Bearer $t")
  [ -n "$d" ] && args+=(--data-binary "$d")
  CODE=$(curl "${args[@]}" "$BASE$p" 2>/dev/null) || CODE=000
  BODY=$(cat "$TMP/body" 2>/dev/null)
}
check() { if [ "$2" = "$3" ]; then echo "PASS  $1 (HTTP $3)"; else echo "FAIL  $1: expected HTTP $2, got $3 -- $BODY"; fail=$((fail+1)); fi; }
field() { python -I -c 'import sys,json
d=json.load(sys.stdin)
v=d
for k in sys.argv[1:]:
    v=v.get(k) if isinstance(v,dict) else None
print("" if v is None else v)' "$1" < "$TMP/body" 2>/dev/null; }
# Build a JSON object with \uXXXX escapes so non-ASCII keywords survive any shell locale.
json_obj() { python -I -c 'import json,sys
a=sys.argv[1:]
print(json.dumps({a[i]: a[i+1] for i in range(0, len(a), 2)}))' "$@"; }

echo "== 1. login =="
req POST /api/v1/auth/login "$(python -I -c 'import json,sys; print(json.dumps({"username":sys.argv[1],"password":sys.argv[2]}))' "$U" "$P")"
check "login" 200 "$CODE"
TOKEN=$(field token)
[ -z "$TOKEN" ] && { echo "no token; aborting"; exit 1; }

echo "== 2. status =="
req GET /api/v1/intel/status "" "$TOKEN"
check "GET /intel/status" 200 "$CODE"
PROVIDER=$(field provider); CONFIGURED=$(field configured)
echo "      provider=$PROVIDER configured=$CONFIGURED"

echo "== 3. history + auth gate =="
req GET "/api/v1/intel/history?limit=5" "" "$TOKEN"
check "GET /intel/history" 200 "$CODE"
req GET /api/v1/intel/status
check "unauthenticated -> 401" 401 "$CODE"

if [ "$CONFIGURED" = "True" ]; then
  echo "== 4. credential test with the configured provider (normally not billed) =="
  req POST /api/v1/intel/test "{\"provider\":\"$PROVIDER\"}" "$TOKEN"
  check "POST /intel/test" 200 "$CODE"
  echo "      ok=$(field ok) latency_ms=$(field latency_ms) message=$(field message)"
  if [ "${INTEL_SMOKE_LIVE:-0}" = "1" ]; then
    KW="${INTEL_SMOKE_KEYWORD:?set INTEL_SMOKE_KEYWORD to the company to look up}"
    echo "== 5. one billed ICP lookup: $KW =="
    req POST /api/v1/intel/icp "$(json_obj keyword "$KW")" "$TOKEN"
    check "POST /intel/icp" 200 "$CODE"
    echo "      records=$(python -I -c 'import sys,json; print(len(json.load(sys.stdin).get("records",[])))' < "$TMP/body") cached=$(field cached)"
  fi
else
  echo "== 4. lookups without credentials =="
  req POST /api/v1/intel/icp "$(json_obj keyword "腾讯科技（深圳）有限公司")" "$TOKEN"
  check "icp unconfigured -> 400" 400 "$CODE"
  req POST /api/v1/intel/icp '{"keyword":"   "}' "$TOKEN"
  check "empty keyword -> 400" 400 "$CODE"

  echo "== 5. throw-away Qichacha keys: masking + validation =="
  req PUT /api/v1/settings '{"settings":{"intel.provider":"qichacha","intel.qcc_key":"boguskey000000","intel.qcc_secret_key":"bogussecret0000"}}' "$TOKEN"
  check "PUT /settings" 200 "$CODE"
  case "$BODY" in *boguskey000000*|*bogussecret0000*) echo "FAIL  secret echoed in full"; fail=$((fail+1));; *) echo "PASS  secrets are masked";; esac
  req PUT /api/v1/settings '{"settings":{"intel.provider":"nope"}}' "$TOKEN"
  check "invalid provider rejected -> 400" 400 "$CODE"

  echo "== 6. full path to Qichacha with rejected keys =="
  req POST /api/v1/intel/test '{"provider":"qichacha"}' "$TOKEN"
  check "POST /intel/test" 200 "$CODE"
  echo "      ok=$(field ok) message=$(field message)"
  req POST /api/v1/intel/icp "$(json_obj keyword "腾讯科技（深圳）有限公司")" "$TOKEN"
  check "icp vendor error -> 502" 502 "$CODE"
  req POST /api/v1/intel/equity "$(json_obj company "腾讯科技（深圳）有限公司" level 2)" "$TOKEN"
  check "equity vendor error -> 502" 502 "$CODE"
  req POST /api/v1/intel/icp '{"keyword":"https://www.example.com/a"}' "$TOKEN"
  check "domain keyword on Qichacha -> 400" 400 "$CODE"

  echo "== 7. history + cleanup =="
  req GET "/api/v1/intel/history?limit=10" "" "$TOKEN"
  check "GET /intel/history" 200 "$CODE"
  echo "      total=$(field total)"
  req PUT /api/v1/settings '{"settings":{},"clear":["intel.qcc_key","intel.qcc_secret_key"]}' "$TOKEN"
  check "clear throw-away keys" 200 "$CODE"
  req DELETE /api/v1/intel/history "" "$TOKEN"
  check "DELETE /intel/history" 200 "$CODE"
fi

req POST /api/v1/auth/logout '{}' "$TOKEN" >/dev/null
echo
echo "RESULT: $fail failure(s)"
exit $fail
