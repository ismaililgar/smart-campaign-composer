# CLAUDE.md

## Commands

The host needs only Docker and `make`; Go and Node run in containers.

| Command | What it does |
|---|---|
| `docker compose up --build` | Starts PostgreSQL, `mock-provider`, `api` and two `worker`s: http://127.0.0.1:8080. `--build` is needed after a code change. |
| `docker compose down` | Stops them; the data stays in the `pgdata` volume. |
| `docker compose down -v` | Deletes the data too; the next start generates the seed again for that day. |
| `make test` | Vue type check and tests, `go vet`, Go tests with the race detector (and a real PostgreSQL). Removes its own containers, network and images at the end; does not touch the development database. |
| `make audit` | `govulncheck` for the Go packages and `npm audit` (from "high" up) for the npm packages. Needs the network, so it is not part of `make test`. |
| `make test-mutation` | Plants faults in the code one at a time; fails if the scenario tests of the segment rule (without the comparison test) miss one, or if a line of the list no longer matches the code. Can run at the same time as `make test`. `make test-mutation PKG=internal/provider` plants only the faults of that package. For each fault the test that caught it last time runs first (`tools/mutation/caught.tsv`, written by the run and committed); "not caught" is said only after all tests of the package. A test counts as a catch only if it fails twice on the fault; `CAUGHT ONLY SOMETIMES` names one that did not. |

Endpoints: `/healthz`, `/readyz`, `GET /api/people/count`, `GET /api/llm`, `GET` and `POST /api/campaigns`, `GET /api/campaigns/{id}`, `GET /api/campaigns/{id}/recipients`, `POST /api/campaigns/{id}/segment` (try again), `POST /api/campaigns/{id}/content`, `PUT /api/campaigns/{id}/channels`, `GET` and `POST /api/campaigns/{id}/approval`. `mock-provider`, inside compose only: `POST /messages`, `GET /messages/{key}`, `/healthz`, `/readyz`.

## Structure

```
cmd/api/            the api process: migrations (+ seed if asked) as the owner, HTTP server as campaign_app
cmd/worker/         the worker process: sends the queued messages as campaign_worker
cmd/mock-provider/  the provider process: makes its role and database as the owner, HTTP server as mock_provider
internal/person/    rules for a person (first name, last name, 81 provinces); persontest/ has the examples shared by Go and the database
internal/calendar/  calendar day in Türkiye
internal/visible/   whether a text shows anything (brief, question, reason)
internal/segment/   segment rule: tree, validation, Turkish description (knows nothing of Claude, HTTP or the database)
internal/llm/       interface to a language model, shared by the mock and Claude
internal/composer/  brief to segment rule: system prompt, three tools, loop, flat list (knows neither HTTP nor SQL)
internal/mockllm/   the mock LLM
internal/seed/      pure code that generates 5,000 fake people from a reference day
internal/db/        migrations/*.sql, setup (one transaction), queries, SQL from the rule; dbtest/ gives tests a database
internal/sending/   one message from the queue to the provider: slot, check, request, result
internal/provider/  the mock SMS and email provider: keys, limit, errors, its own migrations (knows nothing of campaigns)
internal/httpapi/   JSON endpoints, preparation in the background, health checks, serving the built Vue app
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
- Requests run as `campaign_app`, the workers as `campaign_worker`. Every migration grants each role what it needs of its new tables; `appRights` in `internal/db/role_test.go` lists every table, and `worker_role_test.go` the rights of the worker.
- An npm version is at least 7 days old when it is taken, and no install script runs (`web/.npmrc`). The same age is the rule for Go modules.
- Money is kept as `bigint` hundredths of a lira. Comments and documents call them cents; identifiers use `kurus`.
- The fingerprint of the seed output is pinned in `internal/seed/fingerprint_test.go`: the value is updated only when the data is changed on purpose, with the user's approval and in the `test:` commit before the generator (see TDD).
- Database tests open their own empty database with `dbtest.New`; without a server they fail instead of being skipped. A test that logs in as `campaign_app` or changes its password is named `TestLogin...`: the role belongs to the whole server, so `make test-mutation` leaves it out. It calls `dbtest.LockAppRole` first, or `dbtest.ShareAppRole` if it uses the password of `environment` in `cmd/api` and may run beside others that do.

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

1. **Selection:** The main session gives the next ticket in the order of `DECISIONS.md`, "Scope and order until the delivery", to a single subagent. Tickets are not carried out in parallel.
2. **Design note (only 02, 03, 05, 10):** Before any code, the main session adds a technical design of at most one page to the ticket file under `## Design`. Implementation does not start until the user approves it. Other tickets are implemented directly.
   - 02: the structure of the rule tree and the boundaries of the domain.
   - 03: the LLM interface shared by the mock and the real Claude, and the tool loop.
   - 05: campaign and message tables, state transitions; able to carry 10-15.
   - 10: how leases, attempt records and the rate limit row work together; also covers 12.
