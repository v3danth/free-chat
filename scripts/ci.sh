#!/usr/bin/env bash
#
# The checks a change must pass, in one place: GitHub Actions
# (.github/workflows/ci.yml) and `make ci` both run this, so a green run
# here means a green run there.
#
# Usage: scripts/ci.sh [go|web|e2e|all|quick]
#   go     gofmt, go vet, golangci-lint, go test
#   web    ESLint on web/ and tools/, the JavaScript unit tests
#   e2e    the browser suite against a server built from this checkout
#   quick  go + web (what the pre-push hook runs)
#   all    everything (the default)

set -euo pipefail

cd "$(dirname "$0")/.."

step() {
  printf '\n\033[0;33m== %s\033[0m\n' "$*"
}

fail() {
  printf '\033[0;31m%s\033[0m\n' "$*" >&2
  exit 1
}

check_go() {
  step "gofmt"
  local unformatted
  unformatted="$(gofmt -l $(git ls-files -co --exclude-standard '*.go'))"
  [[ -z "${unformatted}" ]] || fail "Not gofmt-formatted:"$'\n'"${unformatted}"
  step "go vet"
  go vet ./...
  step "golangci-lint"
  command -v golangci-lint >/dev/null || fail "golangci-lint is not installed (brew install golangci-lint)"
  golangci-lint run ./...
  step "go test"
  go test ./...
}

check_web() {
  step "ESLint"
  [[ -d tools/lint/node_modules ]] || npm ci --prefix tools/lint --silent
  npm --prefix tools/lint run --silent web
  npm --prefix tools/lint run --silent tools
  step "JavaScript unit tests"
  node --test tools/e2e/unit/
}

check_e2e() {
  step "browser suite"
  [[ -d tools/e2e/node_modules ]] || npm ci --prefix tools/e2e --silent
  [[ -d data/mediapipe ]] || make mediapipe
  # No .env needed: a fresh secret, and the suite's server makes its own
  # admin and database. A local .env, when there is one, still applies.
  JWT_SECRET="${JWT_SECRET:-$(openssl rand -hex 32)}" node tools/e2e/run.mjs ${E2E_ARGS[@]+"${E2E_ARGS[@]}"}
}

main() {
  E2E_ARGS=()
  [[ -n "${CI_E2E_LOG:-}" ]] && E2E_ARGS+=(--log "${CI_E2E_LOG}")
  [[ -n "${CI_E2E_OUT:-}" ]] && E2E_ARGS+=(--out "${CI_E2E_OUT}")
  local started=${SECONDS}
  case "${1:-all}" in
    go) check_go ;;
    web) check_web ;;
    e2e) check_e2e ;;
    quick) check_go; check_web ;;
    all) check_go; check_web; check_e2e ;;
    *) fail "unknown stage $1 (go, web, e2e, quick, all)" ;;
  esac
  printf '\n\033[0;32mAll checks passed in %ss.\033[0m\n' "$((SECONDS - started))"
}

main "$@"
