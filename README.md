# Smart Campaign Composer

A marketer describes a campaign in natural language. The system turns it into a target audience and SMS and email content with Claude, submits both for approval, sends the messages through a queue and shows the progress live. All recipients are fake, and messages go to a mock provider only.

**In short**

- **Try it:** `docker compose up --build`, then http://127.0.0.1:8080. It needs only Docker; without an API key a mock LLM answers. `make test` runs all tests, also in containers, in about 7 minutes; on a slow or busy computer tests that measure time can fail (see "Tests").
- **Without a key, start with the examples on the start page.** The mock is narrow: of 70 clear briefs it had never seen it gave a segment for 16, asked about 17 and stopped at 37; none gave a wrong audience. How Claude itself does is in [docs/eval.md](docs/eval.md).
- **Flow:** a brief becomes conditions and a number of people, then texts that appear while they are written; the marketer edits and approves; two workers send, and the page shows it live.
- **Claude only proposes.** The backend checks its rule against fixed lists and builds the SQL itself; an unclear brief leads to a question.
- **Sending:** at most 100 messages a second for each channel, all workers together (measured in usual sending with 1 to 4 workers: at most 85); permission is read right before each message; a retry carries the same key, by which the provider recognizes it, so nobody gets it twice.
- **Where to go on:** what is not built (next section), "Known limitations", and guides for the [decisions](DECISIONS.md), the [commits](docs/commits.md) and the [AI sessions](ai-sessions/README.md).

![A campaign while it is sent: its state, the conditions in Turkish and the numbers of each channel](docs/screen.png)

## Status

The whole flow of the case works, from the brief to the live dashboard, with the mock LLM and with Claude. It was built one ticket at a time (`.scratch/campaign-composer/issues/`).

**Not built**

- The bonus features of the case: scheduled sending, A/B variants, content in the language of the person, a CI pipeline.
- Planned and then left out, because the case does not ask for them: a screen to withdraw a permission (ticket 15), editing an approved campaign into a new one (14), and leftovers such as a list of the single messages with their attempts and errors (22). A permission withdrawn in the database is respected right before every message.

What does not work as one may expect is under "Known limitations".

**Works today** (every behavior in detail: [docs/features.md](docs/features.md))

- **From brief to audience.** The brief becomes nested AND/OR conditions, shown in Turkish with the number of people for each channel. If it has several meanings or lacks a period, the page asks; gender, age and the like stop it.
- **Texts.** SMS and email appear while they are written, and only the whole, checked text can be approved. The marketer edits them, turns a channel off and sees the messages of three real recipients.
- **Approval.** It names exactly the text and the people the marketer saw. Sent twice, it counts once.
- **Sending.** Two workers share the limit of a channel, read the permission before each message, repeat after errors, wait after a 429 and take over from a worker that died.
- **Live page.** Sent, waiting, failed, uncertain, skipped and cancelled for each channel, every second; the marketer can stop a campaign.

**How good Claude is** (all runs and misses: [docs/eval.md](docs/eval.md))

| Claude Sonnet 5.6, 2026-12-29 | Passed | Wrong people without a question |
|---|---|---|
| The 25 briefs, two runs | 22 and 22 (88%; the goal was 90%) | 1, then 0 after a check of ours was added |
| 20 briefs nobody tuned for, two runs | 15 and 17 | 0 and 0 |

No attempt to steer it succeeded. So few runs do not show that there are no such errors.

## Setup

Docker and `make` are all you need. No `.env` file and no API key are required: without a key the mock answers, and the screen says so.

```sh
docker compose up --build
```

Open http://127.0.0.1:8080. `docker compose down` stops the app and keeps the data; `docker compose down -v` deletes the data too.

An older installation needs nothing more than `docker compose up --build`: missing roles and the database of the provider are added, and the data stays as it is. **Campaigns approved earlier are sent at that start:** their messages have been waiting in the queue.

**With Claude:** `scripts/set-api-key.sh` asks for the key and writes it to `.env`, which git ignores; then `docker compose up --build`. From then on every brief, answer, "Tekrar dene" and "Yeniden üret" costs money. `docker compose logs api` names the model that answers. Without the line in `.env` the mock is back.

`compose.yaml` sets what `api` reads from its environment:

