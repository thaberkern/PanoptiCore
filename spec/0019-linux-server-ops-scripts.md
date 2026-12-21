# SPEC-0019: Linux Server Operations Scripts (Install, Update, Backup & Restore)

- **Status:** Approved
- **Related ADRs:** [ADR-0001](../adr/0001-monorepo-and-scaffolding.md)
- **Related Specs:** [SPEC-0015](./0015-quality-security-and-testing-hardening.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md)

---

## 1. Purpose & Scope

Provide standardized, idempotent, and ShellCheck-compliant Bash scripts for operating **PanoptiCore** manually on a Linux server using **Docker Engine + Docker Compose**, **Git-based installation/updates**, **local PostgreSQL backups**, and **HTTP behind an external reverse proxy / load balancer**.

---

## 2. Deployment Model & Directory Layout

- **Runtime:** Docker Engine + Docker Compose v2 (`deploy/docker-compose.yml`).
- **Source & Build:** Git repository checkout (`git clone` / `git fetch` / tag or branch checkout) followed by local `docker compose build`.
- **Network / TLS:** Backend (`:8080`) and Frontend (`:5173` / `:80`) are exposed on HTTP for integration behind an external corporate reverse proxy or load balancer.
- **Files:**
  - `deploy/.env.example` — Documented production environment template (`APP_ENV`, `JWT_SECRET`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `POSTGRES_*`, `APP_BASE_URL`, `SMTP_*`, `API_PORT`, `FRONTEND_PORT`).
  - `deploy/docker-compose.yml` — Updated to load `.env`, use `restart: unless-stopped`, and pass production/SMTP/Quality-Seal environment variables.
  - `deploy/scripts/lib/common.sh` — Shared helper library (logging, prerequisite checks, `.env` loading, health polling, checksum verification, `trap` cleanup).
  - `deploy/scripts/install.sh` — Initial server installation.
  - `deploy/scripts/update.sh` — Safe update with automatic pre-update backup.
  - `deploy/scripts/backup.sh` — Consistent PostgreSQL + `.env` backup with retention.
  - `deploy/scripts/restore.sh` — Checksum-verified database (and optional `.env`) restore.

---

## 3. Script Specifications

### 3.1 `install.sh` — Initial Installation
- **CLI Flags:**
  - `--dir <path>` (default: `/opt/panopticore`)
  - `--repo <git-url>` (optional when running from an existing checkout)
  - `--ref <tag|branch>` (default: `master`)
  - `--non-interactive` (skip prompts; generate or use env-provided secrets)
- **Prerequisite Checks:** Verifies `git`, `docker`, `docker compose` (v2), `openssl`, `curl`, and `sha256sum`.
- **Secret & `.env` Initialization:**
  - Creates `deploy/.env` from `deploy/.env.example` if not present.
  - Generates strong random secrets (`openssl rand -hex 32`) for `JWT_SECRET`, `POSTGRES_PASSWORD`, and initial `ADMIN_PASSWORD` (unless provided).
  - Sets `APP_ENV=production` and enforces `chmod 600` on `deploy/.env`.
- **Build, Start & Verification:**
  - Runs `docker compose build` and `docker compose up -d`.
  - Polls `/api/v1/health` and `/ready` until healthy (with configurable timeout).

### 3.2 `update.sh` — Controlled Update
- **CLI Flags:**
  - `--dir <path>` (default: `/opt/panopticore` or current repo root)
  - `--ref <tag|branch>` (target tag/branch; defaults to current branch fast-forward)
  - `--skip-backup` (optional; pre-update backup is enabled by default)
  - `--backup-dir <path>` (default: `/var/backups/panopticore`)
- **Workflow:**
  1. Records current Git commit/tag for rollback reference.
  2. Executes `backup.sh` unless `--skip-backup` is passed.
  3. Fetches updates (`git fetch --tags --prune`) and checks out / fast-forwards (`git pull --ff-only`) to the target ref.
  4. Rebuilds and restarts services (`docker compose build && docker compose up -d --remove-orphans`). Embedded SQL migrations run automatically on backend startup.
  5. Polls `/api/v1/health` and `/ready`. On failure, prints clear rollback instructions referencing the pre-update Git ref and backup archive.

### 3.3 `backup.sh` — Database & Configuration Backup
- **CLI Flags:**
  - `--dir <app-path>`
  - `--backup-dir <path>` (default: `/var/backups/panopticore`)
  - `--retention-days <n>` (default: `14`)
  - `--quiet` (suitable for `cron` / `systemd` timers)
- **Archive Format (`<backup-dir>/panopticore-backup-YYYYMMDD-HHMMSS.tar.gz`):**
  - `db.dump` — Consistent PostgreSQL custom-format dump (`pg_dump -Fc`) executed via `docker compose exec -T postgres`.
  - `env.backup` — Copy of `deploy/.env`.
  - `metadata.txt` — Timestamp (UTC), Git commit/tag, PostgreSQL database/user, and `sha256sum` checksums for `db.dump` and `env.backup`.
- **Security & Retention:**
  - Created with `umask 077` (`chmod 600`).
  - Prunes archives older than `retention-days`, always preserving at least the newest backup.

### 3.4 `restore.sh` — Verified Restore
- **CLI Flags:**
  - `<backup-archive.tar.gz>` (positional argument, required)
  - `--dir <app-path>`
  - `--restore-env` (also restore `deploy/.env`, backing up current `.env` to `.env.pre-restore`)
  - `--yes` (non-interactive confirmation bypass)
- **Workflow:**
  1. Extracts archive into a secure temporary directory (`mktemp -d`, cleaned up on `EXIT` via `trap`).
  2. Validates `sha256sum` against `metadata.txt` before touching the running system.
  3. Prompts for confirmation unless `--yes` is provided.
  4. Stops `backend` and `frontend` containers (`docker compose stop backend frontend`) to close active DB connections while keeping `postgres` running.
  5. Optionally restores `deploy/.env` (`--restore-env`, `chmod 600`).
  6. Restores `db.dump` using `pg_restore --clean --if-exists --no-owner --no-privileges`.
  7. Starts all services (`docker compose up -d`) and verifies `/api/v1/health` and `/ready`.

---

## 4. Quality, Security & Documentation Requirements

- All scripts must start with `#!/usr/bin/env bash` and `set -euo pipefail`.
- All scripts must pass `shellcheck` with zero warnings/errors.
- Document script usage, environment variables, and cron/systemd timer examples in `deploy/README.md`.

---

## 5. Acceptance Criteria

1. `install.sh --non-interactive` bootstraps a working Docker Compose stack with generated `APP_ENV=production` secrets and passes `/api/v1/health` and `/ready`.
2. `backup.sh` produces a `chmod 600` `.tar.gz` archive containing `db.dump`, `env.backup`, and `metadata.txt` with valid SHA-256 checksums and enforces retention.
3. `restore.sh` verifies checksums, restores the PostgreSQL dump cleanly, restarts services, and passes health checks.
4. `update.sh` creates a pre-update backup, updates the Git checkout, rebuilds containers, and verifies health checks.
5. `shellcheck deploy/scripts/*.sh deploy/scripts/lib/*.sh` passes cleanly.
