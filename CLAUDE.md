# CLAUDE.md

## Commands

The host needs only Docker and `make`; Go and Node run in containers.

| Command | What it does |
|---|---|
| `docker compose up --build` | Starts PostgreSQL and `api`: http://127.0.0.1:8080. `--build` is needed after a code change. |
| `docker compose down` | Stops them; the data stays in the `pgdata` volume. |
| `docker compose down -v` | Deletes the data too; the next start generates the seed again for that day. |
| `make test` | Vue type check and tests, `go vet`, Go tests (with a real PostgreSQL). Removes its own containers, network and images at the end; does not touch the development database. |
| `make audit` | `govulncheck` for the Go packages and `npm audit` (from "high" up) for the npm packages. Needs the network, so it is not part of `make test`. |
| `make test-mutation` | Plants faults in the code one at a time; fails if the scenario tests of the segment rule (without the comparison test) miss one, or if a line of the list no longer matches the code. Can run at the same time as `make test`. |

Endpoints: `/healthz`, `/readyz`, `/api/people/count`.

## Structure

```
cmd/api/            the api process: migrations (+ seed if asked) as the owner, HTTP server as campaign_app
internal/person/    rules for a person (first name, last name, 81 provinces); persontest/ has the examples shared by Go and the database
internal/calendar/  calendar day in Türkiye
internal/segment/   segment rule: tree, validation, Turkish description (knows nothing of Claude, HTTP or the database)
internal/seed/      pure code that generates 5,000 fake people from a reference day
internal/db/        migrations/*.sql, setup (one transaction), queries, SQL from the rule; dbtest/ gives tests a database
internal/httpapi/   JSON endpoints, health checks, serving the built Vue app
web/                Vue 3 + TypeScript + Vite + Vue Router
tools/mutation/     `make test-mutation`: the list of faults to plant and its runner
compose.yaml        development environment
compose.test.yaml   only `make test`, `make test-mutation` and `make audit`
```

## Code rules

- Everything in the repository is written in English: code, comments, documents, tickets, hook messages, commits. Do not mix Turkish words into it. Only what the marketer sees is Turkish: screen texts, API error messages shown on screen, campaign content. Documents quote those texts as they are. Terms come from `GLOSSARY.md`.
- Backend: `net/http`, `pgx`, hand-written SQL; no web framework and no ORM. No state or component library in the frontend.
- A new package or base image is not added without the checks in `DECISIONS.md`, "Third-party packages and images", and a recorded reason. Versions are pinned exactly.
- The rule for first and last names and the list of provinces exist both in Go (`internal/person`) and in a migration; if one changes the other changes too, and tests catch any difference.
- An applied migration file is never changed; a new numbered file is added.
- Requests run as `campaign_app`. Every migration grants that role what its new tables need, and `appRights` in `internal/db/role_test.go` lists every table.
- An npm version is at least 7 days old when it is taken, and no install script runs (`web/.npmrc`). The same age is the rule for Go modules.
- Money is kept as `bigint` hundredths of a lira. Comments and documents call them cents; identifiers use `kurus`.
- The fingerprint of the seed output is pinned in `internal/seed/fingerprint_test.go`: the value is updated only when the data is changed on purpose, with the user's approval and in the `test:` commit before the generator (see TDD).
- Database tests open their own empty database with `dbtest.New`; without a server they fail instead of being skipped. A test that logs in as `campaign_app` or changes its password is named `TestLogin...`: the role belongs to the whole server, so `make test-mutation` leaves it out.

## Agent skills

### Issue tracker

Tickets are local markdown files under `.scratch/<feature>/issues/` and are committed. See `docs/agents/issue-tracker.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `DECISIONS.md` at the root, and `docs/adr/`. See `docs/agents/domain.md`.

## Working rules

### How a ticket is carried out

The main session manages, a subagent writes the code, the user approves every ticket.

- **Main session (Opus 5.6):** design note, review, presentation.
- **Subagent (Sonnet 5.6, started with `model: sonnet`):** tests and code.

1. **Selection:** The main session gives the lowest-numbered ticket under `.scratch/campaign-composer/issues/` whose dependencies are `done` to a single subagent. Tickets are not carried out in parallel.
2. **Design note (only 02, 03, 08, 10):** Before any code, the main session adds a technical design of at most one page to the ticket file under `## Design`. Implementation does not start until the user approves it. Other tickets are implemented directly.
   - 02: the structure of the rule tree and the boundaries of the domain.
   - 03: the LLM interface shared by the mock and the real Claude, and the tool loop.
   - 08: campaign and message tables, state transitions; able to carry 10-15.
   - 10: how leases, attempt records and the rate limit row work together; also covers 11 and 12.
