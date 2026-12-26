# 21: Database role, seed switch and audit

**What to build:** The app runs with only the database rights it needs, fake people are added only where they are asked for, and one command checks every third-party part for known vulnerabilities. Comes before 03 and 09.

**Blocked by:** 02 (Segment rule)

**Status:** ready-for-agent

- [ ] The connection that serves requests uses a role that is not a superuser and cannot change the schema; a test shows that it is refused
- [ ] Migrations still run on startup with a single `docker compose up`, without `.env`. What an existing `pgdata` volume needs is tried and written in the README
- [ ] Migrations alone add no people. The seed runs only when a setting asks for it; `compose.yaml` turns it on, so the app still starts with 5,000 people
- [ ] Without the setting, an empty people table stays empty and the app works
- [ ] JIT is off for the app's connections; the heavy rule in `DECISIONS.md`, "Scale of the recipient count", is measured again and the result is written there
- [ ] `make audit` checks the Go packages, the npm packages and every base image, needing only Docker on the host. It is separate from `make test`, because it needs the network and its result changes over time
- [ ] `make audit` fails on a finding that is not on a list of accepted findings in the repository; every entry on the list has a reason. The command is shown to fail when an entry is removed
- [ ] The findings in the `alpine` and `postgres` images are assessed one by one: fixed by a newer or smaller image, or accepted with a reason
- [ ] `README.md`, `CLAUDE.md` and `DECISIONS.md` describe the new behavior, and the limitations that are gone are removed

**Out of scope:** login, backups, CI.

## Test scope

**Status:** waiting for the user's approval. "K": position of the acceptance criterion, "Q": question below. Everything marked "tried" was run on 2026-12-27 with a throwaway prototype outside the repository.

**Proposed behavior**

