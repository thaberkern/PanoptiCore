#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/common.sh
source "${SCRIPT_DIR}/lib/common.sh"

APP_DIR=""
BACKUP_DIR="/var/backups/panopticore"
RETENTION_DAYS=14

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Create a compressed, checksum-verified backup of PanoptiCore PostgreSQL & .env configuration.

Options:
  --dir <path>             Installation directory (default: auto-detected or /opt/panopticore)
  --backup-dir <path>      Target directory for backup archives (default: /var/backups/panopticore)
  --retention-days <n>     Delete backups older than N days (default: 14; keeps newest backup)
  --quiet                  Suppress informational output (for cron/systemd timers)
  -h, --help               Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir)
      APP_DIR="${2:-}"
      shift 2
      ;;
    --backup-dir)
      BACKUP_DIR="${2:-}"
      shift 2
      ;;
    --retention-days)
      RETENTION_DAYS="${2:-14}"
      shift 2
      ;;
    --quiet)
      QUIET="true"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "Unknown option: $1"
      ;;
  esac
done

require_cmd docker
require_cmd sha256sum
require_cmd tar

APP_DIR="$(resolve_app_dir "${APP_DIR}")"
ENV_FILE="${APP_DIR}/deploy/.env"
load_env_file "${ENV_FILE}"

umask 077
mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

TIMESTAMP="$(date -u +%Y%m%d-%H%M%S)"
ARCHIVE_PATH="${BACKUP_DIR}/panopticore-backup-${TIMESTAMP}.tar.gz"
PG_USER="${POSTGRES_USER:-panopticore}"
PG_DB="${POSTGRES_DB:-panopticore}"

log_info "Dumping PostgreSQL database '${PG_DB}'..."
compose_cmd "${APP_DIR}" exec -T postgres pg_dump -U "${PG_USER}" -d "${PG_DB}" -Fc > "${TMP_DIR}/db.dump"
[[ -s "${TMP_DIR}/db.dump" ]] || die "Database dump is empty."

cp "${ENV_FILE}" "${TMP_DIR}/env.backup"
chmod 600 "${TMP_DIR}/env.backup"

GIT_COMMIT="unknown"
if [[ -d "${APP_DIR}/.git" ]] && command -v git >/dev/null 2>&1; then
  GIT_COMMIT="$(git -C "${APP_DIR}" rev-parse --short HEAD 2>/dev/null || echo "unknown")"
fi

{
  printf 'timestamp_utc=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf 'git_commit=%s\n' "${GIT_COMMIT}"
  printf 'postgres_db=%s\n' "${PG_DB}"
  printf 'postgres_user=%s\n' "${PG_USER}"
  printf 'sha256_db_dump=%s\n' "$(sha256sum "${TMP_DIR}/db.dump" | awk '{print $1}')"
  printf 'sha256_env_backup=%s\n' "$(sha256sum "${TMP_DIR}/env.backup" | awk '{print $1}')"
} > "${TMP_DIR}/metadata.txt"

tar -C "${TMP_DIR}" -czf "${ARCHIVE_PATH}" db.dump env.backup metadata.txt
chmod 600 "${ARCHIVE_PATH}"

log_info "Backup created: ${ARCHIVE_PATH}"

# Retention: keep at least the newest archive, delete older ones beyond RETENTION_DAYS.
if [[ "${RETENTION_DAYS}" =~ ^[0-9]+$ ]] && (( RETENTION_DAYS > 0 )); then
  mapfile -t all_backups < <(find "${BACKUP_DIR}" -maxdepth 1 -type f -name 'panopticore-backup-*.tar.gz' | sort -r)
  if (( ${#all_backups[@]} > 1 )); then
    mapfile -t expired_backups < <(find "${BACKUP_DIR}" -maxdepth 1 -type f -name 'panopticore-backup-*.tar.gz' -mtime "+${RETENTION_DAYS}" | sort)
    for old_file in "${expired_backups[@]}"; do
      if [[ "${old_file}" != "${all_backups[0]}" ]]; then
        rm -f "${old_file}"
        log_info "Pruned expired backup: ${old_file}"
      fi
    done
  fi
fi
