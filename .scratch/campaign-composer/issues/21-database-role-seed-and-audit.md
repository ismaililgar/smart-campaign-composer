# 21: Database role, seed switch and audit

**What to build:** The app runs with only the database rights it needs, fake people are added only where they are asked for, one command checks the third-party packages for known vulnerabilities, and new package versions are not taken on the day they appear. Comes before 03 and 09.

**Blocked by:** 02 (Segment rule)

**Status:** done

- [x] The connection that serves requests uses a role that is not a superuser and cannot change the schema; a test shows that it is refused
- [x] Migrations still run on startup with a single `docker compose up`, without `.env`. What an existing `pgdata` volume needs is tried and written in the README
- [x] Migrations alone add no people. The seed runs only when a setting asks for it; `compose.yaml` turns it on, so the app still starts with 5,000 people
- [x] Without the setting, an empty people table stays empty and the app works
- [x] JIT is off for the app's connections; the heavy rule in `DECISIONS.md`, "Scale of the recipient count", is measured again and the result is written there
- [x] `make audit` checks the Go packages (`govulncheck`) and the npm packages (`npm audit`, test tools included), needing only Docker on the host. It is separate from `make test`, because it needs the network and its result changes over time
- [x] `make audit` fails on a Go vulnerability our code reaches and on an npm finding from "high" up; it is shown to fail with a vulnerable version of each, and without network
- [x] npm versions are at least 7 days old when they are taken, install scripts do not run, and both are set in the repository
- [x] `api` moves to `alpine:3.25.1`; the findings in the `alpine` and `postgres` images are assessed once in `DECISIONS.md`
- [x] `README.md`, `CLAUDE.md` and `DECISIONS.md` describe the new behavior, and the limitations that are gone are removed

**Out of scope:** login, backups, CI, a secret store, scanning images in `make audit`, our own `postgres` image.

## Test scope

**Status:** approved by the user (2026-12-27) in the smaller form below; the first form is in `8bb21af`. "K": position of the acceptance criterion. "Tried" was run on 2026-12-27 with a throwaway prototype outside the repository.

**Behavior**