3. **Implementation:** The subagent reads the ticket, its design note if there is one, `DECISIONS.md`, `GLOSSARY.md` and the related ADRs; it works with the `tdd` skill under the TDD rule below and commits as described under "Commits". When something is not answered in the documents, changes behavior or requires leaving the design note, it does not guess; it stops and asks. At the end it reports the decisions it made, what it is unsure of, the test output and the test report (see "Test report").
   - In 04, 05, 10 and 12 two subagents work, each started with a clean context: one writes the tests of a behavior from the approved scope and the design note, if there is one, without seeing an implementation; the other writes the code and may not change the tests. If they disagree on what the requirement means, the main session takes it to the user.
4. **Agent review:** The main session does not trust the report: it reads the whole diff itself, runs `make test` itself, checks the acceptance criteria one by one and verifies the TDD order from the commit history. It has the problems it finds fixed before going to the user. A ticket that does not cover its scope is not presented.
   - **Where:** Planted faults and the blind check are only for sending, the limit, permission and the safety of the LLM: 10, 12, 16 and the parts of 04 and 06 that touch them. Elsewhere the tests come first and there is one review. The price: small faults on screens may be missed.
   - **Planted faults:** There the main session plants faults of its own where `make test-mutation` does not reach: order of work, limits, rights, what the parts hand to each other, screens. In 16 and the eval of 06 it checks that those tests notice them. A fault that goes uncaught gets a test.
   - **Blind check:** There, except in 16, which is itself a test, once the code is finished, a subagent with a clean context (Sonnet 5.6) writes tests from the approved scope, the design, `DECISIONS.md`, `GLOSSARY.md` and the exported signatures. It sees neither the code nor the existing tests, and its tests run in a copy outside the repository. The main session reproduces each failure: a bug is fixed test first, an unclear requirement goes to the user. Only tests that protect something new enter the repository.
   - In 20 a subagent with a clean context installs and tries the project with the README alone.
   - The review record says what each of the two checks found and what it cost, where they were made.
5. **Presentation:** In this order:
   1. The test report, "Not covered" included (see "Test report"). "The tests pass" is not a presentation.
   2. If the ticket touches one of the five critical outcomes (see "Outcomes, and a look from outside"): the lines the user should read closely, as `file:line`, each with what goes wrong if it is wrong.
   3. The rest, briefly: what was done, the commit range, how to try it, what was found and fixed in review, the decisions made, the remaining doubts, and the estimated against the actual time.
6. **User review and closing:** The user reviews independently and decides what to look at. The findings of both sides are combined, and the fixes become new commits. When the user approves, the ticket becomes `done`; after the handoff is committed, the main session merges the branch.
7. **Handoff:** Every ticket has its own main session. When the ticket is `done`, the main session writes a `## Handoff` section of at most 15 lines in the ticket file, commits it and gives the user the starting prompt of the next ticket. The next ticket is not started in the same session, apart from its draft (see below); the user runs `/clear` and pastes the prompt.
   - The handoff holds only what is not written elsewhere in the repository: open decisions, points that affect the next ticket, methods that worked. Decisions and the review record are not repeated.
   - A new main session starts by reading the `## Handoff` section of the previous ticket.
   - The starting prompt covers one ticket. If the approval of a ticket is still open when its session ends, the prompt covers that approval and the merge only, and ends with the prompt for the next ticket.
   - Changes of the process (rules, hooks, this file) are noted in `## Comments` and done in a short session of their own between two tickets, unless a hole in a critical outcome needs them at once.
   - Trying a screen in the browser is given to a subagent (Sonnet 5.6), which returns what it saw in words and the path of at most one screenshot for each finding.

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

**Time:** Every ticket file has an estimate and gets the actual time when it is closed. At 130% of the estimate the work stops, and the user gets what is left with a proposal of what to cut; it does not wait for the end. `.claude/hooks/ticket-time.sh` reminds of it: it counts the work on a branch `ticket/NN`, a pause for at most 15 minutes, against the estimate in the ticket file. The time before the branch exists is not counted. Its test: `.claude/hooks/ticket-time.test.sh`.

**Scope after its approval:** Nothing is added that does not protect one of the five critical outcomes; it becomes a ticket of its own. A proposal of more scope names its time.

