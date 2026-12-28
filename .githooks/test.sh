#!/usr/bin/env bash
# Tests of the commit-msg hook. They use a temporary repository and do not touch this one.
set -uo pipefail
hooks="$(cd "$(dirname "$0")" && pwd)"
repo="$(mktemp -d)"
trap 'rm -rf "$repo"' EXIT
cd "$repo" || exit 1
git init -q
git config user.name test
git config user.email test@example.com
git config commit.gpgsign false
git config core.hooksPath "$hooks"
git symbolic-ref HEAD refs/heads/main
failed=0

put() { mkdir -p "$(dirname "$1")"; printf '%s\n' "${@:2}" > "$1"; git add -A; }
# expect ok|no <name> <commit message>: tries to commit the staged change.
expect() {
  local got=no
  git commit -q -m "$3" >out.log 2>&1 && got=ok
  if [[ $got == "$1" ]]; then echo "ok   $2"; else echo "FAIL $2 (want $1, got $got)"; cat out.log; failed=1; fi
  if [[ $got == no ]]; then git reset -q --hard; git clean -fdq; fi
}
echo out.log > .git/info/exclude

put README.md a;                       expect ok "a docs commit is free" "docs: a"
put internal/a/a.go x;                 expect no "code cannot enter main directly" "chore: a stub"
put internal/a/a_test.go x;            expect no "a test cannot enter main directly" "test: a"
git switch -q -c ticket/01
put internal/a/a.go x;                 expect no "a feat that names no test commit is rejected" "feat: a"
put internal/a/a.go x;                 expect ok "a stub without behavior enters as chore" "chore: a stub"
put internal/a/a_test.go one two;      expect no "a test file cannot enter with feat" "feat: a"
put internal/a/a_test.go one two;      expect ok "a new test enters with a test commit" "test: a"
red=$(git rev-parse --short HEAD)
put internal/a/a.go y; put internal/a/a_test.go one two three
                                       expect no "tests and production code cannot share a commit" "test: a"
put internal/a/a.go y;                 expect no "Red-Test cannot name a commit that does not exist" "feat: a

Red-Test: 0000000"
put internal/a/a.go y;                 expect no "Red-Test cannot name a commit that is not a test" "fix: a

Red-Test: $(git rev-parse --short HEAD~1)"
put internal/a/a.go y;                 expect ok "a feat with Red-Test enters" "feat: a

Red-Test: $red"
put internal/a/a_test.go one two three; expect ok "a test can be added to" "test: more"
put internal/a/a_test.go one 2 three;  expect no "an expectation cannot change without a reason" "test: change"
put internal/a/a_test.go one 2 three;  expect no "an empty reason is not accepted" "test: change

Test-Change-Approved: "
put internal/a/a_test.go one 2 three;  expect ok "an expectation changes with the approval line" "test: change

Test-Change-Approved: the requirement changed"
git rm -q internal/a/a_test.go;        expect no "a test cannot be deleted without a reason" "test: remove"
git mv internal/a/a_test.go internal/a/b_test.go; expect no "a test cannot be moved without a reason" "test: move"
put web/src/V.test.ts a; put web/src/V.vue a; expect no "a Vue test and its component cannot share a commit" "test: v"
put web/src/V.vue a;                   expect no "an unknown commit type cannot touch production code" "update v"
put internal/db/migrations/002.sql a;  expect no "a migration is production code too" "feat: m"
put internal/a/a.go z;                 expect ok "a refactor enters without touching tests" "refactor: a"
put internal/b/b.go stub; put internal/b/b_test.go one
                                       expect no "a stub in a test commit must be named" "test: b"
put internal/b/b.go stub;              expect no "a stub needs its test in the same commit" "test: b

Stub: b"
put internal/b/b.go stub; put internal/b/b_test.go one
                                       expect ok "a named stub enters with its test" "test: b

Stub: b"
put internal/b/b.go x; put internal/b/b_test.go one two
                                       expect no "a Stub line does not open feat to tests" "feat: b

Red-Test: $red
Stub: b"

# merge ok|no <name> <message>: merges the ticket branch into main.
merge() {
  local got=no
  git merge -q --no-ff -m "$3" ticket/01 >out.log 2>&1 && got=ok
  if [[ $got == "$1" ]]; then echo "ok   $2"; else echo "FAIL $2 (want $1, got $got)"; cat out.log; failed=1; fi
  if [[ $got == no ]]; then git merge --abort 2>/dev/null; fi
}
git switch -q main
put NOTES.md a;                        expect ok "a docs commit can go to main" "docs: notes"
merge no "a merge needs the subject of a ticket" "Merge branch 'ticket/01'"
git merge -q --no-ff --no-commit ticket/01 >/dev/null 2>&1; put internal/a/a.go smuggled
                                       expect no "a merge cannot contain changes of its own" "ticket 01: a works"