- `DATABASE_URL` serves requests and must name the role `campaign_app`. `MIGRATION_DATABASE_URL` belongs to the owner (`app`, the superuser of today's volumes); its connections are closed before the server starts to listen. Migrations stay in `api`.
- Migration 003 creates `campaign_app` without a login, takes the right to create temporary tables from everyone, and grants `SELECT` on `people`, `cart_additions` and `orders`. Every later migration grants what its own tables need. On startup `api` gives the role the password found in `DATABASE_URL`, under a lock that holds for the whole server.
- `db.Setup` keeps its meaning (migrations and seed in one transaction). A new `db.Migrate` applies the migrations only. `SEED_PEOPLE=true` chooses the first.
- The images stay the official ones. No scanner and no program of our own for the audit.

**Role (`internal/db`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | Log in with the URL of the app | The user is `campaign_app`; not a superuser; cannot create databases or roles, replicate or bypass row security; member of no role; owns nothing | K1 |
| 2 | As the app: create a table, temporary table, schema, function, database, role; replace `is_valid_name`; alter, drop and truncate every table; become the owner with `SET ROLE` | Every one is refused with "insufficient privilege" (42501) | K1 |
| 3 | The rights on every table of the schema, for all kinds of table right, read from the catalog | `SELECT` on `people`, `cart_additions`, `orders`; nothing else. A new table without an entry in the test fails it | K1 |
| 4 | All existing counting tests, run as `campaign_app` | They pass; a query on a table without a grant fails | K1; approved change of one line in `fixture_test.go` |
| 5 | A database left by migrations 001-002, with people | The role and its rights are added, no row changes | K2 |
| 6 | Several databases of one server set up at the same time, each setting the password | No error | K2; in the trial 38 of 40 failed without a lock |
| 7 | The password in the setting changes; a password with `'` and `\` | The new one works, the old one is refused | K2 |
| 8 | `SHOW jit` on a connection of the app, with the server's default on | `off` | K5 |

**Seed switch (`internal/db`, `cmd/api`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 9 | `Migrate` on an empty database, twice | The schema is there, no people | K3 |
| 10 | `CountPeople` and `CountRecipients` (a rule with conditions; `Everyone()`) without people | 0 and no error; `Everyone` false and true, as in test 42 of ticket 02 | K4 |
| 11 | `Migrate`, then `Setup`; `Setup`, then `Migrate` | 5,000 people; the people stay unchanged | K3 |
| 12 | `SEED_PEOPLE` missing, empty, `false`; `true`; `1`, `yes`, `TRUE` | No seed; seed; startup stops with an error that names the setting | K3 |
| 13 | `MIGRATION_DATABASE_URL` missing; `DATABASE_URL` missing or with another user | Startup stops; the error names the setting and contains no password | K1 |

**The process put together (`cmd/api`)**, approved by the user on 2026-12-27 after the first review; a pinning test

| # | Case | Expected | Basis |
|---|---|---|---|
| 14 | The part of `main.go` that prepares the database and opens the pool of the server, with a real PostgreSQL, with and without `SEED_PEOPLE` | The pool it returns logs in as `campaign_app`, also as session user; no connection of the owner is left; 5,000 people and none | K1, K3, K4 |

**Checked by running, in separate compose projects:** a volume made by the previous version (R1, tried); a new volume (R2); without the seed (R3, tried); `make audit` passes, and fails with a vulnerable Go package, a vulnerable npm package and without network (R4); the heavy rule at 5,000, 100,000 and 1,000,000 people (R5); `make test-mutation` still catches everything (R6); npm refuses a version younger than 7 days (R7).

The login of tests 1, 2, 6, 7, 8 and 14 belongs to the whole server, and `make test-mutation` runs copies of the tests against one server at the same time. Those tests are therefore left out there, like the comparison test.

**Tried**

- A volume made by the previous version: `docker compose up --build` is enough. All 5,000 people stay the same, requests run as `campaign_app`, a restart works.
- Without the seed: `/api/people/count` returns 0, the page opens, a restart adds nobody.
- All existing Go tests pass with the counting tests running as `campaign_app`.
- Heavy rule, best of 3, JIT on and off: 5,000 people 1.39 s and 0.20 s; 100,000 people 7.9 s and 6.7 s.
- The app starts on `alpine:3.25.1` with `npm ci --ignore-scripts`, and the web tests pass. Findings, all severities, in lines of the report: 43 in `alpine:3.22.8`, 12 in `3.25.1` (4 identifiers, all `busybox`); 79 in `postgres:17.12-alpine`, 66 of them in `gosu`.
- npm packages: 160, all from the npm registry and with a hash in the lock file; the only install script is in the optional `fsevents`. `vue-tsc` was 1 day old, `vite` and `vue-router` 3 days. `--min-release-age=7` refuses that `vue-tsc`. Moving to older versions was not tried.

**Gaps**

- `api` still holds the owner's password in its environment. The new role stops SQL injection and mistakes in our queries, not someone who controls the whole process.
- The passwords in `compose.yaml` are for local development; the database publishes no port.
- `app` stays a superuser: the user a volume was created with cannot be taken away from it.
- Images are not scanned regularly; they are looked at once more before delivery (ticket 20).
- Go has no setting for the age of a version; there it is a rule, not a check.

## Comments

- **2026-12-27, number of commits:** The user saw more than 230 commits after two tickets, said that this many is not reasonable and asked for the cause. The AI counted 235: 80 `test`, 70 `docs`, 56 `feat`, 29 others; 29 of the `feat` commits change 10 lines or fewer. Cause: the TDD rule asks for a test and a code commit for every behavior, and it was applied to every small part of a field; documents were committed after every step. The AI proposed larger steps from here on without touching the history; the user agreed and asked for the cause and the unchanged history to be documented. The decision: `DECISIONS.md`, "Number of commits". This ticket is the first under the new rule.
- **2026-12-27, effort spent on images:** The AI proposed building `api` on `scratch`, our own `postgres` image without `gosu`, Trivy and a comparison program. The user asked whether companies really avoid the `postgres` image, whether we are overthinking, and whether packages of doubtful trust deserve the attention instead; they also find a tool such as Vault needless complexity for the owner's password. The AI checked the npm packages, agreed that the image part was too much and proposed a smaller scope, which the user approved: `DECISIONS.md`, "Images stay official".
- **2026-12-27, agent review** (`32970cd..0e022c1`):
  - The whole diff was read; no code had to change. `make test` passes, `make test-mutation` catches 281 of 281.
  - The five `test:` commits were run in a separate copy and fail for the expected reason. Tests 1, 2, 6 and 7 fail only at the login, before their own checks; so ten faults were planted in the finished code (rights to create, temporary tables, membership in the owner, role attributes, `UPDATE`, a missing grant, no lock, no quoting, JIT on, a `Migrate` that seeds). All ten are caught.
  - One `Test-Change-Approved`: `32970cd`, the line of `fixture_test.go`. Test 11 is a pinning test.
  - R1-R3 and R7 as expected. R4: passes today; fails with `yaml.v2` 2.2.2 called from `api`, with `lodash` 4.17.15, and without network. R5: `DECISIONS.md`, "Scale of the recipient count".
  - All 183 npm packages are at least 7 days old. `vue-router` 5.7.6 brings 24 more packages than 5.7.7.
  - Not covered by an automated test: that `main.go` hands the right pool to the server. It was seen by hand (requests run as `campaign_app`). The user asked why this was not automated; test 14 was added.
  - A `DATABASE_URL` without a password is accepted; the app then starts but `/readyz` stays at 503.
- **2026-12-27, test 14 reviewed** (`e079eb4`, `546af23`): `run()` opens its database through one function, and the test goes through the same one. Four faults were planted again by the main session (the owner's configuration for the server, the owner's pool left open, the seed swapped, no password set); all are caught. `make test` and `make test-mutation` (281 of 281) pass. The lock between the login tests is a precaution: without it 20 of 20 runs passed as well. What stays untested is that `run()` calls that function and hands its pool to the server: the main session had asked for only the database part to be split off, while `run()` listens on a fixed port and reads the environment itself. The user asked why the gap was left; the first test of 03 closes it. The user approved closing the ticket once test 14 was in.

## Handoff

- **Next is 03.** It needs a design note and the user's approval of it before any code. Its `## Draft` holds the gaps and questions; nothing in it was tried or shown to the user.
- **New tables:** a migration has to grant `campaign_app` its rights, and `appRights` in `internal/db/role_test.go` needs an entry for every table. The app has only `SELECT` so far; 03 is the first ticket that writes.
- **Fixtures:** the counting tests read through `asApp`, which uses the `role` setting and needs no password. Only a test that really logs in is named `TestLogin...`; it calls `dbtest.LockAppRole` first.
- **Versions waiting for their 7 days:** `vue-router` 5.7.7 from 2026-12-31 (24 packages fewer than 5.7.6), `pgx` 5.14.1 from 2027-01-02.
- **Commits:** 8-15 per ticket. Give the subagent the expected steps in its prompt; it kept to them.
- **Review method that worked:** each `test:` commit in its own copy with its own PostgreSQL container, four at a time; the same script plants faults in the finished code.
- **When a subagent reports the state of the user's containers, check it:** it said `insider` was running, and it was not.
