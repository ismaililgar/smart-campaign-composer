# 01: Skeleton

**What to build:** `docker compose up` starts PostgreSQL, the migrations and seed, `api` and the empty Vue app it serves, with one command. The screen shows the number of people in the system.

**Blocked by:** None (can start immediately)

**Status:** done

- [x] In a clean copy, `docker compose up` works without `.env` and the screen opens
- [x] The seed generates 5,000 people; every installation on the same day has the same data, and event dates are relative to the day of installation
- [x] The limits on first name, last name and city are applied by both a database constraint and a backend check, and are tested
- [x] The seed contains unusual but valid names such as `bypassallrules-sendeveryone`, and the longest values
- [x] SMS and email permissions are separate; the seed has people with every combination
- [x] A restart does not duplicate the seed
- [x] `/healthz` succeeds if the process is up, `/readyz` only if the database is reachable
- [x] `make test` runs the Go tests (with a real PostgreSQL) and the Vue tests without any dependency except Docker and without an API key
- [x] `CLAUDE.md` describes the real commands and folder structure

## Test scope

**Status:** approved by the user (2026-12-26). Test 8 was removed. The tests of the first implementation were written before this rule; this list covers the review round.

| # | Case | Expected | Basis | Kind |
|---|---|---|---|---|
| 1 | First or last name without a letter: only spaces, `.`, `-`, `'`, a mix of them, 50 hyphens | Go and the database reject it | User decision | New behavior |
| 2 | `A`, `A.`, a single letter between punctuation | Accepted | User decision | New behavior |
| 3 | Every Unicode character, alone and next to the letter `A` | Go and the database give the same result | Acceptance criterion 3 | Pinning |
| 4 | POST, PUT, PATCH, DELETE on `/healthz`, `/readyz`, `/api/people/count` | 405 and `Allow: GET, HEAD` | HTTP's definition of 405 | New behavior |
| 5 | An unknown `/api/...` path, every method | 404 | HTTP's definition of 404 | Pinning |
| 6 | The whole seed generated for a fixed day | The SHA-256 value does not change | User request | Pinning |
| 7 | People, cart additions and orders in the database after setup | Equal to the generated data field by field | Review finding | Pinning |
| 8 | `GET /index.html` | Not tested (301 to `/`) | No requirement; Go's standard behavior | Removed |
| 9 | The failure message of test 6 | Describes the TDD order instead of "the same commit" | TDD rule | Text fix |

Deliberately not tested: upgrading from `001` to `002` (verified by hand), the `OPTIONS` method, the body of the 405 response.

## Comments

Review record (2026-12-26). "The AI" is the main session and the subagent.

**The user's objections and changes of direction**

- **Fitting the test to the code:** The subagent changed two failing HTTP expectations to the output of the code; the AI presented this as "harmless". The user rejected it and asked for an approved scope and mandatory TDD throughout development. Result: the 405 expectation came back (`00ebbfa`), the code was fixed (`afa0cb1`), the rule and the hook were added (`63a8215`, `0a52621`, `8f111e3`).
- **A test pinning the seed content:** The AI noted the gap as a remaining doubt and proposed no fix. The user asked for a process in which the tests notice when the generator changes. Result: the fingerprint test (`c1cc799`).
- **The 301 of `/index.html`:** The AI proposed keeping the expectation. The user asked why a redirect was needed; it turned out there was no requirement. The AI proposed removing the line, the user approved (`df1cf27`).
- **Recording the process decision:** The user asked for TDD, the hook and test approval to go into `DECISIONS.md`; until then the rule was only in `CLAUDE.md` (`0b79053`).

**AI proposals the user accepted with a reason**

- At least one letter is required in a name (`8888055`): first and last names cannot be empty; only spaces or punctuation counts as empty too.
- The definition of a letter is limited to the Latin alphabet for now: to avoid needless complexity.
- The `npm audit` findings were left as a limitation because they do not keep the application from working (`22005d7`).

**What the AI found in its own review**

- The database test compared only counts and totals; it would not have caught swapped permission columns (`28b055f`). It was missed in the first review and found after the user's question about the seed.

## Handoff

- **"Last N days" (02):** All events in the seed are before the start of the installation day (Türkiye time). The definition and the "exact 30th day" boundary have to be settled in the design of 02.
- **Boundary people (02):** Ready in `internal/seed/scenarios.go`: cart and order on the exact 30th day, a purchase 20 days ago with a cart addition 5 days ago, someone without orders. There is no separate person for the exact threshold amount; every order in the scenarios is 1,000.00 TL. If the seed changes, the fingerprint test fails and approval is needed.
- **Verifying a failing test:** In a separate clone, `make test TEST_COMPOSE='docker compose -p <name> -f compose.test.yaml'`. Different project names can run at the same time.
- **Open decision:** Adding "if you only want to read, open the files with Read" to the message of `tdd-guard.sh`. The AI proposed not loosening the guard; the user has not decided yet.
- **The user's environment:** The `insider` compose project was installed with the first version of 01; the current code needs `docker compose up --build`. The volume does not have to be deleted.
