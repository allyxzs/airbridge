#!/bin/sh
# AirBridge data backup: tar the SQLite database and content store.
# Usage: scripts/backup.sh <data-dir> <output-dir>
set -eu
SRC="${1:?data directory required}"
OUT="${2:?output directory required}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$OUT"
tar -czf "$OUT/airbridge-backup-$STAMP.tar.gz" -C "$SRC" .
echo "backup written to $OUT/airbridge-backup-$STAMP.tar.gz"