3. **Implementation:** The subagent reads the ticket, its design note if there is one, `DECISIONS.md`, `GLOSSARY.md` and the related ADRs; it works with the `tdd` skill under the TDD rule below and commits as described under "Commits". When something is not answered in the documents, changes behavior or requires leaving the design note, it does not guess; it stops and asks. At the end it reports the decisions it made, what it is unsure of and the test output.
   - In 08, 10, 11 and 12 two subagents work, each started with a clean context: one writes the tests of a behavior from the approved scope and the design note, without seeing an implementation; the other writes the code and may not change the tests. If they disagree on what the requirement means, the main session takes it to the user.
4. **Agent review:** The main session does not trust the report: it reads the whole diff itself, runs `make test` itself, checks the acceptance criteria one by one and verifies the TDD order from the commit history. It has the problems it finds fixed before going to the user. A ticket that does not cover its scope is not presented.
5. **Presentation:** The main session shares the result openly: what was done, the commit range, the changed files, the test output, how to try it, what was found and fixed in review, the decisions made and the remaining doubts.
6. **User review and closing:** The user reviews independently and decides what to look at. The findings of both sides are combined, and the fixes become new commits. When the user approves, the ticket becomes `done`.
7. **Handoff:** Every ticket has its own main session. When the ticket is `done`, the main session writes a `## Handoff` section of at most 15 lines in the ticket file, commits it and gives the user the starting prompt of the next ticket. The next ticket is not started in the same session, apart from its draft (see below); the user runs `/clear` and pastes the prompt.
   - The handoff holds only what is not written elsewhere in the repository: open decisions, points that affect the next ticket, methods that worked. Decisions and the review record are not repeated.
   - A new main session starts by reading the `## Handoff` section of the previous ticket.

**Proposals and questions to the user:**

- A proposal is tried before it is presented. If it could not be tried, the presentation says so.
- A design comes with its list of gaps: what it does not support, which cases are left out, and which decisions are expected from the user. The aim is to close the scope in one round.
- Questions are asked together, each with a proposed answer.

**Draft for the next ticket:** While the subagent works on ticket N, the main session may prepare a draft for N+1.

- The draft holds only the list of gaps and the questions with their proposed answers. No code and no tests.
- It is not presented to the user before the review of N is closed.
- The session of N writes it in the file of ticket N+1 under `## Draft` and tells the user only that a draft exists. Reviewing N and answering the user come first; the draft may stay unfinished.
- Once N is closed, the session of N writes the handoff, updates the draft with the findings of N and commits it.
- The session of N+1 reads the handoff and the draft, checks the draft against the code, completes it and presents it to the user. Once the user has decided, the approved scope (and design, if the ticket has one) replaces `## Draft`.

**README:** Every ticket updates `README.md` in the same work: what works now, how to try it, and the known limitations it adds or removes.

To keep the context small, subagent reports are short; long output goes to a file and only the needed lines are read. This does not change the rule of reading the whole diff.

The agent review is complete for every ticket. A starting suggestion for the user's review (not binding):

- **Line by line:** 02, 03, 08, 09, 10, 11, 12, 16.
- **By running and trying:** The others.

### TDD

It holds for every session and subagent throughout development. Only the user decides on exceptions.

1. **Scope first:** Before the code, a list of tests is written in the ticket file under `## Test scope`: which case, the expected result, the requirement it rests on. The list of expected commits follows it. No test or production code is written until the user approves. The expected result comes from the requirement, not from the output of the code. Every acceptance criterion has a test that goes through the code the running process uses, `main.go` included; what can only be checked by hand is named in the scope.
2. **Red:** For every behavior (see "Commits") the tests are written first, run, and each is seen to fail for the expected reason (an assertion, not a compile error). The tests of one behavior are one `test:` commit. A stub without behavior that it needs to compile goes in before it with `chore:`.
3. **Green:** Just enough code is written to pass these tests, in one `feat:` or `fix:` commit that names the commit of the failing tests: `Red-Test: <hash>`. Then comes the next behavior.
4. **Expectations are locked:** If the code does not pass the test, the code is fixed. If the test is thought to be wrong, it is not changed; work stops and the requirement, the expected and the actual result are shown to the user. If the user approves, the test changes in a separate commit with the line `Test-Change-Approved: <reason>`.
5. **Pinning test:** A test that protects existing correct behavior passes from the start. The report says so, and shows that the test fails when the code is broken on purpose.
6. **Verification:** The main session runs the `Red-Test` commits in a separate copy to see that the tests really fail, and lists every `Test-Change-Approved` line in the presentation.