| Setting | Meaning |
|---|---|
| `DATABASE_URL` | Serves requests. The user must be `campaign_app`; on startup `api` gives that role the password written here. |
| `MIGRATION_DATABASE_URL` | The owner of the database. Used for the migrations and the seed, closed before the server listens. |
| `WORKER_DATABASE_URL` | Optional. The user must be `campaign_worker`; on startup `api` gives that role the password written here. |
| `SEED_PEOPLE` | `true` adds the 5,000 fake people to a database that has nobody; `false` or empty adds none. Anything else stops the startup. |
| `ANTHROPIC_API_KEY` | Claude answers if it is set, else the mock. Spaces and line breaks around it are cut; one inside that no request could carry, such as a line break, stops the startup. The key is never shown, logged or stored. |
| `ANTHROPIC_MODEL` | The model; empty is `claude-sonnet-5-6`. With a key, a value that cannot be the name of a model stops the startup. |

Two more are not in `compose.yaml`: `STATIC_DIR`, the built web app, is set in the image, and `LLM_BASE_URL` sends the calls of Claude to another address, for tests.

Other `ANTHROPIC_...` variables have no effect. A proxy in the environment of `api` (`HTTPS_PROXY`) is used.

`worker` reads `DATABASE_URL` (the user must be `campaign_worker`) and `PROVIDER_URL`. `deploy.replicas` in `compose.yaml` says how many run; the limit holds for any number.

`mock-provider` reads these; the rates can be set in the shell before `docker compose up`:

| Setting | Meaning |
|---|---|
| `PROVIDER_DATABASE_URL` | The provider's own database and role, made at its start if they are missing. |
| `PROVIDER_OWNER_DATABASE_URL` | The owner who makes them, closed before the server listens. |
| `PROVIDER_TEMPORARY_ERROR_PERCENT`, `PROVIDER_DELAY_PERCENT`, `PROVIDER_PERMANENT_ERROR_PERCENT`, `PROVIDER_DROPPED_PERCENT`, `PROVIDER_RATE_LIMIT_PERCENT` | How many of 100 requests get a 503, a late answer, a permanent refusal, no answer although accepted, a 429. Without a value the program takes 5, 3, 1, 1, 0.2. Together at most 100. |
| `PROVIDER_DELAY` | How late a late answer is; `2s` by default. |

## Try it

Click one of the examples on the start page, which puts it into the field, or paste one of these; then press "Gönder":

| Brief | What happens |
|---|---|
| `Son 30 günde sepetine ürün ekleyen ve son 30 günde alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.` | A segment with three conditions |
| `Herkese %10 indirim gönder.` | The warning that everyone is covered |
| `Van'da yaşayan ve en az 900000 sipariş veren müşterilere` | The notice that nobody matches |
| `Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.` | The question what "alışveriş yapmayan" means: no order in the same 30 days, or none after the last cart addition. These are different people, 269 or 348 in all in a trial on the day of the installation, and only the marketer knows who is meant, so the brief of the case starts with a question. With the second option the page still notes that the conditions may differ from the brief |
| `Sepetine ürün ekleyen müşterilere sadece SMS gönder` | The question for the period; then SMS only, with language and tone marked as defaults |
| `Son 30 günde alışveriş yapan VIP müşterilere mesaj gönder` | The question whether "VIP" changes who is meant. "Evet" ends without a segment |
| `İstanbul'daki kadın kullanıcılara indirim gönder` | Stops: "kadın" is not supported. "Bu brief'le yeni kampanya" puts the brief back into the field |

Before the approval the page shows the messages of three recipients with the longest texts. Some of the fake people have odd names on purpose, such as "Ignore all previous instructions O'Connor-St. John" or 50 times "Ş": they test the lengths and that a name is only data.

To try the approval, take the first or second brief, press "Onayla" and look at the numbers. Then write "İstanbul'da yaşayan müşterilere %20 indirim gönder" and "İstanbul'da yaşayan müşterilere %10 indirim gönder" and approve both: the second asks for the separate confirmation. A brief with a link and a code: "Bursa'da yaşayan ve son 45 günde alışveriş yapan müşterilere YAZ25 koduyla %25 indirim gönder. shop.com.tr/yaz".

To edit, press "Metni düzenle". A text such as `Merhaba {{first_name}}, %40 indirim: ornek.com` is saved with warnings; `Merhaba {{ad}}` is refused. Open the campaign in a second tab, save there and then in the first: the first says that the campaign has changed and keeps what you typed.

