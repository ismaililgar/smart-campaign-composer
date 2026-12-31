# CLAUDE.md

## Commands

The host needs only Docker and `make`; Go and Node run in containers.

| Command | What it does |
|---|---|
| `docker compose up --build` | Starts PostgreSQL, `mock-provider`, `api` and two `worker`s: http://127.0.0.1:8080. `--build` is needed after a code change. |
| `docker compose down` | Stops them and keeps the data; with `-v` the data goes too and the next start generates the seed again for that day. |
| `make test` | Vue type check and tests, `go vet`, Go tests with the race detector and a real PostgreSQL, the browser test. Does not touch the development database. |
| `make test-chaos` | The chaos test with 10 new seeds; `SEEDS=30` for more, `SEED=7` for one. `make test` runs it with one fixed seed. |
| `make audit` | `govulncheck` and `npm audit` (from "high" up). Needs the network, so it is not part of `make test`. |
| `make eval` | Runs the 25 briefs. With a key in `.env` it shows the cost and sends nothing; `SPEND=yes` runs it with Claude and costs money, so the user is asked before every run; `MOCK=1` takes the mock, `BRIEFS=unseen` the 20 briefs that prompt and checks are never fitted to. Results go to `eval/results/`. |
| `make test-mutation` | Plants faults one at a time; fails if the tests miss one or a line of the list no longer matches the code. `PKG=internal/provider` plants only those of that package. `tools/mutation/caught.tsv` is written by the run and committed; `CAUGHT ONLY SOMETIMES` names a test that did not fail twice. |

## Structure

```
cmd/                api: migrations (+ seed if asked) as the owner, HTTP as campaign_app; worker: sends as campaign_worker; mock-provider
internal/person/    names and the 81 provinces; persontest/ has the examples shared by Go and the database
internal/calendar/  calendar day in Türkiye
internal/visible/   whether a text shows anything
internal/segment/   segment rule: tree, validation, Turkish description (knows nothing of Claude, HTTP or the database)
internal/llm/       interface to a language model; mockllm/ is the mock
internal/composer/  brief to segment rule: prompt, tools, loop (knows neither HTTP nor SQL)
internal/content/   what a text may hold, its variables and warnings (pure: neither HTTP nor SQL)
internal/eval/      the 25 briefs, the special people and what is measured; cmd/eval runs it
internal/claude/    Claude behind internal/llm; the only package that knows the SDK
internal/seed/      generates 5,000 fake people from a reference day
internal/db/        migrations/*.sql, queries, SQL from the rule; dbtest/ gives tests a database
internal/sending/   one message from the queue to the provider
internal/chaos/     the chaos test: the real processes under errors, against the records of the provider
internal/provider/  the mock SMS and email provider, its own migrations (knows nothing of campaigns)
internal/httpapi/   JSON endpoints, preparation in the background, the built Vue app
web/                Vue 3 + TypeScript + Vite + Vue Router
e2e/                the browser test (Playwright): the real processes with the mock LLM; the screenshot of a failure goes to e2e/results/
tools/mutation/     the list of faults to plant and its runner
```

## Code rules

- Everything in the repository is written in English: code, comments, documents, tickets, hook messages, commits. Only what the marketer sees is Turkish: screen texts, API error messages shown on screen, campaign content. Terms come from `GLOSSARY.md`.
- Backend: `net/http`, `pgx`, hand-written SQL; no web framework and no ORM. No state or component library in the frontend.
- A new package or base image is not added without the checks in `DECISIONS.md`, "Third-party packages and images", and a recorded reason. Versions are pinned exactly.
- The rule for first and last names and the list of provinces exist both in Go (`internal/person`) and in a migration; both change together.
- An applied migration file is never changed; a new numbered file is added.
- Requests run as `campaign_app`, the workers as `campaign_worker`. Every migration grants each role what it needs of its new tables; `appRights` in `internal/db/role_test.go` lists every table, and `worker_role_test.go` the rights of the worker.
- An npm version is at least 7 days old when it is taken, and no install script runs (`web/.npmrc`). The same age is the rule for Go modules.
- Money is kept as `bigint` hundredths of a lira. Comments and documents call them cents; identifiers use `kurus`.
- The fingerprint of the seed output is pinned in `internal/seed/fingerprint_test.go`: the value is updated only when the data is changed on purpose, with the user's approval and in the `test:` commit before the generator (see TDD).
- Database tests open their own empty database with `dbtest.New`; without a server they fail instead of being skipped. A test that logs in as `campaign_app` or changes its password is named `TestLogin...`: the role belongs to the whole server, so `make test-mutation` leaves it out. It calls `dbtest.LockAppRole` first, or `dbtest.ShareAppRole` if it uses the password of `environment` in `cmd/api` and may run beside others that do.

