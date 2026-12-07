#!/bin/bash
# Accord Chain — snapshot backup of a node's chain data.
# Usage: ./scripts/backup-chain.sh <data-dir> <backup-dir>
# Chain data is append-only (chain.jsonl + atomic state.json), so a plain
# copy is consistent without stopping the node. Keeps the last 7 snapshots.
# WARNING: the snapshot contains data/keys/*.key — store backups encrypted
# or offline. Never upload a backup to a public place.
set -euo pipefail
DATA="${1:-./data}"
DEST="${2:-/var/backups/accord}"
mkdir -p "$DEST"
TS=$(date +%Y%m%d-%H%M%S)
OUT="$DEST/accord-backup-$TS.tar.gz"
tar -czf "$OUT" -C "$(dirname "$DATA")" "$(basename "$DATA")"
chmod 600 "$OUT"
echo "backup written: $OUT ($(du -h "$OUT" | cut -f1))"
# Keep only the newest 7 snapshots.
ls -t "$DEST"/accord-backup-*.tar.gz | tail -n +8 | xargs -r rm -f
echo "snapshots kept: $(ls "$DEST"/accord-backup-*.tar.gz | wc -l)"
