# Smart Campaign Composer

A marketer describes a campaign in natural language. The system turns it into a target audience and SMS and email content with Claude, submits both for approval, sends the messages through a queue and shows the progress live. All recipients are fake, and messages go to a mock provider only.

## Status

In development, one ticket at a time (`.scratch/campaign-composer/issues/`).

**Works today**

- One command starts PostgreSQL, the API and the web app, with 5,000 fake people.
- The start page shows the number of people.
- The segment rule: nested AND/OR conditions over nine fields, with validation, a Turkish description and a count per channel that respects permissions. It has no screen or endpoint yet; the tests exercise it.

**Not built yet:** everything from the brief onwards: Claude and its mock, content, approval, sending, dashboard and metrics.

## Setup

Docker and `make` are all you need. No `.env` file and no API key are required.

```sh
docker compose up --build
```

Open http://127.0.0.1:8080. `docker compose down` stops the app and keeps the data; `docker compose down -v` deletes the data too.

## Tests

```sh
make test            # type check, Vue tests, go vet, Go tests with a real PostgreSQL
make test-mutation   # plants faults in the segment rule and fails if the tests miss one
```

Both run in Docker, remove what they create and leave the development database alone.

## Architecture

```
browser ── Vue app ──> api (Go, net/http) ──> PostgreSQL
                        │
                        ├─ internal/httpapi   endpoints, health checks, built web app
                        ├─ internal/segment   segment rule; knows nothing of HTTP, SQL or Claude
                        ├─ internal/db        migrations, queries, segment rule to SQL
                        ├─ internal/person    rules for a person
                        ├─ internal/calendar  calendar day in Türkiye
                        └─ internal/seed      5,000 fake people
```

- **The rule never becomes SQL text.** It is validated against closed lists of fields and operators, and its values reach the database only as query parameters.
- **Permission is not part of the rule.** The backend applies it to every count, so no rule can widen it.
- **Planned:** separate `worker` (two copies) and `mock-provider` processes, with the queue as a table in PostgreSQL.

## Known limitations

- **No login.** A single marketer is assumed and the port is open to this computer only. Real use needs authorization.
- **Database user.** `api` connects to PostgreSQL as a superuser (ticket 21).
- **Seed data.** `api` adds the fake people to any database whose people table is empty (ticket 21). On the day of installation there are no events, and the dates do not move forward later.
- **Base images.** A scan on 2026-12-26 found high or critical vulnerabilities in the `alpine` and `postgres` images; they have not been assessed one by one (ticket 21). Go packages and the npm packages of the running app had no known vulnerabilities; the test tools have 5 moderate findings.
- **Scale.** Built for 5,000 people. The example brief is counted in 0.2 s among 1,000,000 people, but a rule with 20 spending conditions takes 1.5 s among 5,000 and 8 s among 100,000.
- **Segment.** The marketer cannot edit the rule, only change the brief. Cart records have no product or quantity.
- **Names.** Only Latin letters are accepted in first and last names.

Reasons and measurements are in `DECISIONS.md`.

## Where to find things

| File | Content |
|---|---|
| `DECISIONS.md`, `docs/adr/` | What we chose, the alternatives and why |
| `GLOSSARY.md` | The terms used in the code and the documents |
| `CLAUDE.md` | Commands, structure, code rules and the way of working, for developers and agents |
| `.scratch/campaign-composer/issues/` | Tickets with criteria, test scope and review records |
| `ai-sessions/` | Raw records of the AI sessions |

The code and documents are in English; the screen is in Turkish, the marketer's language.