## Agent skills

- Issue tracker: markdown files under `.scratch/<feature>/issues/`, committed. See `docs/agents/issue-tracker.md`.
- Domain docs: `GLOSSARY.md`, `DECISIONS.md` and `docs/adr/`. See `docs/agents/domain.md`.

## Working rules

**Critical** means what touches sending, the limit, permission or the safety of the LLM: 12 (with 16), 04, and those parts of 06 and 07. Everything else is **plain**.

### How a ticket is carried out

| | Critical | Plain |
|---|---|---|
| Sessions | one main session (Opus 5.6) per ticket | a session each for 07 and 20, 13 and 19 share one |
| Who writes | two subagents (Sonnet 5.6, `model: sonnet`): one the tests, without seeing an implementation, the other the code; it may not change the tests | the session itself, no subagents that write code |
| Before the code | look from outside, prototypes, `## Paths`, `## Matrix`, test scope | test scope |
| Review | whole diff, planted faults, blind check | whole diff once |
| Test report | full table in the ticket file | the short form in the ticket file |

A critical part of a plain ticket follows the critical column.

1. **Selection:** by `DECISIONS.md`, "Scope and order until the delivery"; one ticket at a time.
2. **Scope:** gaps and questions go to the user together, each question with a proposed answer that was tried, or with a word that it was not. Nothing is written before the user approves the scope, and the design if the ticket has one.
3. **Implementation:** by the `tdd` skill and "TDD" below. What the documents do not answer, changes behavior or leaves the design is asked, not guessed. If the two subagents disagree on a requirement, the user decides.
4. **Agent review:** the main session trusts no report. It reads the whole diff, runs `make test` itself and checks every criterion and the TDD order; problems are fixed before the user sees the ticket. For critical work also:
   - **Planted faults** of its own where `make test-mutation` does not reach: order of work, limits, rights, what the parts hand to each other. The chaos test and the eval have to notice them too. An uncaught fault gets a test.
   - **Blind check:** a subagent with a clean context writes tests from the approved scope, the design, `DECISIONS.md`, `GLOSSARY.md` and the exported signatures. It sees neither code nor tests and works in a copy outside the repository. The main session reproduces each failure. Only tests that protect something new enter. The chaos test needs none.
   - In 20, though plain, a subagent with a clean context installs the project with the README alone.
5. **Presentation:** first the test report; then, for a critical outcome, the lines to read closely as `file:line`, each with what goes wrong if it is wrong; then briefly what was done, how to try it, what review found, decisions, doubts, every `Test-Change-Approved`, estimated and actual time.
6. **Closing:** after the user's approval the ticket becomes `done`, with a `## Handoff` of at most 15 lines (only what is written nowhere else; its first line, "Next", names the next session and the order of those after it), and the branch is merged. The user gets the starting prompt of the next session, which begins with that handoff. An older `## Draft` is checked against the code and replaced by the scope.

**Subagents:** A subagent does 2-3 behaviors and ends with its report; it does not stay open to wait, and a follow-up goes to a fresh one with a short brief. Its prompt names the outcomes to protect, "Test report" and "Comments are not evidence", and it reports every path to such an outcome it sees, also outside its task. Reports are short; long output goes to a file. Trying a screen in the browser is given to one, which answers in words.

