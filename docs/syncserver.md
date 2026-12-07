# Community AH Sync Server (`syncserver/`)

`syncserver/` is a standalone Go + PostgreSQL service (`ah.sane.run`) that aggregates anonymous Auctionator price scans from desktop app clients (the sync is on by default and can be turned off in the app) and publishes merged daily price histories as gzipped JSON blobs.

## Endpoints (`syncserver/internal/api`)

- `GET /healthz`: Health check.
- `GET /v1/manifest.json`: Current snapshot metadata and available daily delta files (with URLs and SHA-256 digests).
- `GET /v1/snapshot.json.gz` & `GET /v1/days/<YYYY-MM-DD>.json.gz`: Published community market data blobs.
- `POST /v1/uploads`: Accepts gzipped or plain JSON auction scan batches (`X-Install-ID` required).

## Security, Validation & Abuse Controls

- **Body size limits:** `readUploadBody` enforces both raw request size and decompressed payload size (`MaxUploadBytes`), returning HTTP `413` on overflow even when gzip-compressed.
- **Realm & retention bounds:** Rejects observations older than `RETENTION_DAYS` or further than 1 day in the future so backfilled scans cannot silently alter or wipe published day blobs. Optional `ALLOWED_REALMS` allowlist restricts accepted realm keys.
- **Per-install anomaly tracking & quarantine:** Outlier price observations are deduplicated in `install_anomalies` (`PRIMARY KEY (install_id, realm_key, day, item_id)` with `ON CONFLICT DO NOTHING`) so duplicate batches on the same day do not trigger false quarantines; sustained anomalies across items/days quarantine the install ID.
- **IP hashing:** Client IPs are extracted cleanly via `net.SplitHostPort` (or `X-Forwarded-For` behind nginx) and hashed with a rotating daily salt (`IP_HASH_SECRET`).
- **Graceful shutdown:** Background publish/cleanup goroutines are tracked by a `sync.WaitGroup` so in-flight DB writes finish cleanly on `SIGINT`/`SIGTERM`.

## Deployment (`syncserver/deploy/`)

- `Dockerfile`: Multi-stage Go 1.27 build producing a minimal static binary (`ahsync`).
- `nginx-ah.sane.run.conf`: Reverse proxy with explicit security headers on static blob locations, rate limiting, and TLS termination.
- `backup.sh`: Atomic PostgreSQL dump via `.tmp` + `mv` with retention pruning.

## Testing & Build

```bash
cd syncserver
go vet ./...
go test -race -count=1 ./...
go build -o /tmp/ahsync ./cmd/ahsync && rm -f /tmp/ahsync
```
