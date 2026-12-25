#!/usr/bin/env bash

set -euo pipefail

export GNUPGHOME="$HOME/.gnupg-container"

# Git invokes this script with GPG arguments; without arguments it performs setup.
if (( $# > 0 )); then
  exec gpg --homedir "$GNUPGHOME" "$@"
fi

if [[ -z "${GPG_KEY_ID:-}" || -z "${GPG_PRIVATE_KEY:-}" ]]; then
  if [[ -n "${GPG_KEY_ID:-}" || -n "${GPG_PRIVATE_KEY:-}" ]]; then
    echo "GPG: Both GPG_KEY_ID and GPG_PRIVATE_KEY are required; skipping signing setup" >&2
  fi
  exit 0
fi

mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME"

if [[ -n "${GPG_PASSPHRASE:-}" ]]; then
  printf '%s\n' "$GPG_PRIVATE_KEY" |
    gpg --batch --pinentry-mode loopback --passphrase-fd 3 --import 3<<<"$GPG_PASSPHRASE"
else
  printf '%s\n' "$GPG_PRIVATE_KEY" | gpg --batch --import
fi

gpg --batch --list-secret-keys "$GPG_KEY_ID" >/dev/null

printf 'default-cache-ttl:0:7200\nmax-cache-ttl:0:7200\n' |
  gpgconf --change-options gpg-agent
gpgconf --reload gpg-agent

if [[ -n "${GPG_PASSPHRASE:-}" ]]; then
  printf '%s\n' "$GPG_PASSPHRASE" |
    gpg --batch --yes --pinentry-mode loopback --passphrase-fd 0 \
      --local-user "$GPG_KEY_ID" --detach-sign --output /dev/null /dev/null
fi

git config --local user.signingkey "$GPG_KEY_ID"
git config --local commit.gpgSign true
git config --local gpg.program "$(git rev-parse --show-toplevel)/.devcontainer/gpg-container.sh"