**Session of the process:** At most 45 minutes. What does not fit is left.

### Use the machine: run side by side what can be

It holds for every main session and subagent, and every prompt for a subagent names this section. The machine is there to be used: what does not depend on each other runs at the same time, without asking.

- **Side by side by default:** reading and searching, builds, type checks, tests of different packages, trials and prototypes, repeated runs that look for chance failures, the `Red-Test` commits in their copies. Independent commands go into one call; a long run goes to the background, and work that puts no load on the machine (documents, review, the next script) goes on beside it.
- **Each run on its own:** a copy of the code outside the repository if files change, and a compose project name of its own (`docker compose -p <name> -f compose.test.yaml`), which brings its own PostgreSQL. Two runs under one name remove each other's containers. Each removes only what it made.
- **Look before adding load:** `docker stats --no-stream` against the processors and memory of Docker (`docker info`; 8 and 7.7 GiB on 2026-12-28). 100% is one processor. More is added while about two processors and 2 GiB stay free. Waiting tests need little: `cmd/api` waits most of its time.
- **In the code:** a new test that shares nothing calls `t.Parallel()`. One that shares the role of the app follows the rule of `dbtest` above.
- **Not beside other load:** measurements of time, tests of the limit of 100 a second, and the mutation list next to anything heavy, because a test that fails from load counts there as a catch. `make test` may run beside it only if no time is being measured and the machine has room.
- **Never side by side:** two tickets, the steps of TDD that build on each other, two writers in one working tree or git index, anything on the development database.
- **A failure under load** is run again alone before it is called a bug or chance. It is reported either way, with both results.

### Outcomes, and a look from outside

What must never happen is written as an outcome for people, not as the mechanism that prevents it. The mechanism can work and the outcome still happen. The five critical outcomes:

1. **Sent twice:** What the marketer wanted once, a person gets once, however often a brief, an approval or a send is repeated.
2. **Too fast:** A channel never gets more than 100 messages in a second, whatever the number of workers.
3. **No permission:** Nobody gets a message on a channel they do not permit at the moment of sending.
4. **Steered:** Neither the output of the LLM nor a text in a brief reaches SQL unchecked or changes what the system may do.
5. **Wrong people:** Nobody outside the audience the marketer approved gets the message, and no brief gets the conditions, text or people of another.

- **Look from outside, before the test scope:** A subagent with a clean context (Sonnet 5.6) gets only `docs/case.md` without the user's notes, two or three sentences on what the ticket builds, and the five outcomes plus "the marketer sees something untrue, loses work or pays for something needless". It gets none of our decisions, scope, design or code. It asks of every action that changes something: twice in a row, at the same time, the answer lost and done again, from another tab, cut off in the middle, on stale data. It follows each path across tickets to the person who gets the message and answers with at most 12 paths.
- **One round of prototypes, before the code:** Two processes, a clock that jumps, a slow commit and a process that dies are tried with a short prototype, all in one round.
- **Every path is settled in the ticket file**, under `## Paths`: a row of the test scope, or the line of code or constraint that closes it, or a question to the user.
- **A gap is tested, not offered for acceptance.** A case without a test that can lead to a critical outcome gets its test before the presentation; it is never proposed as a known limit. Any other gap reaches the user only after a test was tried, with what stood in the way and what it would cost. "Rare" and "something similar is tested" are no reasons. Gaps are ordered by what the person who gets the message would experience, not by how likely they are.
- **A label needs an experiment.** Until a case has been run, it is called `UNTRIED: possible hole`, never a limit, a gap, an edge case, rare or low. Four things follow:
  - "Hard to test" is a claim to check: the attempt is made, for at most 15 minutes, and the row says what was run and what came out in numbers. A reason taken over from a subagent counts as untried until the main session has run it.
  - An outcome is read in its widest wording. A narrower sentence elsewhere ("requests received" for "messages") does not make a case harmless; the difference between the two is itself a finding.
  - What breaks a critical outcome in the experiment is called a hole in the first sentence about it, with its number, and is fixed before the presentation. It is not offered as a question.
  - The words stay the same when a case turns out worse than reported: the user is told what was said before and that it was wrong.