`.githooks/commit-msg` enforces the commit order of 2-4; `.claude/hooks/tdd-guard.sh` keeps Claude from bypassing it. The git hook turns itself on when a Claude Code session opens; by hand: `git config core.hooksPath .githooks`. The hook's test: `.githooks/test.sh`. The hook cannot know whether a test really failed or an approval was really given; step 6 checks that.

**Sufficient coverage:** The test scope is not built around a single example brief. Finite lists (fields, operators, states) are not sampled; all of them are tried. Work that changes the segment rule code, and 08, 10, 11, 12 and 15, also extend the mutation list; the main session runs `make test-mutation` in review, and the ticket is not presented to the user while any fault goes uncaught.

### Recording decisions and changes of direction

- When the user rejects an AI proposal, accepts one with a reason, finds an error in review or changes direction, it is written to the right record: technical and process decisions to `DECISIONS.md`, review findings specific to a ticket to the ticket's `## Comments` section.
- The record says what the AI proposed or did, what the user rejected, changed or accepted and for what reason, and what came of it (with the commit, if any). In `DECISIONS.md` this is the "User ..." line at the end of the decision.
- Who did what is written as it happened: an error found by the AI is not credited to the user, nor the other way round; an accepted proposal is not shown as an objection. No reason is added that the user did not give; if the user only said "fine", no line is written.
- The record is written in the turn the steering arrives and goes in with the next document commit (see "Commits"). If the final form of the decision awaits approval, it goes to the ticket's `## Comments` first and to `DECISIONS.md` once approved. Before writing, the user's message is read again and the record is checked for the reason they gave. The reply ends with a line `Recorded: <what was written, where>`, in the language of the conversation; if there is nothing to record, there is no line.

### Commits

- Make small, meaningful commits. Meaningful: the subject makes sense on its own to someone reading the history, and the commit is a step of the ticket, not a step of the typing. A commit of a few lines is fine only if it is such a step.
- A behavior is what a user or a caller of the code would name: "count cart additions", not its acceptance, limits, description and query one by one. Rows of the test scope that belong to the same behavior share one `test:` commit and one `feat:` commit.
- A commit is split if it would exceed about 200 lines, not counting lock and generated files, along the behavior and never into fragments. Installing a dependency is a separate commit. Files copied as they are (skills, `ai-sessions/`) do not count towards this limit.
- Documents take two commits per ticket: one when the scope is approved, one when the ticket is closed (README, decisions, review record, handoff, draft of the next ticket). What is written in between waits in the working tree for the next of the two and is never left uncommitted at the end of a session. Numbers and facts are checked before the commit, not corrected by the next one.
- As a guide, a ticket takes 8-15 commits, a large one at most 20. The test scope lists the expected commits, and the user approves them with it. The main session checks the number in review; a ticket that needs clearly more says why in its presentation.
- Do not touch history: no squash, rebase, amend or force push. A mistake is fixed with a new commit.

### ai-sessions/

- The raw `.jsonl` files of all Claude Code sessions of this project are kept here. Source: the directory of this project under `~/.claude/projects/`.
- Subagent records are included: the `.jsonl` files under `<session>/subagents/` in the same directory. In the copy, the file name shows which session they belong to.
- Copy only when the user says "save" ("kaydet").
- No summarizing, rewriting or deleting of conversation. Mask only: personal data such as emails and names, the user name in local paths (`/Users/<user name>` and `-Users-<user name>-`), API keys and tokens.
- Every line must still be valid JSON after masking; verify before committing.
- File names start with a timestamp and sort chronologically.
- The file of an open session is still being written. At every "save", remind the user that the last copy must be taken after the session has ended.
