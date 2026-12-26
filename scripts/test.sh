#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
coverage_file="${COVERAGE_FILE:-${TMPDIR:-/tmp}/insitu-core-coverage.out}"

cd "$repo_root"
GOWORK=off go test -coverprofile="$coverage_file" ./...