- `DATABASE_URL` serves requests and must name the role `campaign_app`. `MIGRATION_DATABASE_URL` belongs to the owner (`app`, the superuser of today's volumes); its connections are closed before the server starts to listen.
- Migration 003 creates `campaign_app` without a login, takes the right to create temporary tables from everyone, and grants `SELECT` on `people`, `cart_additions` and `orders`. Every later migration grants what its own tables need. On startup `api` gives the role the password found in `DATABASE_URL`.
- `db.Setup` keeps its meaning (migrations and seed in one transaction). A new `db.Migrate` applies the migrations only. `SEED_PEOPLE=true` chooses the first.
- The `api` image is built on `scratch`; its health check is `/app/api healthcheck`. PostgreSQL runs from our own image: `postgres:17.12-alpine` with updated packages, without `gosu`, as the user `postgres`.
- `make audit`: `govulncheck` for Go, Trivy for `package-lock.json` (test tools included) and the images. A small Go program, `tools/audit`, compares the reports with the list of accepted findings.

**Role (`internal/db`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | Log in with the URL of the app | The user is `campaign_app`; not a superuser; cannot create databases or roles, replicate or bypass row security; member of no role; owns nothing | K1 |
| 2 | As the app: create a table, temporary table, schema, function, database, role; replace `is_valid_name`; alter, drop and truncate every table; become the owner with `SET ROLE` | Every one is refused with "insufficient privilege" (42501) | K1 |
| 3 | The rights on every table of the schema, for all kinds of table right, read from the catalog | `SELECT` on `people`, `cart_additions`, `orders`; nothing else. A new table without an entry in the test fails it | K1 |
| 4 | All existing counting tests, run as `campaign_app` | They pass; a query on a table without a grant fails | K1, Q2 |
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
| 14 | `healthcheck` when `/readyz` answers 200; 503; nothing | Exit code 0; 1; 1 within the time limit | Q3 |

**Audit (`tools/audit`)**

| # | Case | Expected | Basis |
|---|---|---|---|
| 15 | A finding that is not on the list, from each of the two tools and at every severity, "unknown" included | Fails and names the part, package, identifier and fixed version | K6, K7 |
| 16 | An accepted finding; the same identifier in another part | Passes; fails | K7 |
| 17 | An entry with an empty or blank reason | Fails | K7 |
| 18 | An entry whose finding no longer appears | Fails as stale, so that the list does not rot | Proposal |
| 19 | A report that is missing, empty or not valid | Fails; never counts as "no findings" | K6 |
| 20 | An image in the `Dockerfile` or a compose file that no scan covers | Fails | K6 |

**Checked by running, in separate compose projects:** a volume made by the current version (R1, tried); a new volume (R2); without the seed (R3, tried); `make audit` passes, fails when an entry is removed, and fails without network (R4); the heavy rule at 5,000, 100,000 and 1,000,000 people (R5); `make test-mutation` still catches everything (R6).

The login of tests 1, 2, 6 and 7 belongs to the whole server, and `make test-mutation` runs copies of the tests against one server at the same time. Those tests are therefore left out there, like the comparison test.

**Tried**

- A volume made by the current version: `docker compose up --build` is enough. All 5,000 people stay the same, requests run as `campaign_app`, a restart works.
- Without the seed: `/api/people/count` returns 0, the page opens, a restart adds nobody.
- All existing Go tests pass with the counting tests running as `campaign_app`. The `tmpfs` of `compose.test.yaml` needs `uid=70,gid=70`, otherwise PostgreSQL does not start as `postgres`.
- Heavy rule, best of 3, JIT on and off: 5,000 people 1.39 s and 0.20 s; 100,000 people 7.9 s and 6.7 s. JIT explains the slowness only at small sizes. 1,000,000 was not tried.
- Findings of Trivy, all severities, in lines of its report:

| Image | Today | Proposed |
|---|---|---|
| `api` | 43 in `alpine:3.22.8` (13 high) | 0 on `scratch`; 7 MB instead of 35 MB |
| `postgres` | 79 (1 critical, 32 high), 66 of them in `gosu` | 0 |
| `golang:1.26.12-alpine` (build and tests) | 12 lines, 4 identifiers, all `busybox` | Accepted with a reason |
| `node:24.24.0-alpine` (build and tests) | 41 lines, 33 identifiers: the same 4, and 29 in npm's own packages. The newest npm (12.2.3) has 29 too | Accepted with a reason |
| `package-lock.json` | 3 identifiers, the same as `npm audit` | Accepted, as decided before |

- `postgres:17.12-trixie` is worse (2 critical, 114 high); `alpine:3.25.1` still has 12 lines.
- `govulncheck` v1.11.0: no findings, 9 s.
- Trivy accepts an ignore entry without a reason and says nothing about a stale one; hence `tools/audit`.

**Gaps**

- `api` still holds the owner's password in its environment (Q1). The new role stops SQL injection and mistakes in our queries, not someone who controls the whole process.
- The passwords in `compose.yaml` are for local development; the database publishes no port.
- `app` stays a superuser: the user a volume was created with cannot be taken away from it.
- `scratch` has no shell, so `docker compose exec api sh` does not work.
- Updated packages in the `postgres` image come from the day of the build, and Docker keeps that layer. When `make audit` reports the image, `docker compose build --no-cache postgres` renews it.
- `make audit` does not check the scanner itself, and licenses and registry signatures stay a manual check.

**Questions**

| # | Question | Proposed answer |
|---|---|---|
| Q1 | Do the migrations stay in `api`, or move to a separate service that alone knows the owner's password? | Stay. A separate service closes the first gap but adds a part; `DECISIONS.md` rejected it for that reason |
| Q2 | May one line of the shared test helper `fixture_test.go` change, so that the counting tests read as `campaign_app`? No expected value changes; the commit carries `Test-Change-Approved` | Yes. A grant forgotten in 03, 08 or 10 then fails the tests |
| Q3 | `api` on `scratch` and our own `postgres` image, instead of accepting the findings? | Yes. Otherwise the list needs an entry for every new Go vulnerability in `gosu` |
| Q4 | Trivy as the image scanner, although its releases were compromised in March 2026 (GHSA-69fq-xp46-6x23)? | Yes: 0.77.0 pinned by digest (images named by digest were not affected), without the Docker socket, seeing only the lock file and the saved images, never the source or `.env` |
| Q5 | Accept the findings of the two build images? | Yes, for each image separately. Nothing of them reaches the `api` image, they run only our commands, and npm unpacks only packages whose hash is in the lock file |
| Q6 | Fail at every severity, or only from high up? | Every severity. The two images that run have 0 findings, so the threshold hides nothing and costs only the list |

## Comments

- **2026-12-27, number of commits:** The user saw more than 230 commits after two tickets, said that this many is not reasonable and asked for the cause. The AI counted 235: 80 `test`, 70 `docs`, 56 `feat`, 29 others; 29 of the `feat` commits change 10 lines or fewer. Cause: the TDD rule asks for a test and a code commit for every behavior, and it was applied to every small part of a field; documents were committed after every step. The AI proposed larger steps from here on without touching the history; the user agreed and asked for the cause and the unchanged history to be documented. The decision: `DECISIONS.md`, "Number of commits". This ticket is the first under the new rule.
- **2026-12-27, effort spent on images:** The AI proposed building `api` on `scratch`, our own `postgres` image without `gosu`, Trivy and a comparison program. The user asked whether companies really avoid the `postgres` image, whether we are overthinking, and whether packages of doubtful trust deserve the attention instead; they also find a tool such as Vault needless complexity for the owner's password. The AI checked the npm packages, agreed that the image part was too much and proposed a smaller scope. Waiting for the user's decision.
