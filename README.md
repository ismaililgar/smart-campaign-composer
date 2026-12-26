# Smart Campaign Composer

A marketer describes a campaign in natural language. The system turns it into a target audience and SMS and email content with Claude, submits both for approval, sends the messages through a queue and shows the progress live. All recipients are fake, and messages go to a mock provider only.

## Status

In development, one ticket at a time (`.scratch/campaign-composer/issues/`).

**Works today**

- One command starts PostgreSQL, the API and the web app, with 5,000 fake people.
- Requests use a database role that can only read. Fake people are added only where `SEED_PEOPLE=true` asks for them.
- `make audit` checks the Go and npm packages for known vulnerabilities.
- The start page shows the number of people.
- The segment rule: nested AND/OR conditions over nine fields, with validation, a Turkish description and a count per channel that respects permissions. It has no screen or endpoint yet; the tests exercise it.

**Not built yet:** everything from the brief onwards: Claude and its mock, content, approval, sending, dashboard and metrics.

## Setup

Docker and `make` are all you need. No `.env` file and no API key are required.

```sh
docker compose up --build
```

Open http://127.0.0.1:8080. `docker compose down` stops the app and keeps the data; `docker compose down -v` deletes the data too.

An installation made before the database role existed needs nothing more than `docker compose up --build`: the role is added and the data stays as it is.

`compose.yaml` sets what `api` reads from its environment:

| Setting | Meaning |
|---|---|
| `DATABASE_URL` | Serves requests. The user must be `campaign_app`; on startup `api` gives that role the password written here. |
| `MIGRATION_DATABASE_URL` | The owner of the database. Used for the migrations and the seed, closed before the server listens. |
| `SEED_PEOPLE` | `true` adds the 5,000 fake people to a database that has nobody; `false` or empty adds none. Anything else stops the startup. |

## Tests

```sh
make test            # type check, Vue tests, go vet, Go tests with a real PostgreSQL
make test-mutation   # plants faults in the segment rule and fails if the tests miss one
make audit           # govulncheck and npm audit; needs the network
```

All run in Docker, remove what they create and leave the development database alone. `make audit` is not part of `make test` because its result changes as vulnerabilities are published. It fails on a Go vulnerability the code reaches, on an npm finding from "high" up, and when it cannot ask.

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
- **Database users.** `api` still holds the owner's password in its environment: the read-only role stops SQL injection and mistakes in our queries, not someone who controls the whole process. The owner `app` stays a superuser, because the user a volume was created with cannot be demoted. The passwords in `compose.yaml` are for local development; the database publishes no port.
- **Seed data.** On the day of installation there are no events, and the dates do not move forward later.
- **Base images.** Images are not scanned regularly and `make audit` leaves them out; they are looked at before delivery. The findings known on 2026-12-27 are assessed in `DECISIONS.md`.
- **Packages.** The npm test tools have 5 moderate findings. Go has no setting that refuses a new release, so its age is only a rule.
- **Scale.** Built for 5,000 people. The example brief is counted in 0.2 s among 1,000,000 people, but a rule with 20 spending conditions takes 0.2 s among 5,000, 7 s among 100,000 and over a minute among 1,000,000.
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