# ticket <line>...: writes the ticket file on the ticket branch.
ticket() {
  git switch -q ticket/01
  put .scratch/f/issues/01-a.md "$@"
  git commit -q -m "docs: ticket" || { echo "FAIL the ticket file was not committed"; failed=1; }
  git switch -q main
}
report=('## Test report' '**Not covered**' '| Case | Tried, and what came out | Why |' '|---|---|---|')
covered=('**Covered**' '| Row | Test |' '|---|---|' '| 1 | a |')
head='| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |'
line='|---|---|---|---|---|---|---|---|---|---|'
rest='TestA | tried: 3 of 3 | none: it has no clock | TestA | TestA | TestA | TestA | TestA |'
works="ticket 01: a works"
merge no "a ticket without a file cannot enter main" "$works"
ticket '# 01'
merge no "a ticket without a test report cannot enter" "$works"
ticket '## Test report' '**Not covered**' '| Case | Why |' '|---|---|' '| x | hard to test |' "${covered[@]}"
merge no "a table of what is not covered needs the column Tried" "$works"
ticket "${report[@]}" '| x |  | hard to test |' "${covered[@]}"
merge no "a case that was not tried cannot enter" "$works"
ticket "${report[@]}" '| x | UNTRIED: possible hole | no time |' "${covered[@]}"
merge no "an untried case cannot enter, whatever its cell says" "$works"
ticket "${report[@]}" '| x | 200 sent, 117 stored | y |' "${covered[@]}"
git switch -q ticket/01
put internal/c/c_test.go 'func TestA(t *testing.T) {'; git commit -q -m "test: c"
put internal/c/c.go 'mux.HandleFunc("POST /c", c)' 'UPDATE things SET a = 1'
git commit -q -m "feat: c" -m "Red-Test: $(git rev-parse --short HEAD)" || failed=1
git switch -q main
merge no "a new endpoint needs a matrix" "$works"
good=("${report[@]}" '| x | 200 sent, 117 stored | y |' "${covered[@]}" '## Matrix' "$head" "$line")
ticket "${good[@]}" "| \`POST /c\` | TestA | $rest"
merge no "a statement that writes needs a row of the matrix" "$works"
ticket "${good[@]}" "| \`POST /c\`, \`UPDATE things\` |  | $rest"
merge no "a cell of the matrix cannot be empty" "$works"
ticket "${good[@]}" "| \`POST /c\`, \`UPDATE things\` | rare | $rest"
merge no "a cell of the matrix needs a test, a trial with a number or a reason" "$works"
ticket "${good[@]}" "| \`POST /c\`, \`UPDATE things\` | TestB | $rest"
merge no "the matrix cannot name a test that does not exist" "$works"
ticket "${good[@]}" "| \`POST /c\`, \`UPDATE things\` | TestA | $rest"
merge ok "a ticket branch enters main by a merge, also when main moved on" "ticket 01: a works"

# guard 0|2 <command>: what the guard answers Claude Code, 2 blocks.
guard() {
  local got=0 text="${2//\"/\\\"}"
  printf '{"tool_input":{"command":"%s"}}' "$text" | "$hooks/../.claude/hooks/tdd-guard.sh" 2>/dev/null || got=$?
  if [[ $got == "$1" ]]; then echo "ok   guard $1: $2"; else echo "FAIL guard: $2 (want $1, got $got)"; failed=1; fi
}
guard 2 'git commit --no-verify -m x'
guard 2 'git commit -n -m x'
guard 2 'git config core.hooksPath x'
guard 2 'git commit --amend'
guard 2 'git rebase main'
guard 2 'git reset --hard HEAD~1'
guard 2 'git -C web/.. reset --hard'
guard 2 'git pull --rebase'
guard 2 'git pull -r origin main'
guard 2 'git pull --ff-only'
guard 2 'git merge --squash ticket/04'
guard 2 'git merge --ff-only ticket/04'
guard 2 'git push --force'
guard 2 'git push --force-with-lease origin main'
guard 2 'git push -f origin main'
guard 0 'git merge --no-ff ticket/04 -m "ticket 04: x"'
guard 0 'git merge --abort'
guard 0 'git commit -m "docs: x"'
guard 0 'git reset internal/a.go'
guard 0 'git pull'
guard 0 'git push origin main'
guard 0 'git switch -c ticket/04'
guard 0 'git log --first-parent --oneline main'
exit $failed
