# How to read the commits

896 commits up to `e075163` (2027-01-01): 879 ordinary ones and 17 merges. Nobody has to read them one by one. There is one line per ticket, and each ticket can be opened on its own. Times are Turkish time.

| Kind | Number | What it is |
|---|---|---|
| `test:` | 378 | Tests, committed before the code they are for, and tests that pin what already works |
| `docs:` | 197 | Decisions, tickets, README; one of them, `1d92bdc`, was made by the user on GitHub and has no prefix |
| `feat:` / `fix:` | 149 / 71 | Code that makes a failing test pass |
| `chore:` / `build:` / `refactor:` | 55 / 19 / 10 | No change of behavior |

## With 10 minutes

1. The table of merges below, or `git log --first-parent --merges --reverse --format='%h %ad %s' --date=short`.
2. The worked example below.
3. The changed expectations: `git log --reverse --grep='^Test-Change-Approved:' --format='%h %s%n    %(trailers:key=Test-Change-Approved,valueonly,separator=%x20)'`. This is where a test could have been fitted to the code, so it is the best place to look for mistakes.

## The shape

- **A branch per ticket.** It enters `main` with `--no-ff`; the subject says what works since then. The tickets are in `.scratch/campaign-composer/issues/`, with their scope and test report.
- **Two commits per behavior.** First `test:`, which fails; then `feat:` or `fix:` with the line `Red-Test: <hash of the test>`. 214 commits have that line.
- **`Stub: <what>`** (45 commits): the test commit contains an empty function or type, so that the test fails on an assertion and not on compiling.
- **`Test-Change-Approved: <reason>`** (57 commits): an existing line of a test was changed or deleted, and why.
- **`Co-Authored-By`** names the model: Opus 5.6 for the main sessions, Sonnet 5.6 for most subagents. All commits have the user as author.

[.githooks/commit-msg](../.githooks/commit-msg) refuses a commit that breaks this order, and code or tests directly on `main`. [.githooks/ticket-check](../.githooks/ticket-check) refuses the merge of a ticket whose test report leaves something untried. [.claude/hooks/tdd-guard.sh](../.claude/hooks/tdd-guard.sh) keeps Claude from bypassing them and from rebase, amend and force push.

**What they cannot prove:** that a test really failed, that the user really approved, or that what a ticket says was tried is true. For the first, run a red test (below). For the second, see [ai-sessions/README.md](../ai-sessions/README.md).

## The merges

| Merge | Entered | Ticket | What works since then | Commits |
|---|---|---|---|---|
| `fc001a1` | 12-28 00:24 | 03 | A clear brief becomes a segment; a repeated one stays one campaign | 27, and 45 before the branch |
| `7afe7b0` | 12-28 09:16 | 05 | A campaign gets its texts; one approval queues each message once | 65 |
| `9f9bb9b` | 12-28 16:22 | 09 | The mock provider: each message once, at most 100 a second for each channel | 64 |
| `f231f35` | 12-28 17:14 | 09 | The tests take half the time | 4 |
| `6b3b45a` | 12-28 17:58 | 23 | A number that only a word such as "altı" gives is warned about | 15 |
| `6cedd48` | 12-29 01:00 | 10 | Two workers send within the limit, also when the network stands still | 48 |
| `a035517` | 12-29 09:29 | 12 | Retries, stopping a campaign, the chaos test | 30 |
| `00555ca` | 12-29 12:30 | 04 | Unclear briefs are asked about; keys and card numbers are masked | 54 |
| `7afd1bb` | 12-29 14:34 | 07 | Texts are shown while they are written, edited and previewed | 28 |
| `61c028e` | 12-29 16:19 | 13, 19 | The live page of a sending, `/metrics`, the browser test | 25 |
| `e32da1e` | 12-29 21:57 | 06 | The real Claude, and the eval with 25 briefs | 90 |
| `8106acb` | 12-30 15:23 | 24 | A cancelled message is not delivered late; late requests count for the limit | 60 |
| `56ba577` | 01-01 02:10 | 20 | Installation from the README; the mock understands more | 35 |
| `783ac67` | 01-01 02:45 | 25 | One design for every screen | 6 |
| `e075163` | 01-01 14:15 | 26 | The total of the people is named for what it counts | 8 |

**Before the branches.** The first 308 commits went directly to `main`; the rule of a branch per ticket came during ticket 03 (`c83b243`). They have no merge to jump to, only ranges:

