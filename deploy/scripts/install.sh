#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/common.sh
source "${SCRIPT_DIR}/lib/common.sh"

APP_DIR=""
REPO_URL=""
GIT_REF="master"
NON_INTERACTIVE="false"

usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS]

Install PanoptiCore on a Linux server using Docker Compose.

Options:
  --dir <path>          Installation directory (default: /opt/panopticore or current repo)
  --repo <git-url>      Git repository URL to clone if --dir does not exist
  --ref <tag|branch>    Git branch or tag to check out (default: master)
  --non-interactive     Do not prompt; generate strong random secrets automatically
  -h, --help            Show this help message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --dir)
      APP_DIR="${2:-}"
      shift 2
      ;;
    --repo)
      REPO_URL="${2:-}"
      shift 2
      ;;
    --ref)
      GIT_REF="${2:-}"
      shift 2
      ;;
    --non-interactive)
      NON_INTERACTIVE="true"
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

if [[ -z "${APP_DIR}" ]]; then
  if [[ -f "${SCRIPT_DIR}/../../deploy/docker-compose.yml" ]]; then
    APP_DIR="$(cd "${SCRIPT_DIR}/../.." && pwd)"
  else
    APP_DIR="/opt/panopticore"
  fi
fi

if [[ ! -d "${APP_DIR}/.git" ]]; then
  [[ -n "${REPO_URL}" ]] || die "Directory ${APP_DIR} is not a Git repository. Provide --repo <git-url>."
  log_info "Cloning repository into ${APP_DIR} (ref: ${GIT_REF})..."
  mkdir -p "$(dirname "${APP_DIR}")"
  git clone --branch "${GIT_REF}" "${REPO_URL}" "${APP_DIR}"
else
  log_info "Using existing repository at ${APP_DIR}."
  git -C "${APP_DIR}" fetch --tags --prune
  git -C "${APP_DIR}" checkout "${GIT_REF}"
fi

ENV_FILE="${APP_DIR}/deploy/.env"
ENV_EXAMPLE="${APP_DIR}/deploy/.env.example"
[[ -f "${ENV_EXAMPLE}" ]] || die "Missing ${ENV_EXAMPLE}"

set_env_var() {
  local file="$1"
  local key="$2"
  local val="$3"
  local escaped
  escaped="$(printf '%s\n' "${val}" | sed 's/[&/\]/\\&/g')"
  if grep -q "^${key}=" "${file}"; then
    sed -i.bak "s|^${key}=.*|${key}=${escaped}|" "${file}"
    rm -f "${file}.bak"
  else
    printf '%s=%s\n' "${key}" "${val}" >> "${file}"
  fi
}

if [[ ! -f "${ENV_FILE}" ]]; then
  log_info "Creating ${ENV_FILE} from template..."
  umask 077
  cp "${ENV_EXAMPLE}" "${ENV_FILE}"
  chmod 600 "${ENV_FILE}"

  gen_pg_pw="$(openssl rand -hex 24)"
  gen_jwt="$(openssl rand -hex 32)"
  gen_admin_pw="$(openssl rand -hex 16)"

  if [[ "${NON_INTERACTIVE}" != "true" ]]; then
    read -r -p "Admin Email [admin@panopticore.local]: " input_email || true
    read -r -p "Public App Base URL [http://localhost:5173]: " input_base_url || true
    if [[ -n "${input_email:-}" ]]; then
      set_env_var "${ENV_FILE}" "ADMIN_EMAIL" "${input_email}"
    fi
    if [[ -n "${input_base_url:-}" ]]; then
      set_env_var "${ENV_FILE}" "APP_BASE_URL" "${input_base_url}"
    fi
  fi

  set_env_var "${ENV_FILE}" "APP_ENV" "production"
  set_env_var "${ENV_FILE}" "POSTGRES_PASSWORD" "${POSTGRES_PASSWORD:-${gen_pg_pw}}"
  set_env_var "${ENV_FILE}" "JWT_SECRET" "${JWT_SECRET:-${gen_jwt}}"
  set_env_var "${ENV_FILE}" "ADMIN_PASSWORD" "${ADMIN_PASSWORD:-${gen_admin_pw}}"

  log_info "Generated secure secrets in ${ENV_FILE} (chmod 600)."
  if [[ -z "${ADMIN_PASSWORD:-}" ]]; then
    log_info "Initial Admin Password: ${gen_admin_pw} (change it after the first login: avatar menu, "Change password")"
  fi
else
  log_info "Existing ${ENV_FILE} found; preserving configuration."
  chmod 600 "${ENV_FILE}"
fi

load_env_file "${ENV_FILE}"

log_info "Building and starting PanoptiCore Docker Compose stack..."
compose_cmd "${APP_DIR}" build
compose_cmd "${APP_DIR}" up -d --remove-orphans

wait_for_health "${API_PORT:-8080}" 45

log_info "Installation complete."
log_info "Add more users in the web UI under Admin > Users."
log_info "Frontend: http://127.0.0.1:${FRONTEND_PORT:-5173}"
log_info "Backend:  http://127.0.0.1:${API_PORT:-8080}"
