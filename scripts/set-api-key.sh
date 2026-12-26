#!/usr/bin/env bash
# Writes the Anthropic API key to .env at the root of the repository.
# The key is not shown on screen and does not reach the shell history or the process list.
set -euo pipefail

cd "$(dirname "$0")/.."

if ! git check-ignore -q .env; then
  echo "Error: .env is not covered by .gitignore. The key was not written." >&2
  exit 1
fi

read -rsp "Anthropic API key: " key
echo

if [[ ! "$key" =~ ^sk-ant-[A-Za-z0-9_-]+$ ]]; then
  echo "Error: the key must start with 'sk-ant-' and contain no spaces. The key was not written." >&2
  exit 1
fi

umask 077
[[ -f .env ]] || cp .env.example .env
tmp="$(mktemp .env.XXXXXX)"
trap 'rm -f "$tmp"' EXIT

{ grep -v '^ANTHROPIC_API_KEY=' .env || true; } > "$tmp"
printf 'ANTHROPIC_API_KEY=%s\n' "$key" >> "$tmp"
mv "$tmp" .env
chmod 600 .env

echo "The key was written to .env."
