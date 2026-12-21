#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/common.sh
source "${SCRIPT_DIR}/lib/common.sh"

APP_DIR=""
GIT_REF=""
SKIP_BACKUP="false"
BACKUP_DIR="/var/backups/panopticore"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Update PanoptiCore on a Linux server (pre-update backup -> git update -> compose rebuild & restart).

Options:
  --dir <path>          Installation directory (default: auto-detected or /opt/panopticore)
  --ref <tag|branch>    Target Git tag or branch (default: fast-forward current branch)
  --backup-dir <path>   Backup directory for pre-update backup (default: /var/backups/panopticore)
  --skip-backup         Skip automatic pre-update backup
  -h, --help            Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir)
      APP_DIR="${2:-}"
      shift 2
      ;;
    --ref)
      GIT_REF="${2:-}"
      shift 2
      ;;
    --backup-dir)
      BACKUP_DIR="${2:-}"
      shift 2
      ;;
    --skip-backup)
      SKIP_BACKUP="true"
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

check_prerequisites
APP_DIR="$(resolve_app_dir "${APP_DIR}")"
[[ -d "${APP_DIR}/.git" ]] || die "Not a Git repository: ${APP_DIR}"
load_env_file "${APP_DIR}/deploy/.env"

PREV_COMMIT="$(git -C "${APP_DIR}" rev-parse --short HEAD)"
log_info "Current Git commit: ${PREV_COMMIT}"

if [[ "${SKIP_BACKUP}" != "true" ]]; then
  log_info "Running pre-update backup..."
  "${SCRIPT_DIR}/backup.sh" --dir "${APP_DIR}" --backup-dir "${BACKUP_DIR}"
else
  log_warn "Pre-update backup skipped (--skip-backup)."
fi

log_info "Fetching updates from Git remote..."
git -C "${APP_DIR}" fetch --tags --prune

if [[ -n "${GIT_REF}" ]]; then
  log_info "Checking out target ref: ${GIT_REF}"
  git -C "${APP_DIR}" checkout "${GIT_REF}"
  if git -C "${APP_DIR}" show-ref --verify --quiet "refs/remotes/origin/${GIT_REF}"; then
    git -C "${APP_DIR}" pull --ff-only origin "${GIT_REF}"
  fi
else
  log_info "Fast-forwarding current branch..."
  git -C "${APP_DIR}" pull --ff-only
fi

NEW_COMMIT="$(git -C "${APP_DIR}" rev-parse --short HEAD)"
log_info "Updated Git commit: ${PREV_COMMIT} -> ${NEW_COMMIT}"

log_info "Rebuilding and restarting Docker Compose stack..."
compose_cmd "${APP_DIR}" build
compose_cmd "${APP_DIR}" up -d --remove-orphans

if ! wait_for_health "${API_PORT:-8080}" 45; then
  log_error "Update healthcheck failed!"
  log_error "To rollback:"
  log_error "  1. git -C ${APP_DIR} checkout ${PREV_COMMIT}"
  log_error "  2. ${SCRIPT_DIR}/restore.sh <latest-backup.tar.gz> --dir ${APP_DIR} --restore-env"
  exit 1
fi

log_info "Update completed successfully (${PREV_COMMIT} -> ${NEW_COMMIT})."
