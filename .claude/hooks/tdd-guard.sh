#!/usr/bin/env bash
# PreToolUse (Bash): git hook'larının atlanmasını engeller. Alt agent'larda da çalışır.
# Komutun tamamına bakar; bu ifadeleri yalnızca metin olarak içeren bir git komutu da engellenebilir.
input="$(cat)"
if grep -qE 'git[^;&|]*(commit|merge|cherry-pick|revert)[^;&|]*(--no-verify|[[:space:]]-[a-zA-Z]*n[a-zA-Z]*[[:space:]"])|git.*core\.hooksPath' <<<"$input"; then
  echo 'TDD hook'"'"'u atlanamaz veya değiştirilemez (CLAUDE.md, "TDD"). Commit reddedildiyse nedenini gider ya da durup sor.' >&2
  exit 2
fi
