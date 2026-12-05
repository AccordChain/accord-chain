#!/bin/bash
# Stop the 3-node testnet started by run_testnet.sh (by PID file, not pkill).
cd "$(dirname "$0")"
DATA="${ACCORD_DATA:-./data3}"
for i in 1 2 3; do
  if [ -f "$DATA/node$i.pid" ]; then
    kill "$(cat "$DATA/node$i.pid")" 2>/dev/null || true
    rm -f "$DATA/node$i.pid"
  fi
done
echo "testnet stopped"