- **The matrix finds what nobody thought of.** From 09 on every ticket that changes something has a table `## Matrix`, filled with the test scope and again in review. Rows: every action, with the endpoints and the writing statements it consists of in backticks (`POST /messages`, `INSERT INTO messages`). Columns, always these: Twice, At once, Answer lost, Cut off, Slow database (between any two steps), Restart, Clock moved, Stale data, At the limit. A cell names a test, or `tried:` with what came out in numbers, or `none:` with the reason why it cannot happen. An empty cell is a case to try, not one to explain away.
- **`.githooks/ticket-check` stops the merge** of a ticket whose "Not covered" has a row without a trial or something untried, or whose matrix lacks an endpoint or writing statement that the branch adds, has an unfilled cell or names a test that does not exist. It cannot see whether what is written is true: the main session runs again what a cell claims, and the user reads.
- **The evaluators have no API key.** A ticket with a screen is also tried with the mock and with briefs that are not among its examples.
- **Only the user accepts a risk.** The main session does not call a path harmless. It writes the final effect on the marketer and on the person who gets the message; "not in this ticket" names the ticket that closes it and adds the criterion there.
- **Before the code the user gets one screen:** at most 5 of the most serious paths, told as events, how each is closed, and the questions. The table of the test scope stays in the file.
- **Subagents** get the outcomes to protect together with their rows, and must report every path to such an outcome they see, also outside their task.

### Comments are not evidence

It holds for every main session and subagent, and is part of every prompt that asks for a review, a check or a change.

- A comment, a test name or a document says what someone intended. What the code does is read from the statements themselves, followed to where a value is used, or seen by running it.
- A review names as its evidence the line of the statement, never the line of a comment. "The comment says so" is not a finding and not an approval.
- A comment that disagrees with the code is a finding of its own, whichever of the two is wrong.

### Test report

The user reviews tests before code and must see what is covered, and what is not, without opening a test file and without reading a wall of text.

**In the conversation** (Turkish, fits on one screen):

1. **Not covered**, first: every case without a test, one line each: the case, what the marketer and the person who gets the message would experience in the end, what was tried and what came out (or `UNTRIED: possible hole`, and those rows come first), why it has no test. In two groups, in this order: first what is really not tested and nothing will close, which is where the user looks closely; then what another ticket or a proposed fix closes, each with where and how. This list is never shortened or summed up. A case covered in one layer only (the rule, but not the mock or the screen) belongs here.
2. **Covered:** one row per behavior, at most about 12 rows, a short sentence per cell: the case and its expected result, in concrete words ("a brief with a cart condition but no time is refused", not "invalid input"); the fault that breaks the test; the criterion; `file:line`. Similar cases share a row with their count ("all 81 provinces").
3. One line with the results of `make test` and `make test-mutation`, and the link to the full table.

**In the ticket file**, under `## Test report`: the full table, one row per test, with the same columns and how the fault is known: seen in the red run, seen with a planted fault, or **not tried**. For the critical outcomes "not tried" is not accepted.

- **Where the cases come from:** Before reading the tests, the main session writes the cases down from the criteria: for every input missing, empty, at and beyond its limits, of the wrong kind, repeated, at the same time, and combined with the others. Then it looks for the test of each. A case without a test gets one or goes to "Not covered".
- **Subagents:** Every prompt for a subagent that writes or checks tests names this section and asks for the full table and "Not covered". A report that says only that the tests pass is sent back.
- **Checking:** The main session opens every test named in the report and compares it with its row.

### TDD

It holds for every session and subagent throughout development. Only the user decides on exceptions.

1. **Scope first:** After the look from outside and before the code, a list of tests is written in the ticket file under `## Test scope`: which case, the expected result, the requirement it rests on. The rows are grouped by behavior (see "Commits"). No test or production code is written until the user approves. The expected result comes from the requirement, not from the output of the code. Every acceptance criterion has a test that goes through the code the running process uses, `main.go` included; what can only be checked by hand is named in the scope.
2. **Red:** For every behavior (see "Commits") the tests are written first, run, and each is seen to fail for the expected reason (an assertion, not a compile error). The tests of one behavior are one `test:` commit. A stub without behavior that they need to compile goes into the same commit, named in a line `Stub: <what>`.
3. **Green:** Just enough code is written to pass these tests, in one `feat:` or `fix:` commit that names the commit of the failing tests: `Red-Test: <hash>`. Then comes the next behavior.
4. **Expectations are locked:** If the code does not pass the test, the code is fixed. If the test is thought to be wrong, it is not changed; work stops and the requirement, the expected and the actual result are shown to the user. If the user approves, the test changes in a separate commit with the line `Test-Change-Approved: <reason>`.
5. **Pinning test:** A test that protects existing correct behavior passes from the start. The report says so, and shows that the test fails when the code is broken on purpose.
6. **Verification:** The main session runs the `Red-Test` commits in a separate copy to see that the tests really fail, and lists every `Test-Change-Approved` line in the presentation.

