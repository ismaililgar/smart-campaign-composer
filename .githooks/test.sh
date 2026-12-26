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
exit $failed
