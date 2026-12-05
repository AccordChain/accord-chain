#!/bin/bash
# Accord Mainnet v1 — single node, local only, $0.
# Single-node runs use a 1-validator genesis, otherwise the chain
# waits for validators that are not running. For 3 validators,
# use run_testnet.sh instead.
set -e
cd "$(dirname "$0")"
export PATH="$PATH:/usr/local/go/bin"
if [ ! -x ./accord ]; then go build -o accord .; fi
DATA="${ACCORD_DATA:-./data}"
if [ ! -f "$DATA/genesis.json" ]; then
  ./accord init --data-dir "$DATA" --validators 1 --block-time 1
fi
echo "Starting single node on http://127.0.0.1:8001/ (Ctrl-C to stop)"
exec ./accord node --data-dir "$DATA" --port 8001 --validator validator1.key --block-time 1
