# Docker Compose Deployment

For single-host Linux servers or quick evaluations, PanoptiCore ships with a production-ready `deploy/docker-compose.yml` and automated Bash operations scripts (`deploy/scripts/`).

## Prerequisites

- Docker Engine + Docker Compose v2 (`docker compose`)
- `git`, `openssl`
- Recommended: Reverse proxy (Nginx / Caddy / Traefik) for TLS termination

## Quick Install (`install.sh`)

```bash
git clone https://github.com/thaberkern/panopticore.git /opt/panopticore
cd /opt/panopticore
sudo ./deploy/scripts/install.sh
```

`install.sh` performs:
1. Prerequisite checks (`docker`, `docker compose`, `openssl`).
2. Interactive or automated `.env` generation from `deploy/.env.example` with strong `openssl rand -hex 32` secrets (`chmod 600`).
3. `docker compose -f deploy/docker-compose.yml up -d --build`.
4. Health-check polling on `http://127.0.0.1:${API_PORT:-8080}/api/v1/health`.

## Manual Configuration (`deploy/.env`)

If configuring manually, copy `deploy/.env.example` to `deploy/.env` and set at minimum:

```ini
APP_ENV=production
POSTGRES_PASSWORD=<strong-db-password>
JWT_SECRET=<at-least-32-chars-random-secret>
ADMIN_EMAIL=admin@example.com
ADMIN_PASSWORD=<strong-admin-password>
APP_BASE_URL=https://panopticore.example.com
```

Start the stack:

```bash
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build
```

## Day-2 Operations

### Updates (`update.sh`)
```bash
./deploy/scripts/update.sh
```
Automatically triggers a pre-update backup, pulls the latest Git changes, rebuilds containers, restarts services, and verifies `/api/v1/health`.

### Backups (`backup.sh`)
```bash
./deploy/scripts/backup.sh
```
Creates a timestamped archive containing:
- `pg_dump -Fc` custom-format PostgreSQL dump
- Encrypted/protected `.env` snapshot
- `metadata.txt` with `sha256sum` checksums
- Automatic retention pruning of older backups

Backups also contain employees that were deleted later, see [Employee Data & Privacy](/operator-guide/#employee-data-privacy-spec-0024).

### Restore (`restore.sh`)
```bash
./deploy/scripts/restore.sh /path/to/backup-dir
```
Validates SHA-256 checksums, stops the API container, runs `pg_restore`, restarts the stack, and polls `/api/v1/health`.

> [!WARNING]
> Always terminate TLS at a reverse proxy (Caddy, Nginx, or Traefik) in front of `FRONTEND_PORT` (`5173`) and `API_PORT` (`8080`) when exposing PanoptiCore to a network.