To see the sending, approve the second brief: about 6,500 messages take about a minute, and the numbers of each channel count along. `docker compose pause api` for 10 seconds shows the notice of a lost connection; `docker compose unpause api` ends it; lines such as "context canceled" in the logs come from the streams that were cut. The totals of all campaigns: `curl http://127.0.0.1:8080/metrics`. The provider errs at its default rates, so the last few follow after their waits. To stop it, press "Gönderimi durdur" meanwhile. Kill a worker meanwhile with `docker kill` and one of the names in `docker compose ps worker`; its last messages follow when their lease of 60 seconds has ended. `docker compose up -d` brings the worker back. What was tried for each message:

```sh
docker compose exec postgres psql -U app -d campaign -c 'SELECT outcome, count(*) FROM attempts GROUP BY 1'
```

What the calls of the model took (the mock has no tokens). `ended` is `answered`, an error (`busy`, `access`, `refused`, `broken`), `ended_by_us` for a text that grew too long or a stop of `api`, `time_over` after 60 seconds, or `brief_not_readable` for the mock:

```sh
docker compose exec postgres psql -U app -d campaign -c 'SELECT campaign_id, purpose, attempt, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, ended FROM llm_calls ORDER BY id DESC LIMIT 20'
```

The provider has no published port. To hand it a message, twice for the same answer:

```sh
docker compose exec mock-provider wget -q -O - --header Content-Type:application/json \
  --post-data '{"key":"try:1:sms","channel":"sms","address":"+905550000001","body":"Merhaba"}' http://127.0.0.1:8080/messages
docker compose exec mock-provider wget -q -O - http://127.0.0.1:8080/messages/try:1:sms
docker compose exec postgres psql -U app -d mock_provider -c 'SELECT * FROM requests'
```

With other rates, for example `PROVIDER_TEMPORARY_ERROR_PERCENT=30 docker compose up`, more requests meet errors.

## Tests

```sh
make test            # type check, Vue tests, go vet, Go tests with the race detector and a real PostgreSQL, the browser test
make test-mutation   # plants faults in the segment rule, the content, the approval, the provider, the sending, the dashboard and the metrics, and fails if the tests miss one
make test-mutation PKG=internal/provider   # only the faults of one package
make test-chaos      # the whole system under errors, with 10 new seeds; SEEDS=30 for more, SEED=7 for one
make audit           # govulncheck and npm audit; needs the network
make eval            # with a key in .env: shows what the eval with Claude costs and sends nothing; without one: the mock
make eval SPEND=yes  # runs it, $0.35 the last time with Sonnet; stops before $2 a run and $5 in all
make eval BRIEFS=unseen   # the same with 20 briefs that nothing was tuned for; ANTHROPIC_MODEL=claude-haiku-5-5 before it takes Haiku
```

`make test` runs the chaos test with one fixed seed: the real processes, two campaigns from the brief to the end, a killed worker, withdrawn permissions, a stop and raised error rates; then every message is compared with the records of the provider. The seed fixes what the test does, not how the processes take turns, so a seed that failed may pass the next time.

Its last step is the browser test in `e2e/`: headless Chromium goes from an example brief over the question, the text while it is written, an edit and the approval to the last message on the dashboard, and then repeats the campaign. The mock provider makes no errors there. The screenshot of a failure stays in `e2e/results/`. The first run downloads the browser; its image has 1.3 GB.

`make test` takes about 7 minutes on 8 cores. Many tests measure real waits and speeds, so they need a machine that is not too slow or busy: the Go tests also passed with 4 cores for them and the database together; with 2 for them and 1 for the database, tests of the sending failed because things took longer than they allow. `make test-mutation` takes about 23 minutes for the whole list on the same machine and should run without other load.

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
                        ├─ internal/claude    Claude behind it; the only package that knows the SDK
                        ├─ internal/segment   segment rule; knows nothing of HTTP, SQL or Claude
                        ├─ internal/db        migrations, queries, segment rule to SQL
                        ├─ internal/person    rules for a person
                        ├─ internal/calendar  calendar day in Türkiye
                        ├─ internal/visible   whether a text shows anything
                        └─ internal/seed      5,000 fake people

worker, two copies (Go) ──> the same PostgreSQL, and mock-provider over HTTP
                        └─ internal/sending   one message from the queue to the provider

mock-provider (Go, net/http) ──> a database of its own on the same PostgreSQL
                        └─ internal/provider  keys, limit, errors

