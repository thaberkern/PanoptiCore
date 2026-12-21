# PanoptiCore — Linux Server Operations Guide

Operational scripts for installing, updating, backing up, and restoring **PanoptiCore** on a Linux server using Docker Engine + Docker Compose behind an external reverse proxy (`SPEC-0019`).

## Prerequisites

- Linux server with `git`, `docker`, `docker compose` (v2), `openssl`, `curl`, `tar`, and `sha256sum`.
- External reverse proxy / load balancer forwarding HTTPS traffic to `FRONTEND_PORT` (default `5173`) and/or `API_PORT` (default `8080`).

## 1. Initial Installation (`install.sh`)

```bash
# Clone & install into /opt/panopticore non-interactively
./deploy/scripts/install.sh \
  --dir /opt/panopticore \
  --repo https://github.com/your-org/panopticore.git \
  --ref v0.14.0 \
  --non-interactive
```

- Generates `deploy/.env` (`chmod 600`) from `deploy/.env.example` with strong random `POSTGRES_PASSWORD`, `JWT_SECRET`, and initial `ADMIN_PASSWORD`.
- Builds and starts `postgres`, `backend`, and `frontend`, then polls `/api/v1/health` and `/ready`.

## 2. Backup (`backup.sh`)

```bash
./deploy/scripts/backup.sh --dir /opt/panopticore --backup-dir /var/backups/panopticore --retention-days 14
```

- Produces `panopticore-backup-YYYYMMDD-HHMMSS.tar.gz` (`chmod 600`) containing:
  - `db.dump` (`pg_dump -Fc`)
  - `env.backup` (`deploy/.env`)
  - `metadata.txt` (UTC timestamp, Git commit, SHA-256 checksums)
- Automatically prunes backups older than `--retention-days` while always keeping at least the newest archive.

### Automated Daily Backup (Cron Example)

```cron
0 2 * * * /opt/panopticore/deploy/scripts/backup.sh --dir /opt/panopticore --backup-dir /var/backups/panopticore --retention-days 14 --quiet
```

## 3. Update (`update.sh`)

```bash
./deploy/scripts/update.sh --dir /opt/panopticore --ref v0.14.0
```

- Automatically creates a pre-update backup via `backup.sh` (disable with `--skip-backup`).
- Fetches Git tags/commits, checks out the target ref, rebuilds containers, and verifies `/api/v1/health` and `/ready`.
- Embedded SQL migrations run automatically when the backend starts.

## 4. Restore (`restore.sh`)

```bash
./deploy/scripts/restore.sh /var/backups/panopticore/panopticore-backup-20261221-020000.tar.gz \
  --dir /opt/panopticore \
  --restore-env
```

- Validates SHA-256 checksums in `metadata.txt` before modifying the system.
- Stops `backend` and `frontend`, optionally restores `deploy/.env` (backing up the current file to `.env.pre-restore`), restores `db.dump` via `pg_restore`, restarts the stack, and verifies health.
