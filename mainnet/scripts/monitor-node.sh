#!/bin/bash
# Accord Chain — node health check for monitoring (cron every 5 min).
# Usage: ./scripts/monitor-node.sh [node-url] [state-file]
# Checks /status (reachable) and /validate. Height check: the node only
# produces an empty block every 30s when idle (1s target when txs are
# pending), so height is expected to advance at least every 30s — alert
# only if it has not moved for over 90s. Exits 0 healthy, 1 on failure.
set -u
NODE="${1:-http://127.0.0.1:8001}"
STATE="${2:-/tmp/accord-monitor-state}"
fail() { echo "$(date -u +%FT%TZ) ALERT accord node $NODE: $1" >&2; exit 1; }
STATUS=$(curl -fsS -m 5 "$NODE/status" 2>/dev/null) || fail "status endpoint unreachable"
HEIGHT=$(echo "$STATUS" | grep -o '"height":[0-9]*' | grep -o '[0-9]*')
[ -n "$HEIGHT" ] || fail "no height in /status"
NOW=$(date +%s)
if [ -f "$STATE" ]; then
  read -r PREVHEIGHT PREVTS < "$STATE" || true
  if [ "$HEIGHT" = "$PREVHEIGHT" ] && [ $((NOW - PREVTS)) -gt 90 ]; then
    fail "height stalled at $HEIGHT for over 90s (block production stopped)"
  fi
  if [ "$HEIGHT" != "$PREVHEIGHT" ]; then
    echo "$HEIGHT $NOW" > "$STATE"
  fi
else
  echo "$HEIGHT $NOW" > "$STATE"
fi
VALID=$(curl -fsS -m 5 "$NODE/validate" 2>/dev/null) || fail "validate endpoint unreachable"
echo "$VALID" | grep -q '"valid":true' || fail "chain invalid: $VALID"
echo "$(date -u +%FT%TZ) OK height=$HEIGHT"
exit 0
