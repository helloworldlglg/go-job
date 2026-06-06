#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FRONTEND_DIR="${ROOT_DIR}/frontend"
BACKEND_DIR="${ROOT_DIR}/backend"
BACKEND_PORT="${GO_JOB_E2E_BACKEND_PORT:-28080}"
FRONTEND_PORT="${GO_JOB_E2E_FRONTEND_PORT:-25173}"
BACKEND_URL="http://127.0.0.1:${BACKEND_PORT}"
FRONTEND_URL="http://127.0.0.1:${FRONTEND_PORT}"

BACKEND_LOG="$(mktemp)"
FRONTEND_LOG="$(mktemp)"
BACKEND_PID=""
FRONTEND_PID=""

cleanup() {
  if [[ -n "${FRONTEND_PID}" ]]; then
    kill "${FRONTEND_PID}" 2>/dev/null || true
    wait "${FRONTEND_PID}" 2>/dev/null || true
  fi
  if [[ -n "${BACKEND_PID}" ]]; then
    kill "${BACKEND_PID}" 2>/dev/null || true
    wait "${BACKEND_PID}" 2>/dev/null || true
  fi
  rm -f "${BACKEND_LOG}" "${FRONTEND_LOG}"
}
trap cleanup EXIT

wait_for_url() {
  local url="$1"
  local log_file="$2"
  for _ in $(seq 1 120); do
    if curl -fsS "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "Timed out waiting for ${url}" >&2
  echo "---- service log ----" >&2
  tail -100 "${log_file}" >&2 || true
  return 1
}

(
  cd "${BACKEND_DIR}"
  GO_JOB_HTTP_ADDR="127.0.0.1:${BACKEND_PORT}" \
    GO_JOB_DATABASE_DSN="file:go-job-e2e?mode=memory&cache=shared" \
    GO_JOB_JWT_SECRET="e2e-secret" \
    GO_JOB_EXECUTOR_TOKEN="e2e-token" \
    go run ./cmd/admin
) >"${BACKEND_LOG}" 2>&1 &
BACKEND_PID="$!"
wait_for_url "${BACKEND_URL}/readyz" "${BACKEND_LOG}"

(
  cd "${FRONTEND_DIR}"
  VITE_API_PROXY_TARGET="${BACKEND_URL}" npx vite --host 127.0.0.1 --port "${FRONTEND_PORT}"
) >"${FRONTEND_LOG}" 2>&1 &
FRONTEND_PID="$!"
wait_for_url "${FRONTEND_URL}" "${FRONTEND_LOG}"

cd "${FRONTEND_DIR}"
PLAYWRIGHT_BASE_URL="${FRONTEND_URL}" npx playwright test
