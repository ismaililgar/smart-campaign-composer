#!/usr/bin/env bash
# Test of tdd-guard.sh. Run it from anywhere.
hook="$(cd "$(dirname "$0")" && pwd)/tdd-guard.sh"
failed=0
check() { # check <block|pass> <command>
  /usr/bin/python3 -I -c 'import json,sys; print(json.dumps({"tool_name": "Bash", "tool_input": {"command": sys.argv[1]}}))' "$2" | "$hook" 2>/dev/null
  case $? in 0) got=pass ;; 2) got=block ;; *) got=broken ;; esac
  if [[ $got == "$1" ]]; then echo "ok   $1: ${2//$'\n'/\\n}"; else echo "FAIL want $1, got $got: ${2//$'\n'/\\n}"; failed=1; fi
}
check block 'git commit --no-verify -m x'
check block 'git commit -n -m x'
check block 'git commit -qnm x'
check block 'git add a && git commit -am x -n'
check block 'cd /tmp; git -C repo merge --no-verify ticket/10'
check block 'git commit "--no-verify" -m x'
check block 'git -c core.hooksPath=/dev/null commit -m x'
check block 'git config core.hooksPath /dev/null'
check block 'git config --unset core.hooksPath'
check block 'git config set core.hookspath x'
check block 'bash -c "git commit --no-verify -m x"'
check block $'bash <<E\ngit commit --no-verify -m x\nE'
check block $'echo a\ngit commit \\\n  --amend'
check block 'x=$(git commit --amend --no-edit)'
check block 'GIT_EDITOR=true git rebase main'
check block 'git reset --hard HEAD~1'
check block 'git merge --squash ticket/10'
check block 'git merge --ff-only ticket/10'
check block 'git pull -r'
check block 'git pull --rebase'
check block 'git push --force-with-lease'
check block 'git push -f origin main'
check block 'git push origin +main'
check pass 'git config core.hooksPath'
check pass 'git config --get core.hooksPath; ls'
check pass 'git config core.hooksPath .githooks'
check pass 'grep -rn "core.hooksPath" .; git status'
check pass $'cat > a.md <<\'E\'\nit is \'open\ngit commit --no-verify\ngit config core.hooksPath x\nE\ngit status'
check pass 'git commit -m "docs: no --amend, no -n, no rebase"'
check pass $'git commit -q -m "test: a\n\nThe -n of sed; git rebase is not used." && git log -n 3'
check pass 'git commit -F note-n.txt'
check pass 'git merge --no-ff ticket/12 -m "ticket 12: x"'
check pass 'git merge --no-ff -n ticket/12 -m x'
check pass 'git push origin main'
check pass 'git log --oneline -n 5 | grep rebase'
check pass 'git reset --soft HEAD'
exit $failed
