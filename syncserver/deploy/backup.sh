#!/usr/bin/env bash
set -euo pipefail
BACKUP_DIR="/opt/wow-ah-sync/backups"
mkdir -p "$BACKUP_DIR"
STAMP="$(date -u +%Y%m%d-%H%M%S)"
OUT="${BACKUP_DIR}/ahsync-${STAMP}.sql.gz"
TMP="${OUT}.tmp"
trap 'rm -f "$TMP"' EXIT
docker exec wow-ah-sync-db pg_dump -U ahsync -d ahsync | gzip -9 > "$TMP"
mv "$TMP" "$OUT"
trap - EXIT
find "$BACKUP_DIR" -name 'ahsync-*.sql.gz' -mtime +14 -delete
