#!/usr/bin/env bash
# Shared helper functions for PanoptiCore Linux server operations scripts.

QUIET="${QUIET:-false}"

log_info() {
  if [[ "${QUIET}" != "true" ]]; then
    printf '[%s] [INFO] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
  fi
}

log_warn() {
  printf '[%s] [WARN] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2
}

log_error() {
  printf '[%s] [ERROR] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2
}

die() {
  log_error "$*"
  exit 1
}

require_cmd() {
  local cmd="$1"
  command -v "${cmd}" >/dev/null 2>&1 || die "Required command not found: ${cmd}"
}

check_prerequisites() {
  require_cmd git
  require_cmd docker
  require_cmd openssl
  require_cmd curl
  require_cmd sha256sum
  docker compose version >/dev/null 2>&1 || die "Docker Compose v2 ('docker compose') is required."
}

resolve_app_dir() {
  local explicit_dir="${1:-}"
  if [[ -n "${explicit_dir}" ]]; then
    printf '%s\n' "${explicit_dir}"
    return
  fi
  local script_dir
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  if [[ -f "${script_dir}/../../../deploy/docker-compose.yml" ]]; then
    (cd "${script_dir}/../../.." && pwd)
    return
  fi
  printf '/opt/panopticore\n'
}

compose_cmd() {
  local app_dir="$1"
  shift
  docker compose \
    --env-file "${app_dir}/deploy/.env" \
    -f "${app_dir}/deploy/docker-compose.yml" \
    "$@"
}

load_env_file() {
  local env_file="$1"
  [[ -f "${env_file}" ]] || die "Environment file not found: ${env_file}"
  set -a
  # shellcheck disable=SC1090
  source "${env_file}"
  set +a
}

wait_for_health() {
  local api_port="${1:-8080}"
  local max_attempts="${2:-30}"
  local attempt=1
  local health_url="http://127.0.0.1:${api_port}/api/v1/health"
  local ready_url="http://127.0.0.1:${api_port}/ready"

  log_info "Waiting for PanoptiCore backend health (${health_url})..."
  while (( attempt <= max_attempts )); do
    if curl -fsS "${health_url}" >/dev/null 2>&1 && curl -fsS "${ready_url}" >/dev/null 2>&1; then
      log_info "PanoptiCore backend is healthy and ready."
      return 0
    fi
    sleep 2
    ((attempt++))
  done
  die "PanoptiCore backend did not become healthy within $((max_attempts * 2))s."
}
