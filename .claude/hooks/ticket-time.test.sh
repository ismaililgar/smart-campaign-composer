#!/usr/bin/env bash
# Tests of ticket-time.sh, in a temporary repository and with a clock of their own.
set -uo pipefail
hook="$(cd "$(dirname "$0")" && pwd)/ticket-time.sh"
repo="$(mktemp -d)"
trap 'rm -rf "$repo"' EXIT
cd "$repo" || exit 1
git init -q && git symbolic-ref HEAD refs/heads/ticket/07
mkdir -p .scratch/a/issues
failed=0
estimate() { printf '**Estimate:** %s **Actual:** -\n' "$1" >.scratch/a/issues/07-a.md; rm -f .git/ticket-time-*; }
# at <minute> yes|no <name>: a tool call at that minute, and whether it reminds.
at() {
  local out got=no
  out="$(echo '{"hook_event_name":"PostToolUse","tool_name":"Bash"}' | CLAUDE_PROJECT_DIR="$repo" TICKET_TIME_NOW=$((1000000 + $1 * 60)) "$hook")"
  [[ -n "$out" ]] && got=yes
  [[ $got == no ]] || python3 -c 'import json,sys; assert json.loads(sys.argv[1])["hookSpecificOutput"]["hookEventName"] == "PostToolUse"' "$out" || got=broken
  if [[ $got == "$2" ]]; then echo "ok   $3"; else echo "FAIL $3 (want $2, got $got)"; failed=1; fi
}
estimate "40 min, 10 of them the user."
at 0 no "the first call"; for m in 13 26 39; do at $m no "minute $m of 40"; done
at 51 no "minute 51, 1 before 130%"; at 52 yes "minute 52 is 130%"; at 53 no "not at every call"
at 67 no "15 minutes later"; at 72 yes "again after 20 minutes"
estimate "40 min."
at 0 no "a new ticket"; at 600 no "a night counts 15 minutes"; at 1200 no "a second one"; at 1210 no "40 minutes of work"
at 1222 yes "52 minutes of work"
estimate "1 h 20 min, 25 min of them the user."
at 0 no "hours: the first call"; for m in 15 30 45 60 75 90 103; do at $m no "minute $m of 80"; done
at 104 yes "minute 104 is 130% of 80"
estimate "1.25 h."
at 0 no "decimal hours: the first call"; for m in 15 30 45 60 75 90 97; do at $m no "minute $m of 75"; done
at 98 yes "minute 98 is past 130% of 75"
estimate "to be made."
at 0 no "no estimate"; at 14 no "still none"
git symbolic-ref HEAD refs/heads/main; estimate "1 min."
at 0 no "not a ticket branch"; at 14 no "still not"
exit $failed
