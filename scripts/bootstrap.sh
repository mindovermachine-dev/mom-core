#!/usr/bin/env bash
set -euo pipefail

if ! command -v gh >/dev/null 2>&1; then
  echo "GitHub CLI is required to bootstrap this repository." >&2
  exit 1
fi

if ! gh insitu --help >/dev/null 2>&1; then
  gh extension install devx-cafe/gh-insitu --pin 0.10.0
fi

gh insitu run prep-runner
