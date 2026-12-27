#!/usr/bin/env bash
# PreToolUse (Bash): blocks bypassing the git hooks and rewriting history. It also runs for subagents.
# It looks at the whole command, so a git command that only mentions these words as text may be blocked too.
input="$(cat)"
if grep -qE 'git[^;&|]*(commit|merge|cherry-pick|revert)[^;&|]*(--no-verify|[[:space:]]-[a-zA-Z]*n[a-zA-Z]*[[:space:]"])|git.*core\.hooksPath' <<<"$input"; then
  echo 'The TDD hook cannot be bypassed or changed (CLAUDE.md, "TDD"). If a commit was rejected, fix the cause or stop and ask.' >&2
  exit 2
fi
if grep -qE 'git[^;&|]*[[:space:]](rebase[[:space:]"]|reset[^;&|]*--hard|pull[^;&|]*([[:space:]]-r[[:space:]"]|--rebase|--ff|--squash)|commit[^;&|]*--amend|merge[^;&|]*--(squash|ff)|push[^;&|]*([[:space:]]-f[[:space:]"]|--force))' <<<"$input"; then
  echo 'History is not rewritten, and a ticket enters main only by a merge commit (CLAUDE.md, "Commits"). Fix a mistake with a new commit.' >&2
  exit 2
fi
