#!/usr/bin/env bash
# PostToolUse and PostToolUseFailure (Bash): an output that shows the provider
# refusing messages of ours gets a reminder. The refusal is not the protection:
# without it those messages would have been accepted (CLAUDE.md, "A refusal by
# the other side is our failure"). It only reminds. It sees what a command of
# Claude prints, not what a test keeps quiet or what is read with another tool.
input="$(cat)"
# The input is JSON: a line of the output ends at the next backslash.
grep -qE 'over_limit:? +[1-9]|judged[^\]{0,60}refused [1-9]' <<<"$input" || exit 0
event="$(grep -oE '"hook_event_name" *: *"[A-Za-z]+"' <<<"$input" | head -n 1 | sed -E 's/.*"([A-Za-z]+)"$/\1/')"
printf '{"hookSpecificOutput":{"hookEventName":"%s","additionalContext":"The provider refused messages of ours for the limit. That is a hole in outcome 2 (Too fast), not its protection: say so as a hole, with the number, and fix it. Do not offer to leave it. Intended refusals of a test of the provider itself are the only exception."}}\n' \
  "${event:-PostToolUse}"