`.githooks/commit-msg` enforces the commit order of 2-4, the ticket branches (see "Commits") and, at the merge, `ticket-check`; `.claude/hooks/tdd-guard.sh` keeps Claude from bypassing it and from rewriting the history. The git hook turns itself on when a Claude Code session opens; by hand: `git config core.hooksPath .githooks`. The hook's test: `.githooks/test.sh`. The hook cannot know whether a test really failed or an approval was really given; step 6 checks that.

**Sufficient coverage:** The test scope is not built around a single example brief. Finite lists (fields, operators, states) are not sampled; all of them are tried. Work that changes the segment rule code, and 05, 10, 12 and 15, also extend the mutation list; the ticket is not presented to the user while any fault goes uncaught.

**When the mutation list runs:** Not after each behavior.

- The list of the changed package (`PKG=`) once, when all behaviors are done, before the review.
- The whole list once, after every decision is closed, before the presentation, which names the commit it ran on. If anything but documents and `caught.tsv` changes afterwards, it runs again.

### Recording decisions and changes of direction

- When the user rejects an AI proposal, accepts one with a reason, finds an error in review or changes direction, it is written to the right record: technical and process decisions to `DECISIONS.md`, review findings specific to a ticket to the ticket's `## Comments` section.
- The record says what the AI proposed or did, what the user rejected, changed or accepted and for what reason, and what came of it (with the commit, if any). In `DECISIONS.md` this is the "User ..." line at the end of the decision.
- Who did what is written as it happened: an error found by the AI is not credited to the user, nor the other way round; an accepted proposal is not shown as an objection. No reason is added that the user did not give; if the user only said "fine", no line is written.
- The record is written in the turn the steering arrives and goes in with the next document commit (see "Commits"). If the final form of the decision awaits approval, it goes to the ticket's `## Comments` first and to `DECISIONS.md` once approved. Before writing, the user's message is read again and the record is checked for the reason they gave. The reply ends with a line `Recorded: <what was written, where>`, in the language of the conversation; if there is nothing to record, there is no line.

### Commits

From ticket 04 on. Up to 03 everything was committed on `main` directly.

- **Small and meaningful:** A commit is one step of the ticket whose subject makes sense on its own to someone reading the history. It is neither a step of the typing (a line corrected, a file at a time) nor several steps at once.
- **A behavior** is what a user or a caller of the code would name: "count cart additions", not its acceptance, limits, description and query one by one. It takes two commits: its tests with the stub they need (`test:`), then its code (`feat:` or `fix:`). Only then does the next behavior start.
- **Size:** More than about 400 lines of tests, or of code, are a sign of two behaviors: split along what a caller would name, never into fragments. Lock files, generated and copied files (skills, `ai-sessions/`) do not count.
- **Plan:** The test scope lists the behaviors, not a number of commits. Commits of their own are also: a refactoring, a dependency, pinning tests, the mutation list, and two for each review finding that changes behavior. Above 10 behaviors the main session proposes splitting the ticket. A commit outside the list is explained in the presentation.
- **Documents** take two commits per ticket: when the scope is approved, and when the ticket is closed (README, decisions, review record, handoff, draft of the next ticket). What is written in between waits in the working tree, but never past the end of a session. Numbers and facts are checked before the commit, not corrected by the next one.
- **Branch:** Each ticket has its own branch, `ticket/NN`, made from `main`; all its commits go there. After the user has approved the ticket and the closing document commit is in, it enters `main` with `git merge --no-ff ticket/NN -m "ticket NN: <what works now>"`. Tests and code are never committed on `main` directly.
- **Reading:** `git log --first-parent --oneline main` shows one line per ticket, `git log --oneline <merge>^1..<merge>^2` its steps.
- **Do not touch history:** no squash, rebase, amend, fast-forward of `main` or force push. A mistake is fixed with a new commit.

### ai-sessions/

- The raw `.jsonl` files of all Claude Code sessions of this project are kept here. Source: the directory of this project under `~/.claude/projects/`.
- Subagent records are included: the `.jsonl` files under `<session>/subagents/` in the same directory. In the copy, the file name shows which session they belong to.
- Copy only when the user says "save" ("kaydet").
- No summarizing, rewriting or deleting of conversation. Mask only: personal data such as emails and names, the user name in local paths (`/Users/<user name>` and `-Users-<user name>-`), API keys and tokens.
- Every line must still be valid JSON after masking; verify before committing.
- File names start with a timestamp and sort chronologically.
- The file of an open session is still being written. At every "save", remind the user that the last copy must be taken after the session has ended.
