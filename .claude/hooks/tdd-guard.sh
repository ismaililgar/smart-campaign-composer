#!/usr/bin/env bash
# PreToolUse (Bash): blocks bypassing the git hooks and rewriting history. It also runs for subagents.
# It looks at git where a command starts; the same words in a text, a search or a heredoc pass.
# It guards against carelessness, not intent: git inside a script file or a variable is not seen.
# Its test: tdd-guard.test.sh.
command="$(perl -MJSON::PP -0777 -ne '
  $_ = decode_json($_)->{tool_input}{command} // "";
  s/\\\n/ /g;
  s/^([^\n]*)(?<!sh )<<-?\s*(["\x27]?)(\w+)\2([^\n]*)\n.*?^\s*\3\s*$/$1$4/msg;  # a heredoc, unless a shell reads it
  s/\b(?:ba|z)?sh\s+-\w*c\s+(["\x27])(.*?)\1/;$2;/sg;                          # bash -c "..." is a command
  s/"([^\s"\\]*)"|\x27([^\s\x27]*)\x27/$1$2/g;                                 # one quoted word is that word
  s/"(?:[^"\\]|\\.)*"|\x27[^\x27]*\x27/TEXT/sg;
  binmode STDOUT, ":utf8"; print')"
git='(^|[;&|(`]|[[:space:]](do|then|else|xargs|env))[[:space:]]*([A-Za-z_]+=[^[:space:]]*[[:space:]]+)*git([[:space:]]+-C[[:space:]]+[^[:space:]]+)*[[:space:]]+'
rest='([^;&|]*[[:space:]])?' end='([[:space:]=;&|)]|$)'
used() { grep -qiE "$git($1)" <<<"$command"; }

if used "(commit|merge|cherry-pick|revert|pull|am)[[:space:]]$rest--no-verify$end|commit[[:space:]]$rest-[a-z]*n[a-z]*$end" ||
  used "$rest(-c[[:space:]]*|--config-env[= ])core\.hooksPath|config[[:space:]]$rest(--unset(-all)?|unset)[[:space:]]+core\.hooksPath" ||
  grep -iE "${git}config[[:space:]]${rest}core\.hooksPath[[:space:]]+[^[:space:];&|)<>0-9]" <<<"$command" | grep -qviE 'core\.hooksPath[[:space:]]+\.githooks([[:space:];&|)]|$)'; then
  echo 'The TDD hook cannot be bypassed or changed (CLAUDE.md, "TDD"). If a commit was rejected, fix the cause or stop and ask.' >&2
  exit 2
fi
if used "rebase$end|reset[[:space:]]$rest--hard|commit[[:space:]]$rest--amend|merge[[:space:]]$rest--(squash|ff)|pull[[:space:]]$rest(-r$end|--rebase|--ff|--squash)|push[[:space:]]$rest(-f$end|--force|\+)"; then
  echo 'History is not rewritten, and a ticket enters main only by a merge commit (CLAUDE.md, "Commits"). Fix a mistake with a new commit.' >&2
  exit 2
fi
exit 0