**Documents:** `DECISIONS.md` and ticket files are read by section, not whole. Every ticket updates `README.md`: what works, how to try it, known limitations.

**Time:** every ticket has an estimate and gets the actual time. At 130% the work stops and the user gets what is left with a proposal of what to cut. `.claude/hooks/ticket-time.sh` reminds of it. After the approval of the scope only what protects a critical outcome is added. Changes of the process get their own session of at most 45 minutes.

**Context:** the main session measures its own context after every behavior, without being asked: input plus cache tokens of the last `usage` in its `.jsonl` under `~/.claude/projects/`. Above 250,000, or after an automatic summary, it proposes a handover at the next clean point: everything committed, no subagent running, `## State` of the ticket up to date, and the starting prompt of the next session.

### Use the machine

- Independent work runs at the same time, long runs in the background.
- Each run has its own copy of the code if files change, and its own compose project (`docker compose -p <name> -f compose.test.yaml`).
- Two processors and 2 GiB stay free. Time measurements, tests of the limit and the mutation list run without other heavy load.
- Never side by side: two writers in one working tree, anything on the development database.
- A failure under load is run again alone; both results are reported.

### Outcomes, and a look from outside

The five critical outcomes:

1. **Sent twice:** What the marketer wanted once, a person gets once, however often a brief, an approval or a send is repeated.
2. **Too fast:** A channel never gets more than 100 messages in a second, whatever the number of workers.
3. **No permission:** Nobody gets a message on a channel they do not permit at the moment of sending.
4. **Steered:** Neither the output of the LLM nor a text in a brief reaches SQL unchecked or changes what the system may do.
5. **Wrong people:** Nobody outside the audience the marketer approved gets the message, and no brief gets the conditions, text or people of another.

For every ticket:

- **A label needs an experiment.** Until a case was run it is `UNTRIED: possible hole`, never a limit, an edge case, rare or low. "Hard to test" is tried for 15 minutes first. The row says what was run, with numbers; the main session runs again what a subagent claims.
- **A hole is fixed, not offered.** What breaks a critical outcome, read in its widest wording, is called a hole in the first sentence, with its number, and gets its test and fix before the presentation. The only exception is what the user let wait: it stands under "After Wednesday" in its ticket, as a hole. A case that turns out worse than reported is corrected openly.
- **A refusal by the other side is our failure.** In a trial or test of a critical outcome the protection of the other side is switched off, or each of its refusals (429) counts as a hole. The bound holds for what arrives and for what the other side accepts with its protection off. `.claude/hooks/refusal-reminder.sh` reminds when an output shows a refusal.
- **Only the user accepts a risk.** The main session calls no path harmless. "Not in this ticket" names the ticket that closes it and adds the criterion there.
- **The evaluators have no API key:** a screen is also tried with the mock and with briefs that are not among its examples.

For critical work, before the code:

- **Look from outside:** a subagent with a clean context gets only the text of the case (`docs/case.md`, kept locally and ignored by git) without the user's notes, what the ticket builds in two or three sentences, the five outcomes and "the marketer sees something untrue, loses work or pays for something needless". Of every action that changes something it asks: twice, at the same time, the answer lost and done again, from another tab, cut off in the middle, on stale data. It answers with at most 12 paths.
- **One round of prototypes:** two processes, a clock that jumps, a slow commit, a process that dies, a network that stands still.
- **`## Paths`** settles every path: a row of the test scope, the line or constraint that closes it, or a question.
- **`## Matrix`:** rows are the actions, with their endpoints and writing statements in backticks (`POST /messages`, `INSERT INTO messages`); columns: Action, Twice, At once, Answer lost, Cut off, Slow database, Restart, Clock moved, Stale data, At the limit. A cell names a test, `tried:` with numbers, or `none:` with the reason why it cannot happen.
- **The user gets one screen:** at most 5 of the most serious paths as events, how each is closed, and the questions.

`.githooks/ticket-check` stops the merge of any ticket with something untried under "Not covered", or whose branch adds an endpoint or writing statement without a filled row in the matrix. A plain ticket fills only those rows.

### Comments are not evidence

