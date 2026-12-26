#!/usr/bin/env bash
# Anthropic API key'ini repo kökündeki .env dosyasına yazar.
# Key ekranda görünmez, komut geçmişine ve süreç listesine düşmez.
set -euo pipefail

cd "$(dirname "$0")/.."

if ! git check-ignore -q .env; then
  echo "Hata: .env, .gitignore kapsamında değil. Key yazılmadı." >&2
  exit 1
fi

read -rsp "Anthropic API key: " key
echo

if [[ ! "$key" =~ ^sk-ant-[A-Za-z0-9_-]+$ ]]; then
  echo "Hata: key 'sk-ant-' ile başlamalı ve boşluk içermemeli. Key yazılmadı." >&2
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

echo "Key .env dosyasına yazıldı."
