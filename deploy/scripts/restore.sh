#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/common.sh
source "${SCRIPT_DIR}/lib/common.sh"

ARCHIVE_PATH=""
APP_DIR=""
RESTORE_ENV="false"
AUTO_YES="false"

usage() {
  cat <<EOF
Usage: $(basename "$0") <backup-archive.tar.gz> [OPTIONS]

Restore PanoptiCore PostgreSQL database (and optionally .env) from a backup archive.

Options:
  --dir <path>      Installation directory (default: auto-detected or /opt/panopticore)
  --restore-env     Also restore deploy/.env (backs up current .env to .env.pre-restore)
  --yes             Skip interactive confirmation prompt
  -h, --help        Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir)
      APP_DIR="${2:-}"
      shift 2
      ;;
    --restore-env)
      RESTORE_ENV="true"
      shift
      ;;
    --yes)
      AUTO_YES="true"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      die "Unknown option: $1"
      ;;
    *)
      if [[ -z "${ARCHIVE_PATH}" ]]; then
        ARCHIVE_PATH="$1"
      else
        die "Unexpected positional argument: $1"
      fi
      shift
      ;;
  esac
done

[[ -n "${ARCHIVE_PATH}" ]] || { usage; die "Backup archive path is required."; }
[[ -f "${ARCHIVE_PATH}" ]] || die "Backup archive not found: ${ARCHIVE_PATH}"

require_cmd docker
require_cmd sha256sum
require_cmd tar
require_cmd curl

APP_DIR="$(resolve_app_dir "${APP_DIR}")"
ENV_FILE="${APP_DIR}/deploy/.env"
load_env_file "${ENV_FILE}"

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

log_info "Extracting and verifying backup archive: ${ARCHIVE_PATH}..."
tar -C "${TMP_DIR}" -xzf "${ARCHIVE_PATH}"

[[ -f "${TMP_DIR}/db.dump" ]] || die "Archive missing db.dump"
[[ -f "${TMP_DIR}/metadata.txt" ]] || die "Archive missing metadata.txt"

expected_db_sha="$(grep '^sha256_db_dump=' "${TMP_DIR}/metadata.txt" | cut -d= -f2-)"
actual_db_sha="$(sha256sum "${TMP_DIR}/db.dump" | awk '{print $1}')"
[[ -n "${expected_db_sha}" && "${expected_db_sha}" == "${actual_db_sha}" ]] || die "Checksum mismatch for db.dump!"

if [[ -f "${TMP_DIR}/env.backup" ]]; then
  expected_env_sha="$(grep '^sha256_env_backup=' "${TMP_DIR}/metadata.txt" | cut -d= -f2-)"
  actual_env_sha="$(sha256sum "${TMP_DIR}/env.backup" | awk '{print $1}')"
  [[ -n "${expected_env_sha}" && "${expected_env_sha}" == "${actual_env_sha}" ]] || die "Checksum mismatch for env.backup!"
fi

log_info "Checksum verification passed."

if [[ "${AUTO_YES}" != "true" ]]; then
  read -r -p "This will overwrite the current PanoptiCore database. Continue? [y/N] " confirm
  [[ "${confirm}" =~ ^[Yy]$ ]] || die "Restore aborted by user."
fi

log_info "Stopping backend and frontend containers..."
compose_cmd "${APP_DIR}" stop backend frontend || true

if [[ "${RESTORE_ENV}" == "true" ]]; then
  [[ -f "${TMP_DIR}/env.backup" ]] || die "Archive does not contain env.backup"
  cp "${ENV_FILE}" "${ENV_FILE}.pre-restore"
  chmod 600 "${ENV_FILE}.pre-restore"
  cp "${TMP_DIR}/env.backup" "${ENV_FILE}"
  chmod 600 "${ENV_FILE}"
  load_env_file "${ENV_FILE}"
  log_info "Restored ${ENV_FILE} (previous saved to ${ENV_FILE}.pre-restore)."
fi

PG_USER="${POSTGRES_USER:-panopticore}"
PG_DB="${POSTGRES_DB:-panopticore}"

log_info "Ensuring postgres container is running..."
compose_cmd "${APP_DIR}" up -d postgres
sleep 2

log_info "Restoring PostgreSQL database '${PG_DB}'..."
compose_cmd "${APP_DIR}" exec -T postgres pg_restore \
  -U "${PG_USER}" \
  -d "${PG_DB}" \
  --clean \
  --if-exists \
  --no-owner \
  --no-privileges < "${TMP_DIR}/db.dump"

log_info "Starting all PanoptiCore services..."
compose_cmd "${APP_DIR}" up -d --remove-orphans

wait_for_health "${API_PORT:-8080}" 45
log_info "Restore completed successfully."