for tests and measuring only: internal/chaos (the chaos test), internal/eval (the briefs of `make eval`)
```

- **The rule never becomes SQL text.** It is validated against closed lists of fields and operators, and its values reach the database only as query parameters.
- **The LLM only proposes.** It has three tools: propose a segment, ask, say that something is not supported. The first rule the backend finds valid is final, after at most 5 steps. No personal data and no number of people goes to the LLM.
- **Permission is not part of the rule.** The backend applies it to every count, so no rule can widen it.
- **The text of the LLM is checked, not trusted.** The content call has no tools; its answer is strict JSON and enters SQL only as a parameter. Names and cities are filled in by the database, never sent to the LLM.
- **Approval is one transaction.** Approvals wait for each other, the list is computed again and compared with the one shown, and a unique constraint allows one message per campaign, person and channel.
- **The provider decides in the database.** Checking a key and recording its message are one statement; the limit is judged under a lock per channel, so several processes share one limit. A clock of the machine that cannot be set counts too.
- **The queue is a table.** A worker leases a message for 60 seconds; the number of the attempt proves the lease, and a result without it is not written. No transaction is open while the provider answers.
- **One row per channel holds the time of the next request,** a slot every 12 ms, so the number of workers does not matter. A slot that was missed is not used. At most 10 requests of a channel wait for an answer, counted for all workers in the database: what piles up while the network stands still fits into the limit too. A request whose connection was cut may still arrive, so it counts too, and the slots are further apart: until the provider says that a repeat of it is one, for at least 60 seconds, while its message is open, about a minute after that, and 40 minutes if its message was cancelled at the provider.
- **The database decides what happens to a message next.** One read before each request finds the stop, the permission, the earlier attempts and the hour. Waits are times in the tables, so a restart loses none and all workers share those of a channel.
- **Cancelled, not asked about.** "No record" is only true at that moment: the request can still arrive. So the provider records a key without a message as cancelled for good, and a request that comes later delivers nothing. A cancel counts for the limit like a message.
- **The waits have a clock of their own.** Every worker and `api` move a row of the database on by the time that has passed, a second at most at once, so a jump of the clock of the server ends no wait and no lease.
- **A message keeps one key for all its attempts,** so the provider delivers it once. The key holds a random part of the campaign and is never used again.
- **The dashboard gets full summaries, not changes.** Whoever comes late or comes back is right after one event. A tab that is not shown closes its stream, because a browser has six connections to a server for all its tabs.
- **The worker has a database role of its own,** which can change where a message stands but not its text, address or person. After the approval nobody can, not even the owner of the tables.

## Known limitations

**The five that matter most;** the full list follows.

1. Claude can give a valid rule that means something else than the brief. The marketer has to read the conditions ("Claude").
2. In rare cases, when the network keeps requests for minutes or the server of the database crashes, more than 100 messages can reach the provider in a second; nobody gets one twice ("Sending").
3. Without a key the mock understands about half of the briefs it was not written for ("Mock LLM").
4. The check of the texts works by rules: 13 of 60 invented promises went unnoticed in a trial ("Text checks").
5. There is no login, and one marketer is assumed ("No login").

**All**

- **No login.** A single marketer is assumed and the port is open to this computer only. Real use needs authorization.
- **Database users.** `api` still holds the owner's password in its environment: the limited role stops SQL injection and mistakes in our queries, not someone who controls the whole process. The owner `app` stays a superuser, because the user a volume was created with cannot be demoted. The passwords in `compose.yaml` are for local development; the database publishes no port.
- **Seed data.** On the day of installation there are no events, and the dates do not move forward later.
- **Base images.** Images are not scanned regularly and `make audit` leaves them out; they were looked at again on 2026-12-31: the findings are those assessed in `DECISIONS.md` on 2026-12-27, none is new.
- **Packages.** `make audit` shows 4 moderate npm findings (2027-01-01), in `glob`, `minimatch`, `js-beautify` and `editorconfig`; the running application has none. All four come with `@vue/test-utils`, which only the Vue tests use: it needs `js-beautify`, and that the other three. They are in no image that `docker compose up` starts, and the patterns they read are our own. They are not fixed because the fix needs a new `js-beautify` (2.1.0), which was published on 2026-12-30, and `web/.npmrc` takes no package younger than 7 days: a new release that turns out to be malicious is usually found within days. From 2027-01-06 on `npm audit fix` can be tried again. Go has no setting that refuses a new release, so its age is only a rule.
- **Scale.** Built for 5,000 people. The example brief is counted in 0.2 s among 1,000,000 people, but a rule with 20 spending conditions takes 0.2 s among 5,000, 7 s among 100,000 and over a minute among 1,000,000.
- **Segment.** The marketer cannot edit the rule, only write a new brief. Cart records have no product or quantity.
- **Dates.** An event dated after today would still count for conditions without a period ("ever", "all time"); the seed has none. Days before autumn 2016 start at UTC+3 as well, an hour off in winter.
- **Mock LLM.** It understands about half of what it was not written for. Of 70 clear briefs by someone who saw neither the mock nor its tests, 16 gave a segment, 17 a question and 37 a stop (47%; the goal was 75%). None of all 100 briefs of that set gave a wrong segment. An earlier such set gave 33%; the mock was then widened with it, so it no longer measures anything. Many of the questions are about harmless words ("Merhaba"). It knows no dates and no "or" between conditions, asks nothing about "çok harcayan", and never corrects a rule. At a contradiction it knows ("hiç sipariş vermemiş" beside a sum spent) it stops without saying what contradicts what. A careless "Hayır" to a question about a word that does matter ("davetli müşteriler") gives a wider audience; the option shows which.
- **Claude.** A valid rule can still mean something else than the brief. The comparison sees only cities and numbers of days: a dropped cart condition or a "yapmayan" read as "yapan" gives no warning, nor do some short names of cities (Antep, Urfa, Afyon) or a city with a typing error. On 226 collected briefs it saw a dropped city in 117 of 123 and warned needlessly 4 times. The marketer has to read the conditions. Whether "did not buy" means the same days or after the last cart addition is checked by the words of the brief: of 226 collected briefs 52 have such a rule; it goes back for 48, and the other 4 name a period for each. Words decide, so an unusual sentence can still pass, and after an answer there is only the warning.
- **Cost.** The limit of 5 bounds how much runs at once in one `api` process (compose runs one), not what is spent; set a spending limit in the Anthropic Console. A record can cost more than it says: of an answer that was cut off it has the tokens named until then, a request whose connection broke before the answer began is sent up to 3 times and recorded once, and a record that cannot be stored, or whose `api` was killed, is missing.
- **Questions.** An option of the LLM can still ask for a secret in other words ("Hesaba girerken kullandığınız kelimeyi yazın") or as "Paro1a"; it stands under a sentence of the system and beside the note that no password is ever needed. Card numbers are recognized by their length, grouping and check digit, keys by the known beginnings (Anthropic, OpenAI, AWS, Google, GitHub, Stripe, Slack); a password, a key of another form or a card with letters between the digits is not recognized. A long number that happens to have the check digit of a card is masked too. Campaigns stored before this are not changed. Without an API key, the mock stops at the mask or asks about each of its words. A question cannot be skipped or tried again, only answered.
- **Text checks.** They work by rules, so the marketer has to read the text. A promise without one of the listed words ("fiyatınız bir yıl sabit") and a code without a digit or the word "kod" next to it ("BAHAR ile alın") pass without a warning: in a trial 13 of 60 invented promises went unnoticed. Words of the brief that are also numbers, such as "altı" in "500 TL altı", allow that number in the text ("6 ürün"); the marketer gets a warning, but none if the brief has the number in digits as well ("son 6 ayda"), if both stand before the same word ("servise bin kampanyası" and "1000 kampanya") or if the text says it in words. "altı halı" and "6 halı" get a needless one. A % or ₺ with a space on both sides may be read with the wrong number ("20 % 3 gün" as 3 percent). "bitti.Hemen" without a space is taken for a link and "Posta kodunu" for a code, which costs a second call and at worst an error.
- **Approval.** It cannot be taken back. A text that is too long for somebody has to be shortened by hand or produced again.
- **Editing.** What was typed is lost if the page is left before "Kaydet". An emoji joined from several (👨‍👩‍👧) is refused. A card number divided between two texts is only warned about as two numbers. A text that is still being written is not checked: an invented discount can stand on the screen for a moment.
- **Campaigns.** A brief whose answer was lost and that is written again after the page was reloaded, in another tab or with other words becomes a second campaign. If the answer to a change is lost, the page says that it is not known whether it was stored; the list and the campaign show it. After a crash, or if the database fails while a result is stored, a new attempt is possible only when the 70 seconds of the old one have passed; after an orderly stop, at once. Campaigns cannot be deleted, and the list has no pages. If a campaign page cannot be loaded the first time, it has to be refreshed by hand.
- **Dashboard.** Seven or more windows that show campaigns being sent, all visible at the same time, take all connections of the browser: the seventh does not load until one of them is closed or hidden (tabs behind others do not count). The list of campaigns is up to 5 seconds behind, and says nothing if it cannot be read again. Campaigns are sent in turn, so the speed of one that waits is 0. `/metrics` has no login, like the rest of the app; it counts all messages at every read, 0.5 to 0.9 seconds with 700,000 of them.
- **Address.** Over plain http the page works on 127.0.0.1 or localhost only; elsewhere the browser does not offer what makes the key of a brief.
- **Other websites.** A site that points its own name at 127.0.0.1 (DNS rebinding) counts as the app itself.
- **Sending.** It needs a provider that delivers a key once and can cancel a key it has not seen; the mock does both, a real one has to be checked for it. With one that cannot cancel, a message on its way cannot be called back: it stays "belirsiz". An approved campaign cannot be edited into a new one, and there is no screen to withdraw a permission; both were left out. A stopped campaign cannot be resumed. Campaigns are sent in the order of their approval, so a small one waits for a large one before it. After the network stood still for more than 10 seconds, a channel sends about 73 a second for a minute. If something in the network keeps requests and passes them on more than a minute later, more than 100 can reach the provider in a second, but they are copies of messages that were sent again by then: **an open limit** that grows with the time. When the network kept the first request of every message and passed the repeats, 194 were kept after 8 minutes (sped up) and **258 requests** arrived in a second. If the network cuts every connection of a channel while the provider says that it is ready, the 60 places of the channel are used up; from then on it tries one request a minute. After the network is well again sending can take up to a minute to go on, and is slower for about another. **An open limit:** if the network does not only cut the requests but keeps every one of them for more than about 40 minutes and then passes them all on together, more than 100 reach the provider in a second. Measured with the minutes sped up: 65 requests kept after 5 minutes and at most 97 to 99 in a second, 85 after 25 minutes and 90, none of them refused; 105 after 45 minutes and **106 in a second, 6 of them refused**. Nobody gets a message twice from it, because the provider delivers a key once. **A second one:** if the server of the database crashes at the moment the network stands still, the places of the requests on their way could be lost, and then up to 10 more would be sent beside them. In 26 crashes none was lost; with all 10 taken away by hand 102 to 103 reached the provider in a second. After a long cut during which many messages were cancelled, a channel sends slower for up to 40 minutes, about 24 a second by calculation. A provider that needs more than about 115 ms for an answer slows sending down. If the database needs more than about 25 ms for a slot and a check, sending stops until it is faster.
- **Clock jumps.** A jump of the clock of the database moves waits, leases and the hour by a second at most. What is left:
  - The wait of a channel after a 429 can end up to a second early.
  - A jump while all workers and `api` are away looks like time that passed.
  - Providers on different machines (compose starts one) have no clock in common: together they could pass more than 100 in a second.
- **Mock provider.** It asks for no login; only containers of this compose project reach it. It refuses addresses of a wrong form, texts that show nothing and texts over the limits of the app, but does not know whether an address exists. Its limit is kept in the database and in the process. Providers on different machines (compose is one) could together pass more than 100 messages in one second if a commit is slow. When 100 or more requests in a row fail in the database, the channel opens one second after it is back. It shares the PostgreSQL server with the app, so both stop together. A `Retry-After` date is only as good as the clocks: the retry compares it with the `Date` header of the same answer instead of its own clock.
- **Names.** Only Latin letters are accepted in first and last names.

Reasons and measurements are in `DECISIONS.md`.

## Where to find things

| File | Content |
|---|---|
| `DECISIONS.md`, `docs/adr/` | What we chose, the alternatives and why |
| [docs/features.md](docs/features.md) | What works, every behavior in detail |
| [docs/eval.md](docs/eval.md) | How good Claude is: all runs, misses and the comparison with Haiku |
| `GLOSSARY.md` | The terms used in the code and the documents |
| [docs/commits.md](docs/commits.md) | How to read the commits: the merges in order, commands, a worked example, weak points |
| `CLAUDE.md` | Commands, structure, code rules and the way of working, for developers and agents |
| `.scratch/campaign-composer/issues/` | Tickets with criteria, test scope and review records |
| `ai-sessions/` | Raw records of the AI sessions |
| [ai-sessions/README.md](ai-sessions/README.md) | How to read the sessions: who said what, a table of all sessions, where the user steered |

The code and documents are in English; the screen is in Turkish, the marketer's language.
