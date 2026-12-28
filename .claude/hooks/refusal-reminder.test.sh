#!/usr/bin/env bash
# Test of refusal-reminder.sh. Run it from anywhere.
hook="$(cd "$(dirname "$0")" && pwd)/refusal-reminder.sh"
failed=0
check() { # check <yes|no> <output of the command>
  out="$(printf '{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_response":{"stdout":"%s"}}' "$2" | "$hook")"
  got=no; [[ "$out" == *'"hookEventName":"PostToolUse"'*'outcome 2'* ]] && got=yes
  if [[ $got == "$1" ]]; then echo "ok   $1: $2"; else echo "FAIL want $1: $2"; failed=1; fi
}
# The line that was read as harmless on 2026-12-28.
check yes 'email arrived 1060 max/s 96, judged max/s 115, 15.2/s; provider: over_limit 60, accepted 1000'
check yes 'stall_test.go:117: the provider judged 115 in a second and refused 30 (<nil>)'
check yes 'the provider judged 102 and 101 in a second and refused 13 and 2'
check no 'arrivals 600 keys 600 stored 600 refused 0'
check no 'provider: over_limit 0, accepted 1000'
check no 'the provider judged 97 in a second and refused 0'
check no 'of 86 clear briefs it recognized 2 and refused 84'
check no 'judged 90\nwordings: refused 5'
exit $failed
