# Smart Campaign Composer

A marketer describes a campaign in natural language. The system turns it into a target audience and SMS and email content with Claude, submits both for approval, sends the messages through a queue and shows the progress live. All recipients are fake, and messages go to a mock provider only.

## Status

In development, one ticket at a time (`.scratch/campaign-composer/issues/`).

**Works today**

- One command starts PostgreSQL, the API and the web app, with 5,000 fake people.
- The marketer writes a brief, and the segment is prepared in the background: it is finished even if the browser is closed. The campaign page shows the brief, the conditions in Turkish and the numbers of selected and reachable people per channel. It warns when everyone is covered and says when nobody is.
- A mock LLM reads the brief, and the screen says so. It knows city, days, cart, purchase, number of orders, spending, discount rate, links and discount codes. If it does not understand every word that matters, it proposes no segment and shows example briefs.
- The start page lists the campaigns with their states. One that was cut off or did not succeed can be tried again.
- A brief sent again because its answer was lost, or sent twice at once, gives one campaign: the page sends a key (`Idempotency-Key`) with each brief. If sending fails, the list is read again.
- Requests from other websites, briefs that are empty, broken or longer than 2,000 characters, and bodies above 16 KB are refused before the LLM is called. Counting people ends after 5 seconds. A question or a reason of the LLM that is empty, broken or longer than 1,000 characters goes back to it.
- Once the segment is ready, the SMS and the email are written in the background, by the mock from one fixed text per channel. Its numbers, links and codes are looked for in the brief; a text with others is not stored. A bad answer is asked for once more. What the check cannot judge, such as "ücretsiz" and "bizden", a number that only describes the audience, or one that comes only from a word such as "altı" in "500 TL altı", is shown as a warning.
- The marketer can have the text produced again and turn a channel off. If producing fails, the earlier text stays.
- The approval names the text and the recipient list the marketer saw. If either has changed, or a text is too long for somebody, nothing is approved and the page shows the present state. If a campaign with the same brief or the same segment is already approved, a separate confirmation is needed.
- An approval puts one message per person and permitted channel into the queue, all or none. The same approval sent again gives the first result. An approved campaign cannot be changed.
- A mock provider for SMS and email runs beside the app. It delivers an idempotency key once, also after a restart, lets at most 100 messages of a channel pass in any second, and errs as a real one might. Nothing sends to it yet.
- Requests use a database role with only the rights the app needs. Fake people are added only where `SEED_PEOPLE=true` asks for them.
- `make audit` checks the Go and npm packages for known vulnerabilities.
- The segment rule: nested AND/OR conditions over nine fields, with validation, a Turkish description and a count per channel that respects permissions. The mock uses only a part of it; the tests exercise the rest.

**Not built yet:** answering a question of the LLM, Claude itself (an API key has no effect), editing the text, the workers that send (approved messages wait in the queue), dashboard and metrics.

## Setup

Docker and `make` are all you need. No `.env` file and no API key are required.

```sh
docker compose up --build
```

Open http://127.0.0.1:8080. `docker compose down` stops the app and keeps the data; `docker compose down -v` deletes the data too.

An older installation needs nothing more than `docker compose up --build`: missing roles and the database of the provider are added, and the data stays as it is.

`compose.yaml` sets what `api` reads from its environment:

| Setting | Meaning |
|---|---|
| `DATABASE_URL` | Serves requests. The user must be `campaign_app`; on startup `api` gives that role the password written here. |
| `MIGRATION_DATABASE_URL` | The owner of the database. Used for the migrations and the seed, closed before the server listens. |
| `SEED_PEOPLE` | `true` adds the 5,000 fake people to a database that has nobody; `false` or empty adds none. Anything else stops the startup. |

`mock-provider` reads these; the rates can be set in the shell before `docker compose up`:

| Setting | Meaning |
|---|---|
| `PROVIDER_DATABASE_URL` | The provider's own database and role, made at its start if they are missing. |
| `PROVIDER_OWNER_DATABASE_URL` | The owner who makes them, closed before the server listens. |
| `PROVIDER_TEMPORARY_ERROR_PERCENT`, `PROVIDER_DELAY_PERCENT`, `PROVIDER_PERMANENT_ERROR_PERCENT`, `PROVIDER_DROPPED_PERCENT`, `PROVIDER_RATE_LIMIT_PERCENT` | How many of 100 requests get a 503, a late answer, a permanent refusal, no answer although accepted, a 429. Defaults: 5, 3, 1, 1, 0.2. Together at most 100: to set one to 100, set the others to 0. |
| `PROVIDER_DELAY` | How late a late answer is; `2s` by default. |

## Try it

Paste one of these into the start page:

| Brief | What happens |
|---|---|
| `Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.` | A segment with three conditions |
| `Herkese %10 indirim gönder.` | The warning that everyone is covered |
| `Van'da yaşayan ve en az 900000 sipariş veren müşterilere` | The notice that nobody matches |
| `Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.` | A question, because "alışveriş yapmayan" has several meanings. It cannot be answered yet |
| `İstanbul'daki kadın kullanıcılara indirim gönder` | Not understood; example briefs are shown |

To try the approval, take the first or second brief, press "Onayla" and look at the numbers. Then write "İstanbul'da yaşayan müşterilere %20 indirim gönder" and "İstanbul'da yaşayan müşterilere %10 indirim gönder" and approve both: the second asks for the separate confirmation. A brief with a link and a code: "Bursa'da yaşayan ve son 45 günde alışveriş yapan müşterilere YAZ25 koduyla %25 indirim gönder. shop.com.tr/yaz".

The provider has no published port. To hand it a message, twice for the same answer:

```sh
docker compose exec mock-provider wget -q -O - --header Content-Type:application/json \
  --post-data '{"key":"try:1:sms","channel":"sms","address":"+905550000001","body":"Merhaba"}' http://127.0.0.1:8080/messages
docker compose exec mock-provider wget -q -O - http://127.0.0.1:8080/messages/try:1:sms
docker compose exec postgres psql -U app -d mock_provider -c 'SELECT * FROM requests'
```

About one request in ten meets one of the errors above.

## Tests

```sh
make test            # type check, Vue tests, go vet, Go tests with the race detector and a real PostgreSQL
make test-mutation   # plants faults in the segment rule, the content, the approval and the provider, and fails if the tests miss one
make test-mutation PKG=internal/provider   # only the faults of one package
make audit           # govulncheck and npm audit; needs the network
```

All run in Docker, remove what they create and leave the development database alone. `make test-mutation` also updates `tools/mutation/caught.tsv`, which names the test that caught each fault, so that the next run starts with it. `make audit` is not part of `make test` because its result changes as vulnerabilities are published. It fails on a Go vulnerability the code reaches, on an npm finding from "high" up, and when it cannot ask.

## Architecture

```
browser ── Vue app ──> api (Go, net/http) ──> PostgreSQL
                        │
                        ├─ internal/httpapi   endpoints, background work, health checks, built web app
                        ├─ internal/composer  brief to segment rule and to content: calls of the LLM
                        ├─ internal/content   what a text may hold, warnings; pure
                        ├─ internal/llm       interface to a language model
                        ├─ internal/mockllm   the mock behind that interface
                        ├─ internal/segment   segment rule; knows nothing of HTTP, SQL or Claude
                        ├─ internal/db        migrations, queries, segment rule to SQL
                        ├─ internal/person    rules for a person
                        ├─ internal/calendar  calendar day in Türkiye
                        ├─ internal/visible   whether a text shows anything
                        └─ internal/seed      5,000 fake people

mock-provider (Go, net/http) ──> a database of its own on the same PostgreSQL
                        └─ internal/provider  keys, limit, errors
```

- **The rule never becomes SQL text.** It is validated against closed lists of fields and operators, and its values reach the database only as query parameters.
- **The LLM only proposes.** It has three tools: propose a segment, ask, say that something is not supported. The first rule the backend finds valid is final, after at most 5 steps. No personal data and no number of people goes to the LLM.
- **Permission is not part of the rule.** The backend applies it to every count, so no rule can widen it.
- **The text of the LLM is checked, not trusted.** The content call has no tools; its answer is strict JSON and enters SQL only as a parameter. Names and cities are filled in by the database, never sent to the LLM.
- **Approval is one transaction.** Approvals wait for each other, the list is computed again and compared with the one shown, and a unique constraint allows one message per campaign, person and channel.
- **The provider decides in the database.** Checking a key and recording its message are one statement; the limit is judged under a lock per channel, so several processes share one limit. A clock of the machine that cannot be set counts too.
- **Planned:** a separate `worker` process (two copies), with the queue as a table in PostgreSQL.

