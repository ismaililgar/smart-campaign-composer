#!/usr/bin/env bash
# PreToolUse (Bash): blocks bypassing the git hooks. It also runs for subagents.
# It looks at the whole command, so a git command that only mentions these words as text may be blocked too.
input="$(cat)"
if grep -qE 'git[^;&|]*(commit|merge|cherry-pick|revert)[^;&|]*(--no-verify|[[:space:]]-[a-zA-Z]*n[a-zA-Z]*[[:space:]"])|git.*core\.hooksPath' <<<"$input"; then
  echo 'The TDD hook cannot be bypassed or changed (CLAUDE.md, "TDD"). If a commit was rejected, fix the cause or stop and ask.' >&2
  exit 2
fi
