#!/usr/bin/env bash
# commit-msg hook'unun testleri. Geçici bir repo kullanır; bu repoya dokunmaz.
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
# expect ok|no <ad> <commit mesajı>: staged değişikliği commit'lemeyi dener.
expect() {
  local got=no
  git commit -q -m "$3" >out.log 2>&1 && got=ok
  if [[ $got == "$1" ]]; then echo "ok   $2"; else echo "FAIL $2 (beklenen $1, sonuç $got)"; cat out.log; failed=1; fi
  if [[ $got == no ]]; then git reset -q --hard; git clean -fdq; fi
}
echo out.log > .git/info/exclude

put README.md a;                       expect ok "doküman commit'i serbest" "docs: a"
put internal/a/a.go x;                 expect no "test commit'i göstermeyen feat reddedilir" "feat: a"
put internal/a/a.go x;                 expect ok "davranışsız iskelet chore ile girer" "chore: a stub"
put internal/a/a_test.go one two;      expect no "test dosyası feat ile giremez" "feat: a"
put internal/a/a_test.go one two;      expect ok "yeni test, test commit'iyle girer" "test: a"
red=$(git rev-parse --short HEAD)
put internal/a/a.go y; put internal/a/a_test.go one two three
                                       expect no "test ve üretim kodu aynı commit'te olamaz" "test: a"
put internal/a/a.go y;                 expect no "Red-Test olmayan bir commit'i gösteremez" "feat: a

Red-Test: 0000000"
put internal/a/a.go y;                 expect no "Red-Test, test olmayan commit'i gösteremez" "fix: a

Red-Test: $(git rev-parse --short HEAD~1)"
put internal/a/a.go y;                 expect ok "Red-Test ile feat girer" "feat: a

Red-Test: $red"
put internal/a/a_test.go one two three; expect ok "teste ekleme yapılabilir" "test: more"
put internal/a/a_test.go one 2 three;  expect no "beklenti gerekçesiz değiştirilemez" "test: change"
put internal/a/a_test.go one 2 three;  expect no "boş gerekçe kabul edilmez" "test: change

Test-Change-Approved: "
put internal/a/a_test.go one 2 three;  expect ok "onay satırıyla beklenti değişir" "test: change

Test-Change-Approved: gereksinim değişti"
git rm -q internal/a/a_test.go;        expect no "test gerekçesiz silinemez" "test: remove"
git mv internal/a/a_test.go internal/a/b_test.go; expect no "test gerekçesiz taşınamaz" "test: move"
put web/src/V.test.ts a; put web/src/V.vue a; expect no "Vue testi ve bileşeni aynı commit'te olamaz" "test: v"
put web/src/V.vue a;                   expect no "bilinmeyen commit türü üretim koduna dokunamaz" "update v"
put internal/db/migrations/002.sql a;  expect no "migration da üretim kodudur" "feat: m"
put internal/a/a.go z;                 expect ok "refactor teste dokunmadan girer" "refactor: a"
exit $failed