## Known limitations

- **No login.** A single marketer is assumed and the port is open to this computer only. Real use needs authorization.
- **Database users.** `api` still holds the owner's password in its environment: the limited role stops SQL injection and mistakes in our queries, not someone who controls the whole process. The owner `app` stays a superuser, because the user a volume was created with cannot be demoted. The passwords in `compose.yaml` are for local development; the database publishes no port.
- **Seed data.** On the day of installation there are no events, and the dates do not move forward later.
- **Base images.** Images are not scanned regularly and `make audit` leaves them out; they are looked at before delivery. The findings known on 2026-12-27 are assessed in `DECISIONS.md`.
- **Packages.** The npm test tools have 5 moderate findings. Go has no setting that refuses a new release, so its age is only a rule.
- **Scale.** Built for 5,000 people. The example brief is counted in 0.2 s among 1,000,000 people, but a rule with 20 spending conditions takes 0.2 s among 5,000, 7 s among 100,000 and over a minute among 1,000,000.
- **Segment.** The marketer cannot edit the rule, only write a new brief. Cart records have no product or quantity.
- **Dates.** An event dated after today would still count for conditions without a period ("ever", "all time"); the seed has none. Days before autumn 2016 start at UTC+3 as well, an hour off in winter.
- **Mock LLM.** It understands few wordings outside the examples: of 86 clear briefs written by others it recognized 2 and refused 84; it proposed no wrong segment. A wider mock is planned. It knows days but not weeks or dates, only "at least", "at most" and "exactly", and no "or" between conditions. It never corrects a rule.
- **Text checks.** They work by rules, so the marketer has to read the text. A promise without one of the listed words ("fiyatınız bir yıl sabit") and a code without a digit or the word "kod" next to it ("BAHAR ile alın") pass without a warning: in a trial 13 of 60 invented promises went unnoticed. Words of the brief that are also numbers, such as "altı" in "500 TL altı", allow that number in the text ("6 ürün"); the marketer gets a warning, but none if the brief has the number in digits as well ("son 6 ayda"), if both stand before the same word ("servise bin kampanyası" and "1000 kampanya") or if the text says it in words. "altı halı" and "6 halı" get a needless one. A % or ₺ with a space on both sides may be read with the wrong number ("20 % 3 gün" as 3 percent). "bitti.Hemen" without a space is taken for a link and "Posta kodunu" for a code, which costs a second call and at worst an error.
- **Approval.** It cannot be taken back. A text that is too long for somebody can only be produced again until editing exists; the mock's texts fit every valid name.
- **Campaigns.** A brief whose answer was lost and that is written again after the page was reloaded, in another tab or with other words becomes a second campaign. There is no upper limit on segments prepared at the same time. After a crash, or if the database fails while a result is stored, a new attempt is possible only when the 70 seconds of the old one have passed; after an orderly stop, at once. Campaigns cannot be deleted, and the list has no pages. If a campaign page cannot be loaded the first time, it has to be refreshed by hand.
- **Address.** Over plain http the page works on 127.0.0.1 or localhost only; elsewhere the browser does not offer what makes the key of a brief.
- **Other websites.** A site that points its own name at 127.0.0.1 (DNS rebinding) counts as the app itself.
- **Mock provider.** It asks for no login; only containers of this compose project reach it. It refuses addresses of a wrong form, texts that show nothing and texts over the limits of the app, but does not know whether an address exists. Its limit is kept in the database and in the process. Providers on different machines (compose is one) could together pass more than 100 messages in one second if the clock of the database is set forward or a commit is slow; if that clock is set back, a full channel stays shut until the clock has caught up. When 100 or more requests in a row fail in the database, the channel opens one second after it is back. It shares the PostgreSQL server with the app, so both stop together. A `Retry-After` date is only as good as the clocks: the planned worker compares it with the `Date` header of the same answer instead of its own clock.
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
