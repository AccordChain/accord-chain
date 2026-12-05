#!/bin/bash
# Accord Mainnet v1 — 3-node local testnet, $0.
# All three validators must run, or the round-robin chain stalls.
set -e
cd "$(dirname "$0")"
export PATH="$PATH:/usr/local/go/bin"
if [ ! -x ./accord ]; then go build -o accord .; fi
DATA="${ACCORD_DATA:-./data3}"
if [ ! -f "$DATA/genesis.json" ]; then
  ./accord init --data-dir "$DATA" --validators 3 --block-time 1
fi
# Each node needs its own copy of the chain data (separate data dirs),
# sharing the same genesis. Copy genesis + keys into per-node dirs.
for i in 1 2 3; do
  mkdir -p "$DATA/node$i/keys"
  cp "$DATA/genesis.json" "$DATA/node$i/genesis.json"
  cp "$DATA/keys/validator$i.key" "$DATA/node$i/keys/validator$i.key"
done
./accord node --data-dir "$DATA/node1" --port 8001 --validator validator1.key --peers http://127.0.0.1:8002,http://127.0.0.1:8003 --block-time 1 > "$DATA/node1.log" 2>&1 &
echo $! > "$DATA/node1.pid"
./accord node --data-dir "$DATA/node2" --port 8002 --validator validator2.key --peers http://127.0.0.1:8001,http://127.0.0.1:8003 --block-time 1 > "$DATA/node2.log" 2>&1 &
echo $! > "$DATA/node2.pid"
./accord node --data-dir "$DATA/node3" --port 8003 --validator validator3.key --peers http://127.0.0.1:8001,http://127.0.0.1:8002 --block-time 1 > "$DATA/node3.log" 2>&1 &
echo $! > "$DATA/node3.pid"
sleep 2
echo "3-node testnet up:"
for p in 8001 8002 8003; do curl -s http://127.0.0.1:$p/status; echo; done
echo "Stop with: ./stop_testnet.sh"