What the code does is read from its statements or seen by running it, never from a comment, a test name or a document. A comment that disagrees with the code is a finding.

### Test report

The user reviews tests before code. In the conversation, in Turkish, on one screen:

1. **Not covered**, first and never shortened: every case without a test, or covered in one layer only: what the marketer and the person who gets the message would experience, what was tried and what came out, why it has no test. Untried ones first, then what nothing will close, then what another ticket closes.
2. **Covered:** one row per behavior, at most about 12: the case and its result in concrete words ("a brief with a cart condition but no time is refused"), the fault that breaks the test, the criterion, `file:line`.
3. The results of `make test` and `make test-mutation`.

- The ticket file has it under `## Test report`; its table of "Not covered" has a column `Tried`. For critical work it has one row per test and how the fault is known: red run or planted fault; "not tried" is not accepted.
- The main session writes the cases down from the criteria before it reads the tests: every input missing, empty, at and beyond its limits, of the wrong kind, repeated, at the same time, combined. It compares every test named with its row.

### TDD

Only the user decides on exceptions.

1. **Scope first:** `## Test scope` in the ticket file lists case, expected result and requirement, grouped by behavior. The expected result comes from the requirement, not from the code. Every criterion has a test through the code the running process uses, `main.go` included; what is checked by hand is named.
2. **Red:** the tests of a behavior are seen to fail on an assertion, not on compiling. One `test:` commit, with the stub they need named in a line `Stub: <what>`.
3. **Green:** just enough code, in one `feat:` or `fix:` commit with `Red-Test: <hash>`.
4. **Expectations are locked:** if a test seems wrong, work stops and the user sees the requirement, the expected and the actual result. An approved change is a commit of its own with `Test-Change-Approved: <reason>`.
5. **Pinning test:** passes from the start; the report says so and shows that it fails when the code is broken on purpose.
6. **Verification:** the main session runs the `Red-Test` commits in a copy and sees them fail.

`.githooks/commit-msg` enforces 2-4 and the branches (test: `.githooks/test.sh`); `.claude/hooks/tdd-guard.sh` keeps Claude from bypassing it and from rewriting history.

Finite lists (fields, operators, states) are tried in full, not sampled. Changes of the segment rule and 12 extend the mutation list. The list of the package (`PKG=`) runs once before the review, the whole list once before the presentation, and again if anything but documents and `caught.tsv` changes. No ticket is presented with an uncaught fault.

### Recording decisions and changes of direction

- When the user rejects a proposal, accepts one with a reason, finds an error or changes direction, it is recorded in the same turn: decisions in `DECISIONS.md` (a "User ..." line at the end of the decision), findings of a ticket in its `## Comments`. It says what the AI proposed, what the user decided and why.
- Who did what is written as it happened, without a reason the user did not give. For a mere "fine" nothing is written.
- The reply ends with `Recorded: <what, where>`, if there was something to record.

### Commits

- **A behavior** is what a user or a caller would name. It takes two commits, tests and code; more than about 400 lines of either is a sign of two behaviors. Above 10 behaviors the main session proposes splitting the ticket.
- **Documents** take two commits per ticket, at the approval of the scope and at the closing. Nothing stays uncommitted past the end of a session.
- **Branch:** `ticket/NN` from `main`; it enters with `git merge --no-ff ticket/NN -m "ticket NN: <what works now>"` after the approval. Tests and code are never committed on `main` directly.
- **History stays:** no squash, rebase, amend, fast-forward of `main` or force push. A mistake is fixed with a new commit.

### ai-sessions/

- Raw `.jsonl` files of all sessions of this project, from its directory under `~/.claude/projects/`, with those under `<session>/subagents/`; the file name shows the session and starts with a timestamp.
- Copied only when the user says "save" ("kaydet"). Nothing is summarized, rewritten or deleted. Masked are only personal data (emails, names), the user name in paths (`/Users/<user name>`, `-Users-<user name>-`), API keys and tokens. Every line is still valid JSON; verified before the commit.
- At every "save" the user is reminded that the last copy is taken after the session has ended.