| Range | What | Commits |
|---|---|---|
| `f4ad3d8` to `c53711f` | Setup, first decisions, tickets | 19 |
| `7dd53ab` to `0b79053` | Ticket 01: the skeleton, seed data, `docker compose up` | 24 |
| `c6f7930` to `086580b` | How decisions and commits are recorded | 6 |
| `71af7a4` to `f4e2192` | Ticket 02: the segment rule; the translation to English | 183 |
| `7113b55` to `2a63e3c` | Ticket 21: the rights of the database role | 29 |
| `2f998a8` to `e7ca74a` | Ticket 03, its first part | 45 |
| `1838928` to `e0942eb` | Session records, the plan until the delivery | 2 |

13 more commits stand directly on `main` between the merges: twelve of documents and one hook. Tickets 08, 11, 16, 17 and 18 have no merge of their own, as others took them over; 14, 15 and 22 were not planned any more ([Scope and order until the delivery](../DECISIONS.md#scope-and-order-until-the-delivery)).

## Commands

```sh
# One ticket from start to end; take the hash of any merge above
git log --reverse --format='%h %ad %s' --date=format:'%m-%d %H:%M' 783ac67^1..783ac67^2

# The whole change of a ticket
git diff --stat 783ac67^1 783ac67

# See a test fail as it did before its code: the web tests at the commit of the test.
# Needs Docker only; it works in a copy and does not touch your clone.
git clone . ../red-test && cd ../red-test && git checkout 0a00425
docker compose -p red-test -f compose.test.yaml run --build --rm web-test   # 1 failed, 340 passed
git checkout 0c7c37f
docker compose -p red-test -f compose.test.yaml run --build --rm web-test   # 341 passed
docker compose -p red-test -f compose.test.yaml down --rmi local

# Was the history rewritten? One root, and every Red-Test is an ancestor and a test (prints nothing else)
git rev-list --max-parents=0 --count HEAD
git log --format='%(trailers:key=Red-Test,valueonly)' | grep -E '^[0-9a-f]+' | while read h; do
  git merge-base --is-ancestor $h HEAD && git log -1 --format=%s $h | grep -q '^test' || echo "wrong: $h"; done
```

A rewritten history would also break the hashes in `DECISIONS.md`, the tickets and the session records. In 41 commits the date of the author and of the commit differ, by 5 minutes at most: they were made in a copy or on another branch and taken over with `cherry-pick` (4 in ticket 01, 37 in ticket 05). None of this shows a force push; the "Activity" page of the repository on GitHub does.

## A worked example: red, green, and a correction

The text of a campaign did not appear until the page was refreshed.

1. `d870966` **test**, red: a page that reads just between the segment and its text has to read again. 2 tests fail.
2. `c570843` **fix**, `Red-Test: d870966`: one line. The page reads once more.
3. The fix was too small: if that second read also came too early, the page stopped. The user approved a wider one.
4. `0a00425` **test**, red: the text is shown though several reads found none. It also changes an old line (at most 11 reads instead of 2), so it carries `Test-Change-Approved` with the reason.
5. `0c7c37f` **fix**, `Red-Test: 0a00425`: up to ten reads. The known limitation is taken out of the README in the same commit.

Nothing was amended: the insufficient fix is still there, under ticket 20, and its correction under ticket 25.

## Why there are so many

Each behavior takes two commits, and none was squashed because the case forbids it. Ticket 02 took "behavior" too narrowly: a single field became four pairs. The user objected at 235 commits, and the rule changed twice. The numbers and causes: [Number of commits](../DECISIONS.md#number-of-commits-one-per-meaningful-step-history-left-as-it-is), [Commits: a branch per ticket](../DECISIONS.md#commits-a-branch-per-ticket-two-commits-per-behavior-no-target-number).

## Weak points

- **The first commits do not follow the rule.** The first 7 `feat:` and `fix:` commits (`7dd53ab` to `8888055`) have no `Red-Test`. In ticket 01 a test was fitted to the code; that is why the rule exists ([Development process](../DECISIONS.md#development-process-approved-test-scope-mandatory-tdd-and-a-hook)).
- **Some commits are large.** The guide is about 400 lines, but 53 of the 598 `test:`, `feat:` and `fix:` commits change more, up to 2,507 (`fc7c0af`, the first Vue app with its lock file) and 1,383 (`cb22ffb`, the mock asks questions).
- **Four approvals were not asked for one by one.** In ticket 04 the commits `3db3716`, `0eedc9c`, `0236887` and `af6533b` give the approved design as the reason. The user noticed and asked for each change in a table.
- **Not every commit builds.** `94805f1` and `78430e9` lack helper files that came later.
- **GitHub's list of commits shows every step** and cannot follow the merges only. Read it locally with `--first-parent`.
