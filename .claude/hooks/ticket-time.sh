#!/usr/bin/env bash
# UserPromptSubmit and PostToolUse: counts the working time on a branch ticket/NN
# and reminds Claude once it passes 130% of the estimate in the ticket file, then
# again every 20 minutes (CLAUDE.md, "Time"). It only reminds, it stops nothing.
# A pause counts for at most 15 minutes. Time before the branch exists is not seen.
# The state is in the git directory: seconds worked, last call, last reminder.
event="$(grep -oE '"hook_event_name" *: *"[A-Za-z]+"' | head -n 1 | sed -E 's/.*"([A-Za-z]+)"$/\1/')"
cd "$CLAUDE_PROJECT_DIR" 2>/dev/null || exit 0
branch="$(git symbolic-ref --quiet --short HEAD)"
[[ "$branch" =~ ^ticket/([0-9]{2})$ ]] || exit 0
number="${BASH_REMATCH[1]}"

line="$(cat .scratch/*/issues/"$number"-*.md 2>/dev/null | grep -m 1 '^\*\*Estimate:\*\*')"
# Only what stands before the first comma: "1 h 20 min, 25 min of them the user".
line="${line#*\*\* }"; line="${line%%,*}"; line="${line%%\*\**}"
estimate=0
if [[ "$line" =~ ([0-9]+)(\.([0-9]{1,2}))?\ h ]]; then
  part="${BASH_REMATCH[3]}00"
  estimate=$((BASH_REMATCH[1] * 60 + 10#${part:0:2} * 60 / 100))
fi
[[ "$line" =~ ([0-9]+)\ min ]] && estimate=$((estimate + BASH_REMATCH[1]))
((estimate > 0)) || exit 0

state="$(git rev-parse --git-common-dir)/ticket-time-$number"
now="${TICKET_TIME_NOW:-$(date +%s)}"
worked=0 last=$now reminded=0
[[ -f "$state" ]] && read -r worked last reminded <"$state"
pause=$((now - last))
((pause < 0)) && pause=0
((pause > 900)) && pause=900
worked=$((worked + pause))

remind=0
if ((worked >= estimate * 78 && (reminded == 0 || worked - reminded >= 1200))); then
  remind=1 reminded=$worked
fi
# Tool calls run side by side: each writes a file of its own and moves it.
echo "$worked $now $reminded" >"$state.$$" && mv "$state.$$" "$state"
if ((remind)); then
  printf '{"hookSpecificOutput":{"hookEventName":"%s","additionalContext":"Ticket %s: about %d minutes of work, the estimate is %d (130%% is %d). CLAUDE.md, Time: stop, and give the user what is left with a proposal of what to cut."}}\n' \
    "$event" "$number" $((worked / 60)) "$estimate" $((estimate * 13 / 10))
fi
exit 0
