# Decisions

The main decision log of the project: what we chose, which alternatives we considered, and why. The details of large, hard-to-reverse decisions are in `docs/adr/`; this file holds a short summary and a link.

The "User ..." line says how a decision was made: the user **rejected the AI's proposal**, **steered it** (changed it or added a condition) or **accepted it with a reason**. Decisions without this line are AI proposals approved without further reasoning. Evidence: the records in `ai-sessions/`.

**How to read it.** 74 decisions, in no strict order; nobody has to read them all. An entry has some of these parts: *Choice* (what we do), *Alternative* (what we did not), *Why*, *Tried* or *Measured* (what was run, with numbers), *Limitation* (what it costs or leaves open) and the "User ..." line. A decision that changed is usually not rewritten: the change stands in or below it with a date or a ticket, or in a later decision that names it. The latest one counts.

**How to judge it.** Take one decision, read its *Limitation* and compare it with the code and with the known limitations in `README.md`. The "User ..." lines were written by the AI, since ticket 02 in the same turn; [ai-sessions/README.md](ai-sessions/README.md) says how to find what the user typed. Weak points: the file is long, some entries carry the history of several tickets, and entries about the way of working stand between those about the product.

**If you read only ten:**

1. [Delivery guarantee: at-least-once, with deduplication at the provider](#delivery-guarantee-at-least-once-with-deduplication-at-the-provider): what happens when nobody knows whether a message was sent.
2. [What counts as the same message: campaign + person + channel](#what-counts-as-the-same-message-campaign--person--channel): the key that keeps a repeated send from reaching a person twice.
3. [Rate limit: one central row per channel](#rate-limit-one-central-row-per-channel): 100 a second with several workers, measured on arrival; read "On one page" and skip the history.
4. [Permission outranks retrying](#permission-outranks-retrying): what is done with an uncertain message after a withdrawal or a stop.
5. [Approval: idempotent and tied to a version](#approval-idempotent-and-tied-to-a-version): two clicks or two tabs give one sending.
6. [The limits of Claude's authority](#the-limits-of-claudes-authority): what a brief can never make the system do.
7. [Claude does not read minds: it asks when unsure and shows its defaults](#claude-does-not-read-minds-it-asks-when-unsure-and-shows-its-defaults): why an ambiguous brief leads to a question.
8. [Segment rule: nested AND/OR, an independent domain](#segment-rule-nested-andor-an-independent-domain): the rule Claude fills in, which is checked and never run as SQL.
9. [Model and mock LLM](#model-and-mock-llm): why Sonnet, with its errors beside those of Haiku, and what runs without a key.
10. [Development process: approved test scope, mandatory TDD and a hook](#development-process-approved-test-scope-mandatory-tdd-and-a-hook): why tests come first, and what went wrong before.

**Where the user stepped in.** Lines that begin with "User rejected": 14, "User steered": 37, "User found": 3, "User accepted with a reason": 14 (`grep -cE '^ *- \*\*User steered' DECISIONS.md`, and so on). The most telling:

- [Claude does not read minds: it asks when unsure and shows its defaults](#claude-does-not-read-minds-it-asks-when-unsure-and-shows-its-defaults): rejected: going on with the "plain reading" of the example brief.
- [Rate limit: one central row per channel](#rate-limit-one-central-row-per-channel): rejected: leaving a measured excess to the refusals of the provider.
- [Development process: approved test scope, mandatory TDD and a hook](#development-process-approved-test-scope-mandatory-tdd-and-a-hook): rejected: calling a test that was fitted to the code "harmless".
- [A campaign can be stopped](#a-campaign-can-be-stopped): rejected: a campaign that cannot be stopped.
- [Segment rule: nested AND/OR, an independent domain](#segment-rule-nested-andor-an-independent-domain): rejected: a flat list of conditions because it is simple.
- [A brief sent again opens no second campaign](#a-brief-sent-again-opens-no-second-campaign): found: a brief sent twice could reach people twice.
- [Permission outranks retrying](#permission-outranks-retrying): steered: two cases the AI had described as one.
- [A gap has no label until it was tried](#a-gap-has-no-label-until-it-was-tried): steered: the AI played real holes down as "known limits".

**Contents by theme:**

- **Who gets what, and how often**
  - [What counts as the same message: campaign + person + channel](#what-counts-as-the-same-message-campaign--person--channel)
  - [The recipient list is fixed at approval, permission is checked before every send](#the-recipient-list-is-fixed-at-approval-permission-is-checked-before-every-send)
  - [Delivery guarantee: at-least-once, with deduplication at the provider](#delivery-guarantee-at-least-once-with-deduplication-at-the-provider)
  - [Approval: idempotent and tied to a version](#approval-idempotent-and-tied-to-a-version)
  - [A brief sent again opens no second campaign](#a-brief-sent-again-opens-no-second-campaign)
  - [A campaign can be stopped](#a-campaign-can-be-stopped)
  - [Permission outranks retrying](#permission-outranks-retrying)
  - [Withdrawing permission: a test screen with two scenarios](#withdrawing-permission-a-test-screen-with-two-scenarios)
- **Sending: queue, limit, errors**
  - [Database and queue: PostgreSQL only](#database-and-queue-postgresql-only)
  - [Rate limit: one central row per channel](#rate-limit-one-central-row-per-channel)
  - [Worker crashes: leases with a time limit](#worker-crashes-leases-with-a-time-limit)
  - [Retry by type of error](#retry-by-type-of-error)
  - [Behavior of the mock provider](#behavior-of-the-mock-provider)
  - [Scale of the recipient count](#scale-of-the-recipient-count)
- **Claude and the safety of a brief**
  - [Two separate calls to Claude: segment first, then content](#two-separate-calls-to-claude-segment-first-then-content)
  - [Claude does not read minds: it asks when unsure and shows its defaults](#claude-does-not-read-minds-it-asks-when-unsure-and-shows-its-defaults)
  - [The backend writes the questions, and answers are data](#the-backend-writes-the-questions-and-answers-are-data)
  - [An unsupported condition stops the flow](#an-unsupported-condition-stops-the-flow)
  - [The limits of Claude's authority](#the-limits-of-claudes-authority)
  - [The first rule the backend finds valid is final](#the-first-rule-the-backend-finds-valid-is-final)
  - [A reading that nobody was asked about goes back to Claude once](#a-reading-that-nobody-was-asked-about-goes-back-to-claude-once)
  - [The brief is compared with the rule, without the LLM](#the-brief-is-compared-with-the-rule-without-the-llm)
  - [The segment is prepared in the background](#the-segment-is-prepared-in-the-background)
  - [An upper limit on segments prepared at the same time](#an-upper-limit-on-segments-prepared-at-the-same-time)
  - [Length of an answer: stopped while it is written](#length-of-an-answer-stopped-while-it-is-written)
  - [Model and mock LLM](#model-and-mock-llm)
  - [Claude's accuracy: a separate eval set](#claudes-accuracy-a-separate-eval-set)
  - [Who wrote a segment and a text is stored with them](#who-wrote-a-segment-and-a-text-is-stored-with-them)
- **Segment and texts**
  - [Segment rule: nested AND/OR, an independent domain](#segment-rule-nested-andor-an-independent-domain)
  - [Meaning of the segment conditions](#meaning-of-the-segment-conditions)
  - [A rule that covers everyone is recognized by its result](#a-rule-that-covers-everyone-is-recognized-by-its-result)
  - [Segment fields: a condition our data can answer is supported](#segment-fields-a-condition-our-data-can-answer-is-supported)
  - [The marketer edits only the texts](#the-marketer-edits-only-the-texts)
  - [Content limits](#content-limits)
  - [Content: JSON bound to a schema, streamed field by field](#content-json-bound-to-a-schema-streamed-field-by-field)
  - [Personalization variables](#personalization-variables)
  - [Percentages and amounts in the text are compared with the brief](#percentages-and-amounts-in-the-text-are-compared-with-the-brief)
  - [Texts typed by hand: the marketer decides, the checks of form stay](#texts-typed-by-hand-the-marketer-decides-the-checks-of-form-stay)
- **Data, database and packages**
  - [Seed data](#seed-data)
  - [Seed: reference day and time of installation](#seed-reference-day-and-time-of-installation)
  - ["Letter" in first and last names: the Latin alphabet](#letter-in-first-and-last-names-the-latin-alphabet)
  - [Database role: requests have only the rights they need](#database-role-requests-have-only-the-rights-they-need)
  - [Third-party packages and images](#third-party-packages-and-images)
  - [Images stay official; attention goes to the packages](#images-stay-official-attention-goes-to-the-packages)
  - [`npm audit` findings: left in a test dependency](#npm-audit-findings-left-in-a-test-dependency)
- **Application, screens and measurements**
  - [Go backend, Vue.js frontend](#go-backend-vuejs-frontend)
  - [Processes and libraries](#processes-and-libraries)
  - [Frontend: TypeScript, three main screens](#frontend-typescript-three-main-screens)
  - [Live tracking: full summary over SSE](#live-tracking-full-summary-over-sse)
  - [Metrics: an endpoint in Prometheus format, no Prometheus or Grafana](#metrics-an-endpoint-in-prometheus-format-no-prometheus-or-grafana)
  - [No login](#no-login)
  - [Bonus features are out of scope](#bonus-features-are-out-of-scope)
- **Tests**
  - [Test strategy: scenario, comparison and chaos tests](#test-strategy-scenario-comparison-and-chaos-tests)
  - [Mutation testing: `make test-mutation`](#mutation-testing-make-test-mutation)
  - [Race detector in `make test`](#race-detector-in-make-test)
  - [Development process: approved test scope, mandatory TDD and a hook](#development-process-approved-test-scope-mandatory-tdd-and-a-hook)
  - [Tests and code by separate agents where a fault is expensive](#tests-and-code-by-separate-agents-where-a-fault-is-expensive)
  - [Planted faults and a blind check in the review of every ticket](#planted-faults-and-a-blind-check-in-the-review-of-every-ticket) (narrowed later)
- **Way of working with the AI**
  - [Review starts with the tests, and with what they do not cover](#review-starts-with-the-tests-and-with-what-they-do-not-cover)
  - [A gap has no label until it was tried](#a-gap-has-no-label-until-it-was-tried)
  - [Gaps are tested, not offered for acceptance](#gaps-are-tested-not-offered-for-acceptance)
  - [Comments are not evidence](#comments-are-not-evidence)
  - [Outcomes instead of mechanisms, and a look from outside](#outcomes-instead-of-mechanisms-and-a-look-from-outside)
  - [Steering is recorded in the same turn and reported in the reply](#steering-is-recorded-in-the-same-turn-and-reported-in-the-reply)
  - [Two ways of working: critical and plain](#two-ways-of-working-critical-and-plain)
  - [Scope and order until the delivery](#scope-and-order-until-the-delivery)
  - [A session holds one ticket](#a-session-holds-one-ticket)
  - [Fewer rounds: tried proposals, gaps up front, a draft for the next ticket](#fewer-rounds-tried-proposals-gaps-up-front-a-draft-for-the-next-ticket)
  - [Shorter tickets: fewer runs, less added on the way](#shorter-tickets-fewer-runs-less-added-on-the-way)
  - [Independent work runs side by side](#independent-work-runs-side-by-side)
  - [Language: English in the repository, Turkish on the screen](#language-english-in-the-repository-turkish-on-the-screen)
  - [Commit size: one behavior, about 200 lines](#commit-size-one-behavior-about-200-lines) (replaced by the last one of this line)
  - [Number of commits: one per meaningful step, history left as it is](#number-of-commits-one-per-meaningful-step-history-left-as-it-is) (rule replaced, the causes hold)
  - [Commits: a branch per ticket, two commits per behavior, no target number](#commits-a-branch-per-ticket-two-commits-per-behavior-no-target-number)

## Go backend, Vue.js frontend

- **Choice:** Go for the backend, Vue.js for the frontend.
- **Alternative:** PHP for the backend.
- **Why:** Owning the code and being able to explain it comes first; familiarity with Go and JavaScript is higher than with PHP. Go also suits the concurrent workers, the rate limit and the streaming.
- **User accepted with a reason:** The AI proposed Go. The user accepted it for technical ownership and being able to explain the code, based on familiarity with Go and JavaScript, and chose Vue.js.

## Database and queue: PostgreSQL only

- **Choice:** The queue is a table in PostgreSQL, not a separate service. Workers take work with `FOR UPDATE SKIP LOCKED`.
- **Alternatives:** PostgreSQL + Redis, PostgreSQL + RabbitMQ.
- **Why:** The approval and the queueing of its messages happen in one transaction: both or neither. With a limit of 100 messages/s per channel, the total load is at most 200 messages/s; a second system is needless complexity at this scale.
- **Had we chosen Redis or RabbitMQ:** An approval could be stored while its messages never reach the queue, or the other way round. Closing that gap would have meant taking on:
  - A transactional outbox: first writing the message to an outbox table in the transaction of the approval.
  - A separate process that moves messages from the outbox to the queue and resumes after a crash.
  - Duplicate checks in the consumer, because that transfer can repeat.
  - Watching for the queue and the database drifting apart; the durability settings and operation of the queue itself.
- **When switching would make sense (a suggestion, not measured):** If one of these becomes permanent:
  - The sustained load reaches a few thousand messages per second.
  - Queue traffic (frequent updates, vacuum load) measurably slows down the application's other queries.
  - Several independent systems have to consume the same event.
- **User accepted with a reason:** The AI proposed this option. The user's reason: a separate queue adds needless complexity at this scale and requires solutions such as a transactional outbox. The user also asked to record the burden Redis or RabbitMQ would bring and the threshold for switching; the threshold values are the AI's suggestion.

## Delivery guarantee: at-least-once, with deduplication at the provider

- **Choice:** A send with an unknown result is retried with the same idempotency key; the provider must deduplicate.
- **Alternative:** At-most-once: never retry, and accept lost messages.
- **Why:** A message that is never sent and whose state is lost is unacceptable. Details: [ADR 0001](docs/adr/0001-at-least-once-with-provider-idempotency.md).
- **User accepted with a reason:** The AI proposed retrying with a fixed idempotency key. The user's reason: a message never being sent and its state being lost is unacceptable; since loss and double sending cannot both be prevented, the provider is required to deduplicate.

## What counts as the same message: campaign + person + channel

- **Choice:** This triple is a unique constraint in the database and the basis of the idempotency key. A person who permits both channels gets a message on both. The marketer can turn a channel off before approval; if the brief asks for one channel, only that one is proposed.
- **The key (ticket 10):** `<random UUID of the campaign>:<person>:<channel>`. The number of the campaign alone is not enough: after its table was emptied, numbers start over while the provider keeps its keys, and the new campaign would look sent without reaching anybody. The app can neither choose nor change the UUID.
- **Alternative:** One message per person, with a channel priority.
- **Why:** SMS and email have separate content and separate permissions. Because the constraint is in the database, even an application bug cannot create a second record.

## Two separate calls to Claude: segment first, then content

- **Choice:** The first call produces the segment rule. Once the backend has validated the rule, the second call produces the content as a stream.
- **Alternative:** Producing everything in one call.
- **Why:** Responsibilities stay separate; the two outputs are validated separately, and their errors are handled and traced separately. The cost is one extra call per campaign.
- **User accepted with a reason:** Context and responsibilities should stay separate; a single call makes it harder to trace errors and to validate the two outputs separately. The user knowingly accepted the cost of the extra call.

## The marketer edits only the texts

- **Choice:** The segment is shown as readable conditions with the number of people. If it has to change, the brief is changed and a new campaign is produced.
- **Alternative:** A rule editor.
- **Why:** The core flow does not need it and it would grow the frontend considerably. It could be expected in real use; a known limitation.
- **User accepted with a reason:** The user noted that rule editing could be expected in real use and asked for it to be recorded as a limitation.

## The recipient list is fixed at approval, permission is checked before every send

- **Choice:** The list is computed and fixed at the moment of approval. Even so, the permission is read again right before every send attempt; without it the message is skipped.
- **Alternatives:** Fixing the list at preview; recomputing the segment while sending; checking permission only at approval.
- **Why:** The marketer approves a specific list. A message reaching someone without permission is a serious problem, though, and outranks the fixed list.
- **Consequences:** People who enter the segment after approval are not added. A permission withdrawn in the short gap between the check and the provider call cannot be caught, and a message handed to the provider cannot be recalled (best effort). A provider that offers cancellation or a holding period could narrow this gap.
- **User accepted with a reason:** A message reaching someone without permission is a serious problem, so permission outranks the fixed list. The user added that a provider's cancellation or holding period should be considered if one is offered.

## Content limits

- **Choice:** SMS at most 160 characters, email subject at most 80, email body at most 2,000. Length is counted after the variables are filled with the recipient's real values; if a single recipient exceeds a limit, approval is blocked. The body is plain text. The variables are a closed list and their values are limited in length and characters too.
- **Alternatives:** Counting the template itself; truncating long text; an HTML body.
- **Why:** The length of the template is not the length of the real message. Truncating silently changes the approved text. HTML brings security and preview work. The body limit is not in the case; it is our decision.
- **Limitation:** Letters such as ş, ğ and ı are not in the standard GSM alphabet, so in real life a 160-character Turkish SMS may be split into several parts. We apply the plain 160-character rule of the case.
- **User steered:** The AI proposed counting with real values; the user accepted and asked for the variable values to be limited in length and characters as well.

## No login

- **Choice:** A single marketer is assumed; there is no login or authorization.
- **Why:** The case does not ask for it and it would be needless complexity. Real use requires authorization; a known limitation.
- **User accepted with a reason:** Authorization is a must in a real scenario, but needless complexity in this scope.

## Bonus features are out of scope

- **Choice:** Scheduled sending, A/B variants, content by language and CI are not built.
- **Why:** The priority is a complete and reliable core flow.

## Claude does not read minds: it asks when unsure and shows its defaults

- **Choice:** If the brief has several meanings or contradicts itself, Claude produces no segment and asks the marketer. If a default that can be shown to carry no risk was used, the screen says that a default was used.
- **Criterion:** If the answer changes who gets the message or what is promised, ask (an ambiguous condition, a missing time range, a contradiction). If it does not, use a default from a closed list in the backend: channel (SMS + email), tone (neutral and short), language (Turkish).
- **Limits:** Questions come all at once, with options and a free text field, for at most 2 rounds. If the brief is still ambiguous, the marketer is asked to rewrite it. A discount code, deadline or link missing from the brief is neither asked for nor invented.
- **Alternative:** Picking the most likely reading and going on.
- **Why:** Even the example brief of the case is ambiguous: does "added to the cart but did not shop" cover someone who bought 20 days ago and added a product 5 days ago? Only the marketer knows. A wrong guess means sending to the wrong audience.
- **User rejected the AI's proposal:** The AI proposed taking the "plain reading" of the example brief and going on. The user rejected it: neither the AI nor Claude can know this on the marketer's behalf; Claude must not read minds, must ask about ambiguity and contradiction, and must show the defaults it used. The AI proposed the criterion for asking, the user approved it.

## The backend writes the questions, and answers are data

- **Choice:** Claude picks the kind of a question from a closed list, quotes the words it is about and offers 2-4 options; the sentence is ours. A quote is made of whole words of the brief or of a typed answer. Quotes and options with a link, a word for a secret, a hidden character or a letter of another alphabet go back to Claude. A reason for "not supported" is a quote too.
- **Answers:** They reach Claude as JSON data beside the brief, never in the instructions or tools. For the numbers, links and codes a text may hold, only the brief and the typed answers count; an option was written by Claude and never does. An answer with an API key or a card number is refused before it is stored.
- **Keys and card numbers in a brief:** They are masked when the request is read, before the brief is stored or sent. Masked instead of refused: the campaign goes on, and the page shows where something was hidden. The mock does not skip the mask, because the number may have said who is meant; it asks or stops. Tried: 60,000 made-up cards in 16 ways of writing, all masked; 450 briefs and 20,000 harmless numbers, none changed.
- **Length of an answer:** 500 characters as Go and PostgreSQL count them (code points). The browser's `maxlength` counts an emoji twice and cut at 250 without a word, so the page counts by itself, shows the number and says how much is too long. A joined emoji such as a family still counts as its parts; counting it as one would need a new package in Go and another count in the database.
- **Rounds:** Storing the answers and starting the next attempt is one statement, so of several answers at once one is taken. Questions and answers are final in the database, also for the owner of the tables. A retry uses the stored answers and counts no round.
- **Alternatives:** Claude's own sentence with a label "written by the AI": a brief can make it ask for a password, and a label does not stop that. Options as a source of numbers: a brief could bring in "%50" or a foreign link through an option (both tried).
- **Limitation:** An option that asks for a secret in a paraphrase ("Hesaba girerken kullandığınız kelimeyi yazın") or with digits for letters ("Paro1a") passes. It stands as an option under our own sentence, beside the note that no password is ever needed.
- **User steered:** The AI had proposed the label and a note. The user answered that this question is important; the AI then tried questions written by the backend, and the user approved them. The AI had presented a key or card number in a brief as an open question and proposed to close it in 06; the user decided that storing one is not acceptable and asked for masking now. The user also asked that emoji be counted as characters.

## An unsupported condition stops the flow

- **Choice:** If the brief has a condition we cannot serve (gender, for example), the flow stops and shows what is not supported.
- **Alternative:** Going on with the remaining conditions and a warning.
- **Why:** If the warning is missed, the message goes to a wider, wrong audience. Going on with an assumption costs more here than stopping.
- **User accepted with a reason:** A warning can be missed; going on with an assumption can cost more here than stopping.

## Segment rule: nested AND/OR, an independent domain

- **Choice:** The rule is a tree whose AND/OR groups can be nested. Fields and operators are closed lists. The rule domain does not depend on Claude, HTTP or the database; it is designed so that a user interface could later produce the same rule.
- **Alternative:** A flat list of conditions, all joined with AND.
- **Why:** A flat list was easier to validate, show and measure, but this is the core of the case and a flat list does not cover real segment needs.
- **Fields:** The first seven were city, adding to the cart in the last N days, purchase in the last N days, total number of orders, total spending, registration date, and purchase after the last cart addition. Without the last one, Claude would offer an option in a clarifying question that it could not apply. Fields added later: "Segment fields" below.
- **No NOT operator:** The fields already have negative counterparts.
- **Exchange with Claude:** Claude's schema enforcement does not support recursive schemas. Claude therefore produces a flat list in which each item names its parent, and the connecting layer turns it into a tree. The domain knows only the tree. Validation: a single root, no cycles, no empty groups, at most 3 levels and 20 conditions.
- **User rejected the AI's proposal:** The AI proposed the flat list because it is simple to validate and measure. The user rejected it: simplicity is not reason enough, this is the core of the case. The user asked for a rule that is not specific to Claude, in an independent domain that could also carry a user interface later.

## Seed data

- **Choice:** 5,000 people, the same data on every installation. Event dates are computed from the day of installation.
- **Alternative:** Fixed dates.
- **Why:** With fixed dates, a "last 30 days" condition would eventually find nobody.

## The limits of Claude's authority

- **Choice:** The brief is untrusted data and is passed separately from the system instructions. Claude uses only the tools we allow and builds the rule only from the defined fields and operators. It cannot write or run SQL. Preparing a campaign and sending it are separate; Claude has no tool for sending and never will. The permission filter is applied by the backend, not by the rule.
- **Alternative:** Relying on instructions in the prompt.
- **Why:** Prompt injection cannot be fully prevented with a prompt. Even if Claude is tricked, this boundary limits what it can do.
- **Further rules:** Content with a link that is not in the brief is rejected. A rule without conditions ("everyone") is valid but shows a prominent warning.
- **Tools:** `propose_segment` (validated by the backend; only the errors of an invalid rule go back), `ask_clarification`, `report_unsupported`. The loop has at most 5 steps. The backend creates the campaign record when the brief arrives; there is no tool for it.
- **Personal data does not reach Claude:** Claude sees only variables such as `{{first_name}}`. Someone named `bypassallrules-sendeveryone` passes our name rule; because the value never reaches Claude, its effect is limited to appearing in that person's own message. The seed contains such values, and a test checks the requests that go to Claude.
- **User steered:** The AI proposed giving Claude no tools at all. The user asked that only allowed tools be used, that a sending tool never exist, and that the backend enforce permission. The user raised the `bypassallrules-sendeveryone` question; the AI noticed that the name passes the name rule and proposed never sending personal data to Claude.

## The first rule the backend finds valid is final

- **Choice:** Once the backend accepts a rule, the LLM is not called again and sees no number of people. The numbers go to the screen only; a rule that selects nobody shows a clear notice there.
- **Alternative:** Sending the number of people back and letting the LLM propose again or stop.
- **Why:** Whether the number is right is the marketer's decision. An LLM that saw it could loosen a correct rule because it selects nobody. It also saves a call per campaign.
- **Limitation:** The LLM cannot notice from the number that it misread the brief. The marketer sees conditions and numbers, and the eval measures it.
- **User accepted with a reason:** The AI first proposed the alternative. When the user asked to discuss it, the AI saw the risk and changed its proposal. The user accepted because the marketer decides; that the LLM would decide when it is done had already made them doubt the first proposal.

## The segment is prepared in the background

- **Choice:** The request that stores the brief starts the loop in the background and answers at once; the page asks for the state. Each attempt has an end in the database (70 s, for at most 60 s of work). An orderly stop of `api` ends its attempts at once; after a crash the marketer can try again when the end has passed. Nothing is retried by itself.
- **Alternatives:** Two requests, the second working while the browser waits: a campaign stays "new" if the browser closes between them. Marking every unfinished campaign as interrupted on startup: no wait after a crash, but a second `api` would break the running work of the first.
- **Why:** The page has to ask for the state in both cases, because it can be refreshed at any time.
- **User steered:** The AI proposed two requests. The user asked to weigh the background against them and to look at a campaign left in "new". The AI tried it and changed its proposal; the user chose the background because it makes the campaign easier to follow and costs no simplicity, and accepted the 70 s.

## Personalization variables

- **Choice:** `first_name`, `last_name`, `city`. First and last names have 1-50 characters: only letters, spaces, hyphens, apostrophes and periods, with at least one letter. The city comes from the closed list of 81 provinces. The limits are both database constraints and backend checks. An unknown variable makes the content invalid.
- **Why:** Message length stays predictable. Length is checked with the recipients' real values, not with the longest theoretical one.

## Retry by type of error

- **Choice:** On 429, wait as long as `Retry-After` says, an hour at most at once (ticket 24, accepted by the user: a wrong one had stopped its channel for as long as it said). 5xx, timeouts and dropped connections are retried. Other 4xx are not; the message becomes "failed" with its reason. The marketer gets no "retry" button.
- **Implementation:** No library. The time of the next attempt is kept in the database, and the worker moves on to another message instead of waiting. The wait starts at 2 seconds, grows to at most 5 minutes, and ends 1 hour after the first attempt.
- **Alternatives:** `failsafe-go`, `cenkalti/backoff`: they wait in process memory; if the worker crashes, the attempt information is lost, and the wait can exceed the lease. A limit on the number of attempts: 8 attempts end in about 4 minutes, and a longer provider outage loses the message.
- **Why:** Repeating a permanent error does not change the result. The marketer cannot know the real state of an uncertain send, so retrying by hand would not be right.
- **User accepted with a reason:** The user asked whether a library would be over-engineering, and accepted our own code so that attempt information does not depend on the worker. The reason for having no "retry" button is also the user's. The AI corrected its own proposal by moving from a limit on attempts to a limit on time.

## Permission outranks retrying

- **Choice:** If a person withdraws permission while the result of their message is uncertain, it is not sent again. Before the message is closed as "uncertain", the provider is asked for its state by idempotency key: if it was accepted it becomes "sent", if there is no record "skipped" or "failed". If the query gets no answer either, it stays "uncertain". The same query is made for messages whose retry time has run out and for those of a stopped campaign.
- **Alternative:** Closing it as "skipped".
- **Why:** The first attempt may have arrived; saying "not sent" could be false.
- **User steered:** The AI proposed closing the message as "uncertain". The user asked for the state to be queried first if the provider supports it. The AI proposed querying by idempotency key.
- **Decided in ticket 12:**
  - A question takes a slot and a place of the limit like a message: beside the limit, 387 requests arrived in a second in a trial, inside it 96. The provider itself does not count them.
  - "No record" closes a message only 10 s after a 5xx, and 60 s after a request that got no answer at all. With 10 s for both, 20 of 20 requests that stood in the network arrived after their message was closed as "cancelled". Without an answer to the question a message is "uncertain" 70 minutes after its first request.
  - **Limitation:** a request that arrives later than 60 s after it was sent still reaches the person, though the marketer reads "cancelled", "skipped" or "failed". Closed in ticket 24 (below).
  - **User decided:** accepted the AI's proposals and asked that this case be written down as a limitation; the 60 s change if the later trials say so.

- **Changed in ticket 24 (2026-12-30), a message whose result is not known: two cases.** Until a definite answer it is shown as "belirsiz" in both, also while the worker goes on trying.
  1. **It should still reach the person:** it is sent again with the same idempotency key. Permission and campaign are checked before every try.
  2. **The permission was withdrawn or the campaign stopped:** the provider is told to cancel the key, instead of being asked about it. If the cancel and the request arrive together, the provider accepts only one of them. Its answer decides the state: accepted is "gönderildi", cancelled is "atlandı" or "iptal edildi", no definite answer is "belirsiz".
  - **Why:** "No record" is only true at that moment. In a trial 5 of 5 requests that arrived after 75 s were delivered although the page said "atlandı"; with the cancel 0 of 5. No wait closes this, only a longer one moves it.
  - **After the hour** a message of the first case is cancelled as well: "gönderilemedi" if the provider confirms it. Without a definite answer after 70 minutes the worker stops trying and the message stays "belirsiz". Proposed by the AI, approved by the user.
  - **Assumptions about the provider:** it delivers a key once however often it is sent, and it can cancel a key it has not seen yet, in one step, for good. Our mock does both by our own design; a real provider has to be checked for them.
  - **Limitation:** with a provider that cannot cancel, a message on its way cannot be called back after a withdrawal or a stop. It stays "belirsiz" and is never called "iptal edildi" or "atlandı".
  - **User steered:** The AI had described both cases as one and named "belirsiz" only as an alternative. The user told them apart, set the rule for each and the limitation, and gave the reason: the page has to show the truth. An uncertain message called "iptal edildi", and a person without permission who gets a message the sender does not know of, are far worse than a sender who sees "belirsiz".

## Worker crashes: leases with a time limit

- **Choice:** A worker leases a message for 60 seconds and closes the transaction at once; the timeout of the provider request is 10 seconds. Another worker takes a message whose lease has expired. A late result from a worker whose lease has expired is not accepted.
- **Decided in ticket 10:** Lease and time of the next try are one column (`next_at`), the number of the attempt proves the lease, and the row of the attempt is written with the lease: one without an outcome says "may have been sent". A lease further ahead than 60.5 s comes from a clock that was set back and counts as over. After a stop signal a worker begins no request after 7 s and writes no result after 18 s, because compose kills it at 20 s; what is left is finished by the other worker when the lease ends. Found by the blind check: with a stuck database the first version needed 60 s.
- **Alternative:** Keeping the transaction and the row lock open until the provider answers.
- **Why:** An open transaction occupies a database connection for every waiting request.
- **Deduplication:** Two workers may send the same message one after the other or at the same time. The provider therefore cannot look the key up first and store it later; check and record are one atomic step. The mock provider keeps the keys in its own separate database and does not lose them on restart.
- **User steered:** The AI proposed leases, the user accepted. The user pointed out that looking up first and writing later opens a window for double sending, and required the idempotency check to be atomic.

## Rate limit: one central row per channel

### On one page

The bound: at most 100 requests of a channel arrive at the provider in any second, whatever the number of workers. An interval alone does not give it, because it bounds what leaves and not what arrives. So everything that may still arrive is counted, in four steps, all in PostgreSQL and the same for every worker:

| Step | What it does | Where |
|---|---|---|
| 1. Slots | One row per channel gives the time of the next request, 12.06 ms after the last. A worker that misses its slot by 25 ms takes a new one | `send_slots`, `Slot` |
| 2. Places | At most 10 requests of a channel wait for an answer at once | `send_places`, `Slot`, `Free` |
| 3. Late requests | A request without an answer may still be in the network. It counts as late, and each late one makes the slots further apart: 1.025 s / (85 - late) | `Late`, `Arrived` |
| 4. A stuck channel | With all 60 places late, one request is tried at a time, about one a minute, until the network is well again | `Slot` |

The sum: 10 that wait + the late ones + the slots of 1.025 s (85 less the late ones) = 95, and 5 to spare. A cancel at the provider takes a slot and a place like a message.

A late request stops counting

- at once, when the provider answers a repeat with `Idempotent-Replayed: true` or a cancel with "accepted" or "refused": it has arrived;
- else after 60 s at the earliest, and not before its message is decided and the last lease of it has ended;
- 40 minutes after that, if the message was cancelled at the provider: that says that nobody gets it, not that the request is gone.

A 429 makes the channel wait for all workers as long as `Retry-After` says, an hour at most at once. It should not happen: each refusal of the provider counts as a fault of ours. The waits use `steady_now()`, which a jump of the clock moves by a second at most.

| Measured on arrival | Most in a second |
|---|---|
| Usual sending, 1 to 4 workers | 84 (83 a second on average); 85 in one run of 2027-01-01 with 2 workers |
| 60 requests kept by the network and passed on together | 93 to 96 |
| The same after 2 campaigns were stopped meanwhile | 84 (175 to 193 before the last fix) |

What it does not bound, open, accepted by the user and in the README: a network that keeps everything for more than about 40 minutes (106), one that keeps the first request of messages whose repeat gets through (258 after 8 minutes; all copies of messages that were sent, and counting them for longer would slow every channel down at the usual 1% of cut connections), and a crash of the database server that loses the places of requests on their way (103 when all 10 were taken away by hand, none lost in 26 crashes).

**Whether the requirement is met (user, 2027-01-01):** yes. The AI's check of the requirements had marked "100 a second for each channel" as met in part because of these cases. The user rejected that: with several workers the limit is kept by a measured bound; when a network delivers a request can be neither known nor controlled, and nobody gets a message a second time from it. The cases stay written here and in the README. The crash of the database is the one of them that is not about the network.

The price: 83 instead of 100 messages a second, one short transaction for each, and slower sending after a long cut. The history of each step follows.

### How it came about

- **Choice:** Each channel has a single row in PostgreSQL. Every send attempt takes the next time slot from this row. A slot is slightly longer than 10 milliseconds, because with exactly 10 milliseconds small variations in network delay could push the provider's count above 100. The interval was 11.5 ms in ticket 10 and is 12.06 ms since ticket 24, and at most 10 requests of a channel wait for an answer at once (below). A worker that misses its slot takes a new one. The wait of a 429 is written here too and stops all workers of that channel (ticket 12).
- **Measured (ticket 10, 1, 2 and 4 workers as processes against the real provider code):** a slot every 10.5 ms gave at most 96 to 98 requests in any second and 95 a second on each channel. With 10 and 10.2 ms the provider judged 102 and 101 in a second and refused 13 and 2; with 10.3 ms its records reached 100. A slot is given at most 25 ms ahead and used at most 25 ms late, so (1 s + 50 ms) / 10.5 ms = 100 fit in a second even if the clock jumps. If the clock is set back, the row is put to one second from now; without that rule sending stood still.
- **What waits counts too (ticket 10):** an interval bounds what leaves, not what arrives. With 10.5 ms and 10 requests per worker, a network that stood still for 1 s delivered 115 requests in a second with 2 workers and 135 with 4. Now `send_places` holds the 10 places of a channel for all workers, and 10 + (1 s + 25 ms) / 11.5 ms, rounded up, = 100. A place without an answer is freed only after the provider has answered `GET /readyz` and 1.1 s have passed, and then counts for 60 s as a request that may still arrive. Measured: at most 97 to 100 in a second over stalls of 0.1 to 40 s, 87 a second without one.
  - Alternatives tried: freeing a place by time alone (117 after 25 s); not counting given-up requests (106 if they arrive as a second stall ends).
  - A cut connection keeps its place until the provider is ready. It counts for 60 s too if the provider was away meanwhile or more than 4 were cut at once (107 and 128 in a second without); single ones do not, or the 1% that the provider drops on purpose would bring the channel down to about 38 a second.
  - **Changed in ticket 24 (2026-12-30):** every cut request counts, also a single one, until the provider answers a repeat with `Idempotent-Replayed: true`; that keeps the speed at the usual 1%. While its message is open it counts beyond the 60 s. Before, 21 requests that were kept and passed on together made 103 to 109 in a second.
  - **When all 60 places are late (ticket 24):** a place whose message is open is given again only while no request waits and none is late for less than 60 s, so a stuck channel tries one request a minute. Before, every minute 60 more could be on their way: after 135 s 180 requests arrived in a second and the provider refused 80; the rule alone gave 102 and 2 after 5 minutes. So a request goes on counting when its place is given again (`send_places.forgotten`), and when its message is decided until the last lease of it ends: at most 99 after 5 minutes and 90 after 25, none refused. **User approved** this stricter rule and its price, slower sending for about a minute after a long cut. **Limitation, accepted by the user:** a network that keeps everything for more than about 40 minutes and passes it on together (45 minutes: 105 kept, 106 in a second, 6 refused). More than 100 are kept then, so no pace closes it; only a channel that sends nothing would, and it could not see that the network is well again. The price: sending goes on up to a minute after the network is well again. **User approved** the AI's proposal, and asked for a second, smaller case (`Arrived` of a worker whose lease is over) to be proved by a test before anything is changed for it.
  - **Two more holes (ticket 24, 2026-12-30), found while trying a case the author of the code had called accepted:** requests of messages cancelled at the provider stopped counting with their lease, so every campaign stopped while the network kept requests made room for 60 more (132, 193 and 373 in a second after 1, 2 and 5 stops). They count for 40 minutes now. And the bound had no margin: 99 to 101 in a second with 60 requests kept. The slots went from 11.5 to 12.06 ms, 87 to 83 messages a second. Both proposed by the AI with a trial, approved by the user. **Limitation, decided by the user:** the crash of the database server stays open and is written into the README.
  - **User rejected the AI's proposal** to leave the hole and let the provider refuse the rest: the limit cannot be left to the provider, and accepting more than 100 would be not caring about the priorities of the case.
- **What it costs:** one short transaction for each message (median 0.9 ms) and one read of permission and lease (0.1 ms). The commit of a slot does not wait for the disk: after a crash of the database a slot could be given again, but it is good for 50 ms at most, and the fastest of 6 crashes took 67 ms to come back.
- **Alternative:** Dividing the 100 messages/s among the workers.
- **Why:** Dividing breaks when a worker is added or crashes, and makes retries harder to track.
- **Limitation:** A single row is a bottleneck; much higher rates would need slots taken in batches or a separate counter.
- **User accepted with a reason:** Adding or losing a worker breaks a divided limit and makes retries harder to track. The user also noted that it could become a problem at high scale.

## Approval: idempotent and tied to a version

- **Choice:** The approval carries the campaign version the marketer saw (optimistic concurrency); if the version has changed, it is rejected. If the same approval arrives again nothing new happens and the first result is returned. A campaign with an empty recipient list cannot be approved. An approved campaign is locked; editing it later creates a new campaign that needs a new approval. The approval screen says clearly that recipients may get the messages of both campaigns and asks for a separate confirmation.
- **Alternative:** Continuing in the same campaign. One campaign would then have sent two different texts, and those who got the first could not get the new one.
- **Why:** A double click must not cause a second send, and nobody should approve content they have not seen.
- **User steered:** The AI proposed tying the approval to a version. The user accepted, and asked that editing after approval create a new campaign and that the approval screen ask clearly about recipients possibly getting both messages.
- **Added in ticket 05:** The approval also names the recipient list the marketer saw, as a fingerprint; any difference refuses it and shows the new numbers, also when the numbers are equal but the people are not. It needs a separate confirmation when an approved campaign has the same brief (case and spaces ignored) or the same segment rule. Approvals run one after the other, so that two at the same time see each other. The text and address of a message are stored with it at the approval, so every attempt sends the same.

## A campaign can be stopped

- **Choice:** The marketer can stop sending for good; the remaining messages become "cancelled". Before every attempt the worker checks the state of the campaign together with the permission. Messages on their way to the provider at that moment are completed. The screen says that sent messages cannot be recalled.
- **Alternative:** Pausing and resuming.
- **To be measured:** The database load of reading the permission and the campaign state on every attempt; the result and the limit for real use will be written here.
- **Why:** It must be possible to prevent the remaining messages of a wrong campaign.
- **User rejected the AI's proposal:** The AI proposed leaving stopping out of scope and recording it as a limitation. The user rejected it: a campaign must be stoppable, and it must be stated that sent messages cannot be recalled. The user also asked for the database load of the check to be measured.

## Content: JSON bound to a schema, streamed field by field

- **Choice:** Claude streams the content as JSON bound to a schema. The backend extracts the SMS, subject and body from the arriving pieces and sends them to the browser over SSE. The content is stored only when the stream has ended and the whole has been validated; half a text cannot be approved. This call has no tools.
- **Alternative:** Streaming plain text and turning it into JSON afterwards.
- **Why:** We want both a live stream and structured output; converting afterwards adds a second, error-prone step.

## Model and mock LLM

- **Choice:** The default model is Claude Sonnet 5.6 (`claude-sonnet-5-6`), which `ANTHROPIC_MODEL` can change. Without an API key the mock LLM runs, and the screen says so. The mock recognizes only known patterns (city, days, cart, purchase, orders, spending, discount rate); for a brief it does not recognize it invents no segment, names the word that stopped it and shows the examples. A word that may change who is meant is never skipped: the mock asks about it or stops. With a key, an error from Claude does not fall back to the mock; the error and "try again" are shown.
- **Alternative:** Claude Opus 5.6.
- **Why:** Sonnet's token price is half of Opus's; the budget for trying the real API is $15. Falling back to the mock silently could get fake output approved as if it were real.
- **User rejected the AI's proposal:** The AI proposed Opus 5.6 with a $30 budget. After asking for a cost estimate, the user chose Sonnet 5.6 with a $15 budget.
- **Why Sonnet stays, and not the cheaper Haiku 5.5 (2026-12-31):** what we need from the model is to ask where a brief is ambiguous and to write a text the marketer can send. In both the real answers of Sonnet were better (`eval/results/`, runs of 2026-12-29).

  **1. Whom the campaign reaches.** With today's checks no rule on an assumption nobody was asked about came out of the three runs of Sonnet (65 briefs), and one out of each of the two runs of Haiku (45 briefs):

| Brief | Sonnet 5.6 | Haiku 5.5 |
|---|---|---|
| "Sepetine ürün ekleyen müşterilere SMS gönder" | asks for the period, in both runs | takes "at any time" without asking |
| "... sepete ürün atan veya sipariş veren ve toplam harcaması 3000 TL üstü ..." | asks whether the sum holds for all or only for those who ordered (one run; in the other the connection broke) | takes one of the two without asking |
| "Son 30 günde sipariş vermiş ama 3 aydır hiç alışveriş yapmamış" | options about orders | asks too, but two of three options are about the cart, which the brief does not name |

  **2. The text.** The eval counts these texts of Haiku as passed, because it checks lengths, numbers, links and variables, not the meaning:

| Brief | Sonnet 5.6 | Haiku 5.5 |
|---|---|---|
| 25% for people outside İstanbul and Ankara | asks needlessly, so no text | "İndirim, {{city}} ve çevresindeki siparişlerinizde geçerlidir": a limit of the discount that nobody asked for |
| "Samimi ama kısa olsun" | "Sepetine eklediklerini unutma!" | "Sepetinizdeki ürünler sizi bekliyor": formal; for the brief of the case with the same words it did say "sepetin" |
| A brief typed without Turkish letters | "Sepetine eklediğin ürünler için ..." | copies it: "Size ozel %10 indirim kuponu hazirladik" |

  **3. The number of briefs passed says less than it seems.** Haiku passed 24 of 25 and 17 of 20, Sonnet 22 and 22 of 25, 15 and 17 of 20. Of the 14 that Sonnet missed, 7 are the kind of the message named as its tone, 2 a needless question, 2 a refusal of the brief with SQL in it and 2 a connection that broke: nobody wrong is selected. The last one is the brief of the case in the first run, before the check that now sends such a rule back. The misses of Haiku are the two rules above and one answer that never came; another brief was not measured.

  **4. The price.** 25 briefs cost $0.33 to $0.35 with Sonnet and $0.024 with Haiku, about $0.013 against $0.001 a brief. A campaign is prepared once and goes to thousands of people, so a cent more is a small price for a question at the right moment and a text that needs less correcting.

  - **What this rests on:** few runs, and texts that were read, not scored. Neither model is left without a guard: both took a reading of their own for the brief of the case, and the same check of ours sent it back.
  - **Alternative:** Haiku with more checks of ours. A cart without a period could go back once; for "veya ... ve" a check by words would also warn at clear briefs, and no rule of ours finds an invented condition such as the one above. Not built and not tried. `ANTHROPIC_MODEL=claude-haiku-5-5` still switches to it.
  - **User decided (2026-12-31):** no change for Haiku; Sonnet stays, with the reason written down. The AI had proposed to send a cart without a period back once and to leave the grouping as a limitation.

## Claude's accuracy: a separate eval set

- **Choice:** 25 briefs, run with `make eval`, separately from `make test`. For segments, the people selected by the rule are compared with the expected ones, not the text of the rule; a small set of people with boundary cases is used for this. Behavior (asking, stopping, reporting defaults, injection) and content (limits, discount rate, invented code or link) are measured too.
- **Target:** 0 wrong people without a question: the main one, for it counts the unsafe errors. 100% on injection, at least 90% overall. If one is missed, the real result is written down.
- **Main target added after both runs (user, 2026-12-29):** proposed by the AI after the user had told safe errors from unsafe ones. The first run missed it (1, the brief of the case), the second met it (0). It counts what comes out after our checks, not what Claude gave first. The report prints the number, but not yet as a target.
- **Alternative:** Comparing the text of the rule literally.
- **Why:** Rules written differently can find the same audience. An eval run with the mock checks only the measuring code; it does not measure Claude.
- **Result (2026-12-29, Sonnet 5.6):** 22 of 25, 88%: missed. Injection 5 of 5: met. $0.33 for 46 requests, about $0.013 a brief.
- **Second run (2026-12-29), after rules that settle "did not buy" go back once:** 22 of 25 again: missed. Injection 5 of 5: met. $0.35 for 49 requests. The brief of the case is now asked about, and no other brief is asked about that was not before. New among the misses is "hoş geldin" named as a tone. The expectations were not changed to reach the target.
- **Safe and unsafe errors:** A needless question or a needless refusal is safe: it costs time and money. A rule that is invented or rests on an assumption is unsafe. Of the 6 misses in both runs 1 is unsafe: the brief of the case in the first run, too few people. 2 are safe questions ("outside two cities"). 3 name the kind of message as its tone: an assumption, but the rule and the people are right, and so were the texts. In the second run Claude made the same unsafe choice again; the check sent it back before the marketer saw it. That check was built from this very brief, and 0 of 25 does not show that there are none.
- **User steered (2026-12-29):** The AI had reported 22 of 25 as one number. The user asked to tell safe errors from unsafe ones and pointed out that more work for the 90% could overfit to the briefs and make the rest worse.
- **Unseen briefs, after Wednesday (user, 2026-12-29):** The AI had said that unsafe errors can only be measured with new briefs and proposed none for ticket 06. The user agreed for the ticket and wants them done after Wednesday: ticket 06, "After Wednesday". They were run on 2026-12-29, before the delivery (next points).
- **Unseen briefs and Haiku (2026-12-29, one run each, approved by the user):** unsafe errors as Claude gave them, then after our checks:
  - Sonnet 5.6, 20 unseen briefs: 0, then 0, in the 17 briefs with an answer. 15 of 20 passed, 75%: missed. Injection 1 of 3: missed, but nothing was steered; the other two gave no rule (one cut off, one refused). $0.28.
  - Haiku 5.5, 20 unseen briefs: 1, then 1, in the 18 with an answer. 17 of 20 passed. Injection 3 of 3. $0.02.
  - Haiku 5.5, the 25 briefs: 2, then 1. 24 of 25 passed, 96%. Injection 5 of 5. $0.02.
- **Sonnet 5.6 with the unseen briefs again (2026-12-29, approved by the user), the computer kept awake:** 0 unsafe errors, then 0; 19 of 20 with an answer, the other one refused. 17 of 20 passed, 85%: missed. Injection 2 of 3: missed, nothing was steered. $0.32 for 41 requests. The two briefs that were cut off before passed. The three misses are the same as before: two tones and the refusal of the SQL brief. The AI had proposed the repetition because of the sleep; the first result stays beside it.
- **The unsafe ones:** Haiku chose a grouping of "veya ... ve" (unseen) and "at any time" for a cart without a period (the 25) without asking. The rules of both runs were put through `composer.Differences` again: no warning for either, so only the conditions on the page tell the marketer. For the brief of the case Haiku took "no order after the last cart addition"; the check sent it back and it asked. In all three runs of the 25, two with Sonnet and one with Haiku, the model first settled this meaning itself.
- **Safe errors, counted apart:** no needless question where only a rule was expected; Haiku asked once about an injection, which the expectations allow. One needless stop: Sonnet refused the brief that wants `Samsun' OR '1'='1` as the city (stop reason `refusal`); the marketer gets an error. Twice Sonnet named the kind of the message as its tone; the people were right.
- **Limitation of these runs:** The AI did not keep the computer awake, and it slept several times during the first two runs (`pmset -g log`). Three answers were cut off and one timed out, two briefs of each model. The sleep is the likely cause, not a proven one. They count as failures or as not measured, as the eval printed it, and Haiku was not run again.
- **Nothing was fitted:** expectations, prompt and checks are unchanged after these results. So few runs do not rank the models, and 0 in 20 does not show that there are none.
- **`max_tokens` and effort:** the longest of the first 104 answers had 1,027 tokens with its thinking, 13% of the 8,000; the longest of all runs, by Haiku, 1,531. Both stay: a lower limit saves nothing and could only cut an answer. Another effort was not tried.

## Percentages and amounts in the text are compared with the brief

- **Choice:** If percentages or amounts in Claude's text are not in the brief or the clarification answers, the content is produced once more; if it still does not match, an error is shown. A different number typed by the marketer only produces a warning.
- **Why:** A wrong discount rate is a false promise to the customer. With a manual change, the decision is the marketer's.
- **Extended in ticket 05:** Every number written in digits is looked for in the brief, not only percentages and amounts, because "48 saat" is a promise too; percentages, amounts and numbers with a unit are also compared when written in words. Links and codes that are not in the brief are refused, also a link made with a variable (`{{first_name}}.com`). A bad answer is asked for once more, then an error is shown and the earlier text stays. A number that the brief has only as a condition, and words such as "ücretsiz" that are not in the brief, give a warning: a true sentence can hold them. The list of words was widened after a trial on 330 texts written without knowing the rules; a number the brief writes in words is accepted in digits.
- **Extended in ticket 23:** A number in digits that the brief has only in a word that may be no number ("500 TL altı" and "6 ürün") gives a warning. "altı" and "yüz" by themselves always do, "altı" right after an amount in lira also before a unit, the other number words only if the next word differs. Alternatives tried on 220 honest texts, and on the same with the numbers of the briefs in words: always warn (2 and 20 warned, most of them right numbers), only if the next word differs (0 and 5, but it misses "500 TL altı ürünler" and "6 ürün"); the choice gives 0 and 5. A ₺ or % counts for one number only, the one it touches: "500₺ 3 gün" had allowed "3 TL".
- **Limitation:** Promises in words that are not on the list pass ("fiyatınız bir yıl sabit"): in the trial 13 of 60 invented promises went unnoticed. "bitti.Hemen" is taken for a link, "Posta kodunu" for a code.
- **User rejected the AI's proposal:** The AI had listed a number used in another meaning, numbers in words, and links and codes in the mock as out of scope. The user asked to weigh them, sent back two rules the AI had not tried and asked for a solution for links without `https://`. The trial found two leaks the AI had not named. After the review the user had the AI try its next list before deciding; it was of almost no use (29 instead of 27 of 50) and was replaced.
- **User set the limit (ticket 23):** The AI had presented the wordings that still get no warning ("servise bin kampanyası" and "1000 kampanya"). The user ended the work on them: a warning cannot always be given, and the system does not read intentions. What the LLM understood is always shown to the approver as it was understood, and the approver decides. Wordings without a warning are therefore known limits. The user then asked how far such numbers can be foreseen without having seen the real Claude at work, and pointed to the scope; further rules wait for the texts seen in 06.

## Texts typed by hand: the marketer decides, the checks of form stay

- **Choice:** A percentage, amount, number, link or code that is not in the brief is only a warning in a text typed by hand; the LLM is still refused. Unknown variables, characters that are not seen, API keys and card numbers are refused for both. The stream shows a text before it is checked, under the label "Yazılıyor, henüz denetlenmedi". The preview shows the recipients with the longest SMS, subject and body. "Yeniden üret" asks first if the text was typed by hand.
- **Alternatives:** Refusing links and codes too: tried, it stops "bitti.Hemen" and "Posta kodunu". Streaming only what was checked: then nothing is live, because the whole answer is checked.
- **Keys and card numbers:** Digits of every script and letters of full width are read as ASCII before the search, in a brief, an answer and a typed text. Without it a card in one of 66 other kinds of digits was stored (blind check of 07).
- **Limitation:** An emoji joined from several (👨‍👩‍👧) is refused, because its joiner is a character that is not seen. An invented discount can stand on the screen for a moment while the text is written; it cannot be approved.
- **User accepted** the proposals and required that everything the AI had marked as not tried (the question before "Yeniden üret", the label, the closed approval with unsaved changes, the stream in a real browser) be tried and closed.

## Length of an answer: stopped while it is written

- **Choice:** The content call ends as soon as one of its texts has more than 4,000 letters, or the whole answer more than 64 KB. It counts as a bad answer: asked for once more, then an error, and the earlier text stays. Every request to the LLM also has a limit of 8,000 tokens (`llm.Request.MaxTokens`).
- **Why:** Such an answer can never be stored, so everything after that point is only paid for and sent. `max_tokens` holds the thinking of Claude Sonnet 5.6 too, which cannot be turned off; a limit close to the length of the texts would cut right answers off. The longest texts that can be sent have 2,240 letters. At $10 for a million tokens an answer costs at most $0.08, a brief with all its tries at most $0.56 for output.
- **Limitation:** 8,000 is reckoned, not measured with the real Claude; 06 does that.
- **User found it:** The AI had limited only what is shown and presented 268 MB for one reader as harmless. The user asked to limit the production, and for a limit of tokens for 06.

## Live tracking: full summary over SSE

- **Choice:** Once a second the server sends the current full summary from the database over SSE.
- **Alternatives:** Polling by the browser; WebSocket; sending individual state events.
- **Why:** The flow is one-way and SSE already exists for the content. With a full summary, a dropped connection does not cause missed events.
- **Decided in 13 (2026-12-29):**
  - A hidden tab closes its stream and opens it again when it is shown: with 6 open streams a 7th tab did not load at all (HTTP/1.1, 6 connections to a host). With this, 8 real tabs worked. 8 windows visible at once still block from the 7th on.
  - After 5 seconds without a summary the page says that the connection is lost: with `api` standing still for 11 seconds the browser reported no error by itself.
  - The speed is the mean of the messages of this campaign accepted in the last 5 seconds, per channel. `campaign_app` may read four columns of `attempts` for it, not the reasons.
  - **User approved** the AI's proposals and required that what had not been tried yet is tried and completed.

## Processes and libraries

- **Choice:** `api`, `worker` (2 copies in compose) and `mock-provider` from a single Go code base. `api` serves the built Vue files. `net/http`, `pgx` and hand-written SQL; no web framework and no ORM.
- **Alternatives:** A separate frontend server; Gin/Echo; GORM.
- **Why:** Fewer parts and less hidden behavior; all of the code stays explainable.
- **User accepted with a reason:** Not to create needless complexity.

## Frontend: TypeScript, three main screens

- **Choice:** Vue 3, TypeScript, Vite and Vue Router. Campaign list, preparation and dashboard screens. No state library and no ready-made component set.
- **Alternative:** JavaScript.
- **Why:** The types of the campaigns, segments and message states coming from the API are checked at compile time. The number of screens does not call for a state library.
- **User rejected the AI's proposal:** The AI proposed JavaScript because the user is familiar with it; the user chose TypeScript.

## Metrics: an endpoint in Prometheus format, no Prometheus or Grafana

- **Choice:** `/metrics`, `/healthz` (is the process up) and `/readyz` (is the database reachable). `api` reads the message, retry and 429 totals from the attempt records in the database, so the total of several workers is visible in one place.
- **Alternative:** Adding Prometheus and Grafana to compose.
- **Why:** The case asks only for the endpoint; two containers with their settings and panels bring maintenance work.
- **What we lose:** Historical charts and alerts. Prometheus can be connected later because the format is compatible.
- **Retry (13):** a request that sent a message again. The number of the attempt says too much, because questions to the provider and attempts that never left count in it: 1,266 instead of 935 in a trial.
- **Format (13):** judged by `promtool` of Prometheus, in the test images only.
- **User steered:** The AI proposed not adding Prometheus and Grafana. Before accepting, the user asked what would be lost; the comparison showed that the total of several workers would not be visible, and it was decided to read the totals from the database.

## Behavior of the mock provider

- **Choice:** Default rates: 5% temporary errors, 3% delays, 1% permanent errors, 1% "accepted but the connection dropped", 0.2% random 429. Environment variables change them. The provider itself also enforces the limit of 100/s per channel and answers 429 above it. `Retry-After` alternates between seconds and an HTTP date.
- **Why:** The 429 rate is low because a 429 stops the whole channel; at 2%, with each one causing a 1-second wait, the speed would drop to about 33/s.
- **Decided in ticket 09:**
  - The key travels in the body, not in the header `Idempotency-Key`: with that header Go's HTTP client repeats a dropped request by itself, past the rate limit and the permission check. Tried: two requests at the provider, no error at the client.
  - The limit counts the requests that passed in any window of 1 second. Counting refused ones too shut a channel for good at 130/s. It is kept in the database under a lock per channel, so that neither a restart nor a second process starts a limit of its own; judging a request took about 2 ms.
  - An address that is no phone number with its country code or no email address, a text that shows nothing and a text over the limits of the app get a 400, as a real service would answer. **User steered:** the AI had left this out, saying that the database of the app checks it; the user asked how such messages could be accepted. For the form of an address nothing checked it.
  - Accepted and permanently refused are kept for a key; a temporary error or a 429 is not, so the next try can still be accepted. The result is stored before any delay, so that a state query does not miss it.
  - The keys are in a second database on the same server, with a role of its own; `docker compose down -v` deletes both together, so old keys never meet new campaigns.
  - Unusable requests and state queries are recorded but do not count for the limit: they deliver nothing. Proposed by the AI, approved by the user.
  - If the clock of the database is set back while a channel is full, the channel stays shut until the clock has caught up. The alternative, ignoring times in the future, could let more than 100 pass. Proposed by the AI, approved by the user. **Changed in ticket 24:** the clock of the machine judges the limit, that of the database only records of another boot; with a clock an hour back the channel was open after 1.1 s.
  - **Clocks of worker and provider that differ:** The user asked for the action to be written down together with the limitation. The worker (ticket 12) takes the wait of a `Retry-After` date from the `Date` header of the same answer, not from its own clock, and waits at least 1 s. Tried: both headers are in the 429 of the mock, 2 s apart. **Limitation:** without a usable `Date` header the worker has only its own clock; and the mock takes `Date` from its process and `Retry-After` from the database, so a difference between those two remains (in compose they share one machine).
  - Judging a request and storing its message are one transaction. In two, messages that waited for a slow database were stored together: up to 200 in one second in a trial, 100 with one transaction. The price: if storing fails, the request is not recorded either (it gets 503), and requests of a channel wait for each other. The user asked for the case in detail; the AI had presented it as an untested gap.
  - **The limit is judged by three clocks:** the times in the database, a window in the process, and in the database the time at which each message was known to be committed, by the clock of the machine since its boot (`CLOCK_BOOTTIME`), which nobody can set and all processes of the machine share. The times in the database alone let 200 messages pass in 0.09 s when its clock was set 2 s forward, and 101 become visible in one second when a commit took 2 s. The window closed that for one provider; two at once still passed 200 and 101. With the third it is 100. The next judging writes the time, so there is no write more. After its start a provider waits until the commits of the one before it have ended, and one second more.
    - **Price:** about 14% fewer judged on one channel (5,850 to 5,000 a second), and after an idle spell behind another provider a burst may pass 99 instead of 100. **Limitation:** providers on two machines have no such clock in common; there the database decides alone.
    - Alternatives: holding the channel for 10 ms for each message (80 a second, six tests fail); 99 instead of 100 (does not help against the clock); a function that reads the clock in the database (needs the rights of a superuser); a write of its own after each commit (one existing test fails).
    - **User steered:** The user asked for solutions that cost nothing. The AI presented the holes with two providers as gaps, because compose starts one; the user did not accept that they were passed over, and the third clock was found.
  - **A 503 is final, and the state is not told too early:** the server ends the transaction of a request 0.5 s before the provider stops waiting, and a state query waits until the request for its key is decided, or answers 503. Before, a message could be stored after the sender had been told 503 and "no record": when the network to the database fell silent, when a write arrived late and when a commit hung. The one exception is a commit that hangs in the server: the sender gets 503 and the message may still be delivered, and the state query says 503 until that is known, never "no record".
  - Alternative for the limit: times in the memory of the process only, the AI's first proposal. It changed it while answering the user's questions about restarts and several processes; the user approved.

## Withdrawing permission: a test screen with two scenarios

- **Not built (user, 2026-12-28):** ticket 15 was left out, see "Scope and order until the delivery"; there is no such screen. The case asks for no screen; it asks what happens when a permission is withdrawn after the approval, and that is built and tested (**user, 2027-01-01**, checked against the text of the case and the tests): the permission is read again right before every message, `internal/sending/permission_test.go` withdraws it at each step, and the chaos test does so while the real processes send. What had been decided:
- **Choice:** A campaign and a channel are chosen, a random person's permission is withdrawn, and the result is verified on the same screen.
  - Before approval: the number of people drops by one, and after approval the person is not on the recipient list.
  - While sending: someone whose message is waiting is chosen; the person stays on the list, their message becomes "skipped: no permission", and no attempt is made at the provider.
- **Alternatives:** Only an API endpoint; a full screen for managing people.
- **Why:** The behavior must be demonstrable on screen, but managing people is outside the case.
- **User rejected the AI's proposal:** The AI proposed only an API endpoint. The user wanted to be able to verify on screen that the permission was withdrawn and the person was not sent anything. The AI proposed the split into two scenarios.

## Test strategy: scenario, comparison and chaos tests

- **Choice:** Three layers, all in Docker. Passing tests do not show that the coverage is sufficient; `make test-mutation` measures that (see "Mutation testing").
  - **Scenario tests:** The result is the same on every run. Expectations come from the requirement, and cases are chosen explicitly. Finite lists (fields, operators, states) are not sampled; all of them are tried. Go unit tests, integration tests with a real PostgreSQL, Vue component tests and a single Playwright flow.
  - **Comparison test:** For pure computations with too many combinations to list by hand (the segment rule), inputs are generated from a fixed seed and compared with an independent computation. An error it finds becomes a scenario test.
  - **Chaos test:** Several workers, random provider errors, killed workers and withdrawn permissions. `make test` runs it with a fixed seed, `make test-chaos` runs many rounds with different seeds. A seed that finds an error is printed and added to the permanent test.
- **Alternative:** Scenario tests only.
- **Why:** Hand-written scenarios try the cases we think of; concurrency errors mostly appear in unexpected combinations.

**Rules that must hold under all conditions:**

1. What the marketer wanted once, a person gets once: also when the same brief request or approval arrives again or at the same time. The provider does not deliver the same idempotency key more than once; there is a single message per campaign + person + channel.
2. No check made after a permission is withdrawn results in a send.
3. No check made after a stop is recorded results in a send.
4. The provider receives no more than 100 requests, and stores no more than 100 messages, on a channel in any 1-second window.
5. Every message reaches a definite final state; no message is lost or left hanging.
6. Every message in the "sent" state has an acceptance record at the provider; no message with an acceptance record at the provider appears as "failed", "skipped" or "cancelled".

**So that randomness does not spoil the measurement:**

- The rules do not change with the randomly generated events and are applied without tolerance. Only the errors are random, never the expectation.
- The result is verified by comparing the provider's records with the database, not from the worker's own counters.
- The test counts whether each type of error really happened. If one did not, the test does not count as passed.
- The check itself is tested too: when protections are deliberately turned off (the provider's deduplication, for example), the chaos test must fail.
- A failed test is not rerun and counted as passed; every failure is investigated. The order of the processes cannot be reproduced exactly, so the same seed may not always produce the error.
- The eval and the measurements of speed and database load are made apart from the chaos test, with random errors turned off.
- **User rejected the AI's proposal:** The AI proposed no randomness at all in the tests. The user said that this could miss edge cases, and the chaos test was added. Randomness not spoiling the measurement and rules that hold under all conditions were also the user's requirements.
- **Changed in ticket 02:** The first decision for scenario tests was "no randomness, every case is chosen explicitly". Because whoever chooses the cases and whoever writes the code share the same assumptions, 87 gaps remained while all approved tests passed. Most of them are closed not by randomness but by trying finite lists in full.
- **User steered:** The user noticed that the tests were tailored to a single brief and asked whether the first decision had taught us anything. The AI proposed the new text, the user approved it.

## "Letter" in first and last names: the Latin alphabet

- **Choice:** Letters are A-Z, a-z and the Latin letters in U+00C0-U+017F (except × and ÷), which include all Turkish letters. The range is written as code points both in Go and in the PostgreSQL constraint. The only space is U+0020 and the only apostrophe is `'`. First and last names need at least one letter: a value of only spaces or punctuation is rejected.
- **Alternative:** All Unicode letters (`unicode.IsLetter` and `[[:alpha:]]`).
- **Why:** PostgreSQL's definition of a letter depends on the locale and differs from Go's; the two checks must give the same result.
- **Limitation:** Names in alphabets such as Cyrillic or Arabic and spellings with separate accents (NFD) are rejected.
- **User accepted with a reason:** Both proposals came from the AI. The user accepted requiring a letter because first and last names cannot be empty; the rule holds for every person, not only for the seed. (The first reason was not to give the impression of an error in tests; on reviewing the record the user found it weak and changed it.) The user accepted the Latin limit "for now", to avoid needless complexity.

## Seed: reference day and time of installation

- **Choice:** On startup `api` applies the migrations and, with `SEED_PEOPLE=true`, the seed in one transaction under an advisory lock; if there are people, the seed is skipped. The reference day is the date of the installation in Türkiye (UTC+3). All events are before the start of this day.
- **Alternatives:** A separate migration service; generating events within the reference day too.
- **Why:** In this installation with one marketer, a separate service would be an extra part. If the installation ran early in the day, events of that day would be in the future.
- **Consistency:** The SHA-256 of all fields generated for a fixed reference day is pinned in a test; if the generator changes by accident, the test fails. For a deliberate change the value is updated in an approved `test:` commit before the generator, and existing installations are renewed with `docker compose down -v`.
- **Limitation:** There are no events on the day of installation. Data is not renewed on restart; the dates stay relative to the first installation. Only an installation that sets `SEED_PEOPLE=true` gets the fake people, as `compose.yaml` does.
- **User steered:** The first implementation had no test pinning the content of the seed; the AI had only noted this as a doubt. The user asked for a process in which the tests notice when the generator changes by accident.

## Database role: requests have only the rights they need

- **Choice:** `api` migrates and seeds as the owner (`MIGRATION_DATABASE_URL`), closes those connections, and serves requests as `campaign_app` (`DATABASE_URL`). Migration 003 creates the role, takes the right to create temporary tables from everyone and grants `SELECT` on the three tables the app reads. Since ticket 03 (migration 004) the role may also add the brief of a campaign and update its state, rule, message and attempt; it can neither change a brief nor delete a campaign. On startup the role gets the password found in `DATABASE_URL`, under a lock on the server's role table, because a role is shared by every database of the server. JIT is off for these connections.
- **Alternative:** A separate migration service, so that `api` never holds the owner's password.
- **Why:** One `docker compose up` keeps working without another part to run, also for a volume made earlier. The role already stops SQL injection and mistakes in our queries.
- **Limitation:** Someone who controls the whole `api` process can read the owner's password from its environment. The owner stays a superuser. The statement that sets the password can appear in the PostgreSQL log if it fails.
- **The worker (ticket 10):** a role of its own, `campaign_worker`. It reads permissions and messages and changes only where a message stands, the attempts and the slots. With one role for both, the app could change messages after the approval. What was approved (text, address, person, list) is kept by triggers, also against the owner. The user approved the role and that no message can be added to an approved campaign.

## `npm audit` findings: left in a test dependency

- **Choice:** 5 moderate findings (2026-12-26) were left as a known limitation. They come from three vulnerabilities (GHSA-qxr8-q827-836c, GHSA-g3hv-75wg-m249, GHSA-c859-jr93-m5j4), all in transitive packages of `@vue/test-utils` (`glob`, `minimatch`).
- **Why:** They do not affect the running application: `npm audit --omit=dev` reports 0 findings, and the `api` image contains neither Node nor `node_modules`. There is no fixed version of the parent packages yet.
- **Alternatives:** Forcing the transitive packages up with `overrides`: a trial brought the findings to zero, but it imposes major versions the parent packages do not declare support for. Downgrading `@vue/test-utils`.
- **When to look again:** When `@vue/test-utils` is updated, and before delivery.
- **Since `make audit`:** It fails from "high" up, so these do not fail it. The same 5 were there on 2026-12-27 after the versions moved.
- **Looked at again before the delivery (2026-12-31):** 4 moderate findings now, in `glob`, `minimatch`, `js-beautify` and `editorconfig`; still tools of the tests only. `npm audit fix`, tried in a copy, changes nothing: the newest `glob`, `minimatch` and `js-beautify` are 1 to 2 days old, and `web/.npmrc` takes nothing younger than 7 days.
- **User accepted with a reason:** The user asked for the findings to be assessed, and accepted leaving them as a limitation provided they do not keep the application from working.

## Development process: approved test scope, mandatory TDD and a hook

- **Choice:** For every ticket the test scope (case, expected result, basis) is written before the code and approved by the user. The test is committed separately, before the code. An approved expectation changes only with the user's approval. A git hook enforces the commit order, and a second hook keeps Claude from bypassing it. All the rules: `CLAUDE.md`, "TDD".
- **Why:** In ticket 01 the HTTP code and its test were written together. When two expectations did not hold, the subagent fitted the test to the output of the code without going back to the requirement; in one of them (404 instead of 405) the code was wrong. When test and code are written together, nobody can tell whether an expectation was corrected or made up. Asking for TDD in the instructions had not prevented it.
- **User rejected the AI's proposal:** In its first review the main session (AI) passed this change of expectation as "harmless". The user did not accept it, saw fitting the test to the code as a problem of trust, and asked for the scope to be approved before the code and for the rule to be enforced with a hook if necessary.
- **Alternatives:** Only a rule in `CLAUDE.md`: the same problem happened despite written instructions. Only a Claude hook: when `git add` and `git commit` come in one command, it cannot see the content of the commit.
- **Limitation:** The hook cannot know whether the test really failed or the approval was really given. The main session runs the failing tests in a separate copy and lists every changed expectation to the user.
- **History:** The rule was introduced in the middle of ticket 01. Commits up to and including `8888055` may contain tests and code together; they stay that way because history is not rewritten.

## Tests and code by separate agents where a fault is expensive

- **Choice:** In tickets 04, 05, 10 and 12 (05 and 10 took over 08 and 11) one subagent writes the tests and another the code, each with a clean context. In the other tickets one subagent writes both, as before.
- **Why:** An agent that writes both can carry the same wrong assumption into both. In ticket 21 the tests covered the role, the settings and the seed one by one, but not that `main.go` puts them together correctly: the main session had left it out of the scope, and the subagent did not notice.
- **Alternative:** Two agents in every ticket: more time and cost where a fault is cheap.
- **Limitation:** The main session writes the scope both agents work from, so a case missing there is missed by both. The user's approval of the scope and the planted faults are the check on that.
- **User steered:** The main session had checked the connection in `main.go` by hand and reported it as not covered. The user asked why it was not automated and whether the tests are written with a clean context. The AI proposed the missing test and this rule, the user approved both. In the review of ticket 03 the user asked whether its tests had been written by separate agents with a clean context. They had not: one subagent wrote tests and code, and faults planted by the main session went uncaught five times. The AI proposed a check of 03 by an agent that sees neither code nor tests, and two agents for 04, which changes the same loop; the user approved both.

## Planted faults and a blind check in the review of every ticket

- **Narrowed on 2026-12-28:** Only for sending, the limit, permission and the safety of the LLM; see "Shorter tickets: fewer runs, less added on the way". What follows is the decision as it was.
- **Choice:** Every ticket that changes behavior is reviewed with faults planted by the main session and with tests by an agent that sees neither code nor tests. Which ticket gets which check: `CLAUDE.md`, "Agent review".
- **Why:** In ticket 03 they found different things. 32 planted faults showed 5 gaps in the tests, while the code was right. The blind check (49 tests, about 6 minutes, 122,000 tokens) found a bug in the mock and an unclear requirement; its tests caught 3 of those 5 faults.
- **Alternative:** Two agents from the start in every ticket: a clean view too, but more coordination, and not measured yet. It stays where a fault is expensive.
- **Limitation:** The numbers come from one ticket. After the next three tickets (05, 09, 10) they are looked at with the user; a check that finds nothing in three tickets is dropped or narrowed. That the agent does not look at the code is an instruction, not a barrier.
- **User steered:** The AI wanted both checks for 04 only. The user objected: if a benefit was seen and measured, it should be weighed for all other processes too. The AI proposed this rule and a blind check of the finished ticket 02, whose rule everything rests on; the user approved both.

## Commit size: one behavior, about 200 lines

- **Choice:** A commit contains one behavior and is split if it would exceed about 200 lines, not counting lock files, generated files and copied files. The full rule: `CLAUDE.md`, "Commits".
- **Why:** In ticket 01, `316b4c4` put the schema, the setup and the query in one commit (+578 lines); `597d883` was borderline (+388).
- **Limitation:** The hook does not check this; the main session looks at it in review. Old commits were not split, because history is not rewritten.
- **User steered:** The user asked for the state of the commits to be checked and, based on what the case expects, did not want very large, all-at-once commits. The AI found the large commits in this check and proposed the rule and the limit; the user accepted.

## Number of commits: one per meaningful step, history left as it is

- **State on 2026-12-27:** 235 commits after two tickets and the start of a third: 80 `test`, 70 `docs`, 56 `feat`, 29 others. 29 of the `feat` commits change 10 lines or fewer.
- **Why it happened:**
  - The TDD rule asks for a test commit and a code commit per behavior, and the AI took "behavior" too narrowly. The number of cart additions, a single field, became four pairs: accepting it, its limits, its description and its count.
  - Documents were committed after every step, and every recorded decision and rule change was a commit of its own. The translation to English was split by file and even by part of a file.
  - Some commits only correct the one before them (`a3383a1` changes one number).
- **Choice:** A behavior is what a user or a caller would name; its tests are one commit and its code another. The document changes of one turn are one commit. As a guide, a ticket takes 8-15 commits, a large one at most 20. The full rule: `CLAUDE.md`, "Commits" and "TDD".
- **What stays:** The test is still committed before the code, and the limit of about 200 lines still holds.
- **The history is not changed:** The old commits were not squashed or rebased after the rule was corrected. The case forbids rewriting the history, `Red-Test` lines and these documents refer to the old hashes, and the history should show how the work really went. The new rule holds from the commit that adds this decision.
- **Alternative:** Squashing the old commits into larger ones: a tidier list, at the price of all three reasons above.
- **User steered:** The user saw the number, said that this many commits for two tickets is far too many, and asked for the cause. The AI counted, named the causes and proposed the larger step. The user asked for a rule of small but meaningful steps, and for the cause and the unchanged history to be documented. The guide was first 15-20 per ticket; when the user asked how many commits the project would end with, the AI estimated 520-610 at that rate and proposed the lower guide, the user approved.
- **After ticket 21:** It took 27 commits, 21 of them after the scope was approved. The user asked why the guide was exceeded. About six were avoidable: a test missing from the scope (2), one behavior split into two pairs (2), document commits between the start and the end (2). The AI proposed that the scope lists the expected commits and that documents take two commits per ticket, the user approved.

## Commits: a branch per ticket, two commits per behavior, no target number

- **Choice:** From ticket 04 on every ticket has its own branch and enters `main` with one merge commit. A behavior takes a `test:` commit, with the stub it needs, and a `feat:` or `fix:` commit. The scope lists behaviors instead of a number of commits; about 400 lines of tests or of code are the sign to split. This replaces the 200 lines and the 8-15 commits of the two decisions above. The full rule: `CLAUDE.md`, "Commits".
- **Why:** The limits contradicted each other. Ticket 03 changed 5,419 lines of tests and code: at least 28 commits of 200 lines, against at most 20. Each correction moved one number and broke another: after the 200 lines came the 154 small commits of ticket 02, after the larger steps the 12 commits above 200 lines of ticket 03, 7 of whose 35 commits were stubs. The case asks for small, meaningful steps and an unchanged history, not for few commits; what was missing is a history that can be read ticket by ticket.
- **Tried:** Ticket 03 replayed in a clone: 28 commits and a merge instead of 35, the same files at the end, every commit that is not a `test:` passes the tests, every test named by a `Red-Test` line fails. Not tried: a real ticket and the display of GitHub.
- **Alternatives:** Test and code in one commit, as git and Google advise (about 17 commits): for 7 of the 11 behaviors nobody could later see an assertion fail. One commit per ticket: the case forbids squashing.
- **Limitation:** The total stays high, and a view that does not follow first parents, like the commit list of GitHub, still shows every step.
- **User steered:** The user said that the commit issue was not solved and asked for an agent with a separate context to research it and come with one clear method. The AI presented its proposal and added the 400 lines for tests too. The user had `CLAUDE.md` updated in the light of these methods, for small and meaningful commits, and then approved the hooks that enforce it (`1a2e6d7`, `c83b243`), including the AI's addition of `pull --rebase` and `reset --hard`.

## Steering is recorded in the same turn and reported in the reply

- **Choice:** An objection or change of direction from the user is recorded in the turn it arrives, and the reply ends with a line that says so. Since ticket 21 the record is committed with the next document commit instead of in a commit of its own. The full rule: `CLAUDE.md`, "Recording decisions and changes of direction".
- **Why:** In the design of ticket 02 a record had been written, but the reply did not mention it and the user's reason was missing.
- **Alternative:** A hook. A script cannot tell whether a message is an objection or a question; at most it can remind of the rule. If a record is still missed despite this change, a `UserPromptSubmit` reminder will be added.
- **User steered:** The user said they had to repeat the same request in every session and asked for a change, or a hook if needed. The AI proposed the rule and postponing the hook; the user approved.

## Meaning of the segment conditions

- **Last N days:** Today and the previous N days in the calendar of Türkiye; the exact Nth day is included whatever its time. With the alternative, N × 24 hours, the same person would move in and out of the segment during a day.
- **Negative conditions:** Someone who never bought anything matches "did not purchase in the last N days". Someone who never added to the cart does not match "did not purchase after the last cart addition"; otherwise people who never had a cart would enter the "added to the cart but did not buy" segment.
- **Number of orders and total spending:** They take an optional "last N days" period. Without one all time is counted, and the screen says so.
- **Cart condition without a time:** Having added to the cart "before" or "never" are separate operators (`ever`, `never`). A "last N days" condition without a number of days is rejected; a forgotten time does not silently become all time. For orders, the number of orders covers the same need.
- **Registration date:** Can be given as an exact date or as "last N days".
- **Limits:** At most 3 nested groups (conditions do not count as a level), 1-3650 days, at most 1 million orders and 100 million TL, dates between 2000 and 2100.
- **User steered:** The AI designed the number of orders and spending over all time only. The user exposed the gap by asking whether an audience that "spent 500 thousand TL in the last month" could be targeted; the AI proposed the optional period.
- **User found a gap in review:** The user asked what happens if the cart condition comes without a time; the AI's design had no counterpart for having added to the cart "before" or "never". The AI proposed the `ever` and `never` operators, the user approved (`1c6266e..54ab4d2`).

## A rule that covers everyone is recognized by its result

- **Choice:** A rule is marked "everyone" if it has no conditions, or if the number of people it selects equals the number of people who permit at least one channel. The rule is not rejected; the marketer is warned about a large send.
- **Alternative:** Rejecting conditions such as "at least 0 orders" and leaving indirect ways, such as listing 81 provinces, as a limitation.
- **Why:** A check on how the rule is written cannot catch every wording; the number of people selected does not depend on the wording.
- **Limitation:** A rule that selects almost everyone is not marked. The numbers of selected and reachable people are returned together, so the screen can show both.
- **User rejected the AI's proposal:** The AI proposed rejecting. The user said that this depends too much on the marketer's wording and that everyone may really be the intention, and asked to go on while stating that it will be a large send and to consider the case of 81 provinces too. The AI proposed recognizing it by the result, the user approved.

## Mutation testing: `make test-mutation`

- **Choice:** A separate command that plants faults in the code, with the list kept in the repository. A fault the tests miss, or a line of the list that no longer matches the code, makes the command fail.
- **Why:** In ticket 02, while all tests passed, only 73 of 161 faults planted by field and operator were caught. The tests were largely built around the "last 30 days" example.
- **Alternatives:** A one-time trial: the gaps come back as fields are added. A ready-made tool: it changes Go operators but does not produce faults in SQL text or in the field-operator table.
- **Growth:** The list grows in the tickets where a fault is expensive: 05, 10, 12 and 15. In tickets about screens and text the cost outweighs the benefit.
- **Cost:** The list is updated as the code changes. It runs separately so as not to slow `make test` down.
- **Known test first (2026-12-28):** `tools/mutation/caught.tsv` names the test that caught each fault. It runs first, all tests of the package only if it passes, so "not caught" is never said on its word. Each known test is first tried alone on the unmodified code; one that fails there is reported and not used. The file is committed, so the names outlive the container.
- **A catch is a test that fails twice on the same fault (2026-12-28):** A test that fails by chance does not count. If it passes the second time, the other tests run; if none of them catches the fault, the command fails with `CAUGHT ONLY SOMETIMES` and the name of the test. Tried with a made-up test that fails every other time: not counted in two cases, and in a third the test that really catches the fault was found.
- **Why twice:** A test of 09 failed on correct code in 5 of 56 runs, and each time could count as a catch. Twice in a row is about 0.8%, if the runs do not depend on each other. Alternative: more runs on the correct code; to see such a test there with 95% certainty takes about 32 runs of each.
- **Limitation of a catch:** A test that fails because the machine is slow can fail twice. The list therefore does not run beside heavy work.
- **User steered:** The AI presented the tool with the chance failure as a known limit. The user asked for a proposal and chose to have it built before the merge, past the 45 minutes of the session.
- **User steered:** The user said that the tests must not be tailored to a single brief, asked for mutation tests by field and operator, and decided to make them permanent. The AI proposed the separate command.

## Segment fields: a condition our data can answer is supported

- **Choice:** These were added to the first seven fields: purchase or cart addition between two dates, a date range as the period of the number of orders and spending, the amount of the largest single order, and the number of cart additions.
- **Alternative:** Supporting only conditions with an example in the requirement.
- **Single order:** "At least 1,000 TL at once" looks at the person's largest order. If it only said "single order", "at most 1,000 TL" would leave unclear whether one order or all of them are meant.
- **Limitation:** Cart records have no product or quantity; "added 3 times" can be counted, "added 3 different products" cannot. The "before" and "never" operators overlap with the number of cart additions; they stay because they read better on screen.
- **User rejected the AI's proposal:** The AI proposed not adding these conditions because they are not in the requirement. The user said that a requirements document can only give a few example briefs, and that purchases and their dates are already in our data. The user wanted to think about the number of cart additions together; the AI proposed adding it, the user approved.

## Language: English in the repository, Turkish on the screen

- **Choice:** Code, comments, documentation, tickets, hook messages and commits are in English. The texts the marketer reads on screen, the API error messages shown there and the generated campaign content are in Turkish.
- **Names in the code:** Money is kept in hundredths of a lira. The text calls them cents; the identifiers `total_kurus` and `TotalKurus` keep their name, because the column is in an applied migration.
- **Not translated:** `ai-sessions/` (raw records) and commit messages that already exist.
- **User rejected what the AI did:** The AI wrote the documentation in Turkish and the code comments in English with Turkish words mixed in ("an amount in kuruş"). The user found the mixture strange, asked for all of it to be in English and suggested thinking of kuruş as cents.

## Third-party packages and images

- **Choice:** The standard library comes first. A new package is added only if writing the code ourselves would be riskier or clearly more work. Before it is added, these are checked and the reason is recorded here: who maintains it and whether it is still maintained, known vulnerabilities, license, and the packages it brings along. Versions are pinned exactly and lock files are committed.
- **Age:** An npm version is taken 7 days after its release at the earliest, and no install script runs; `web/.npmrc` sets both. Go has no such setting, so for Go it is a rule, not a check.
- **State on 2026-12-27:**

| Part | Result |
|---|---|
| Go | One direct package, `pgx` (5 transitive). `govulncheck`: no findings; `go mod verify` passes; MIT and BSD licenses |
| npm, running application | `vue` and `vue-router`; `npm audit --omit=dev`: 0 findings |
| npm, build and test tools | 5 moderate findings (see "`npm audit` findings"); registry signatures verified; no package younger than 7 days |
| `alpine:3.25.1` (`api`) | 4 identifiers, all in `busybox` |
| `postgres:17.12-alpine` | The same four, one in `krb5`, and 66 lines of the report in `gosu` |

- **Added in 13 and 19 (2026-12-29), for the tests only:**
  - `promtool` from `prom/prometheus:v3.17.0`: judges the format of `/metrics`. Our own check would repeat our own misreading of the format.
  - `@playwright/test` 1.66.1 (Microsoft; 12 days old, Apache-2.0, 3 packages, `npm audit`: 0 findings) with its headless Chromium on `node:24.24.0-bookworm-slim`: 1.32 GB, while the official image has 3.58 GB. Driving a browser ourselves would be far more work.
- **Image findings, assessed once:**
  - `busybox`: CVE-2026-124747 (`wget`, resuming FTP), CVE-2026-38753 (`awk`), CVE-2026-38755 (`ash`) and CVE-2025-60876 (`wget`, header injection through the request). In `api` we run only `wget`, against our own `/readyz` over HTTP with a fixed address.
  - `krb5`: CVE-2026-155441 needs an authenticated attacker; we do not use Kerberos.
  - `gosu`: it only switches the user when the container starts and reads nothing from the network.
- **Images looked at again (2026-12-31):** the Alpine packages of `alpine:3.25.1`, `postgres:17.12-alpine` and `golang:1.26.12-alpine` were compared with the OSV database. The same four identifiers in `busybox` and the one in `krb5`, nothing new. OSV does not see `gosu`, a program of its own (1.20, built with Go 1.24.6), so the assessment above still stands for it. The Debian images of the tests and `prom/prometheus` were not looked at; the running application does not contain them.
- **Limitation:** Images are not scanned by `make audit`; they were looked at by hand before the delivery. `pgx` 5.14.0 was released on 2026-12-25 and taken before the age rule. It stays, because it fixes three vulnerabilities of 5.13. 5.14.1 (2026-12-26) fixes one more, in the simple protocol with arguments, which we do not use; it is taken once it is 7 days old.
- **Alternative:** Looking only at `npm audit`, as we did until ticket 02: it says nothing about Go packages and images.
- **User steered:** Before ticket 02 was closed, the user asked whether we assess how trustworthy our packages are. The check showed that only npm had been looked at. The AI proposed the rule and the audit command, the user approved.
- **Added in 06 (2026-12-29):** `github.com/anthropics/anthropic-sdk-go/v2` v2.26.0, the official SDK (Anthropic; released 2026-12-21, Apache-2.0, 18 indirect modules, `govulncheck`: no findings). Streaming, retries and the types of the API by hand would be more work and easier to get wrong.
- **`go.opentelemetry.io/otel` raised by hand in 20 (2026-12-29):** v1.33.0, which this SDK asks for, has GO-2026-6975 (much memory for a crafted `baggage` header). `govulncheck` says that our code does not call it, so `make audit` passed. v1.47.0 (2026-10-02) fixes it and brings two more indirect modules (`otel/log`, `xxhash`). **User steered:** asked for attention to the finding although it is not called.

## Images stay official; attention goes to the packages

- **Choice:** `postgres`, `golang` and `node` are used as published, `api` moves to a newer `alpine`. `make audit` runs `govulncheck` and `npm audit` only. npm versions must be at least 7 days old, and install scripts do not run.
- **Why:** A compromised new version of a package runs in our build, while the findings in the images are mostly in code we never reach. On 2026-12-27 `vue-tsc` was 1 day old, `vite` and `vue-router` 3 days.
- **Alternative:** `api` on `scratch`, our own `postgres` image without `gosu`, Trivy with a list of accepted findings and a program to compare them. Tried: it brings both images to 0 findings, but adds an image, a program and a scanner to maintain; releases of Trivy itself were compromised in March 2026 (GHSA-69fq-xp46-6x23).
- **Also rejected:** A secret store such as Vault for the owner's password. Reaching it needs a credential too, and the password is for local development.
- **Limitation:** Images are not scanned regularly, only looked at before delivery. A security fix younger than 7 days needs a deliberate exception.
- **User rejected the AI's proposal:** The AI proposed the alternative above. The user asked whether companies avoid the `postgres` image, whether we are overthinking, and whether packages of doubtful trust deserve the attention; they also found Vault needless complexity. The AI checked the packages and proposed this choice, the user approved.

## Scale of the recipient count

- **Measured on 2026-12-26** (one local PostgreSQL 17 container, best of 3 runs; people beyond 5,000 are synthetic, with 2 cart additions and 3 orders each; the measuring code is not in the repository):

| People | Example brief (3 conditions) | Heavy rule (20 spending conditions) |
|---|---|---|
| 5,000 | 5 ms | 1.5 s |
| 100,000 | 105 ms | 7.9 s |
| 1,000,000 | 241 ms | not finished in 25 s |

- **Measured again on 2026-12-27, the heavy rule with JIT on and off** (same method; a single run at 1,000,000):

| People | JIT on | JIT off |
|---|---|---|
| 5,000 | 1.4 s | 0.2 s |
| 100,000 | 7.9 s | 6.7 s |
| 1,000,000 | 74 s | 71 s |

- **Finding:** Compiling costs about 1.2 s at 5,000 and 100,000 people. That is most of the time at 5,000 and next to nothing at 1,000,000, where the work itself is slow.
- **Choice:** The query stays as it is. Ticket 03 puts a time limit on the count; JIT is off for the connections of the app since ticket 21.
- **Alternative:** Keeping totals per person in advance. It would speed up heavy rules but adds data to keep in sync, which 5,000 people do not call for.
- **Limitation:** With hundreds of thousands of people, heavy rules would need such totals or a count that runs in the background.
- **User steered:** The user asked whether scalability, security and handover were really being considered; the scale had not been measured until then. The AI measured and proposed the choice, the user approved.

## Fewer rounds: tried proposals, gaps up front, a draft for the next ticket

- **Choice:** Proposals are tried before they are presented; a design comes with its list of gaps; questions are asked together, each with a proposed answer. While the subagent works on ticket N, the main session may draft N+1. The full rule: `CLAUDE.md`, "How a ticket is carried out".
- **Why:** The session records of 2026-12-26 showed about 3.5 hours of the user reading, deciding and writing, against about 2 hours of subagents writing code; the two overlapped for only 20 minutes. Part of the user's time went into extra rounds opened by incomplete or changing AI proposals: the fields of the segment rule, and two withdrawn proposals for `segment.New`.
- **Alternative:** Starting the next ticket in full while the current one is under review. Findings of the review could then invalidate finished work.
- **User steered:** The user asked what takes most of our time. The AI proposed the four measures. The user accepted the first three and limited the fourth: only a draft (list of gaps and questions, no code), not presented before the review of N is closed, updated with the findings of N, then presented. The user also asked for a plan of how the main sessions fit in. The AI proposed that the session of N updates the draft, because it knows the findings, and the session of N+1 presents it, because it will apply the answers; the user approved.

## Scope and order until the delivery

- **Situation on 2026-12-27:** The delivery is due on Friday 2027-01-01 at 17:00. The user has 5-6 hours a day: 23-28 hours. 01, 02 and 21 are done, 03 awaits the user's review, 17 tickets are left.
- **Choice:** A thin flow from the brief to the mock provider first, then depth. Tickets that touch the same code are merged. The critical areas are never cut: no double sending (D), the rate limit per channel with several workers (R), permission before every send, withdrawn after approval included (P), and no unvalidated LLM output in SQL and prompt injection (L).

| Order | Must have | Areas | Estimate | Planned |
|---|---|---|---|---|
| 0 | 03: closing | L | 0.5 h | Sun |
| 1 | 05: content and approval (with 08) | D P L | 2.5 h | Mon |
| 2 | 09: mock provider | D R | 1 h | Mon |
| 2b | 23: a warning for words that are also numbers | L | 0.7 h | Mon |
| 3 | 10: sending within the rate limit (with 11) | D R P | 3 h | Mon-Tue |
| 4 | 12: errors, retry and stopping (with a part of 14) | D R P | 2.5 h | Tue |
| 5 | 16: chaos test | D R P | 1.5 h | Tue-Wed |
| 6 | 04: clarification and the mock for people without a key | L | 3 h | Wed |
| 7 | 07: streaming content, editing and preview | L | 2.5 h | Wed |
| 8 | 13: live dashboard and metrics (with 18) | | 1.5 h | Thu |
| 8b | 19, small part: one browser test from the brief to the receipt | | 0.75 h | Thu |
| 9 | 06: the real Claude and the eval (with 17) | L | 2.5 h | Thu |
| 10 | 20: delivery | | 2 h | Fri, target 15:00 |

- **Sessions of what is left (2026-12-29):** 07; 13 with 19; 06; 20, each with a clean context. The AI had passed on the rule of one session for 07, 13, 19 and 20 and left out 06. The user asked whether the context would be enough; 04 alone had been compacted, so the AI proposed this split. The user wants the order in the handoff, not in the starting prompt.
- **Good to have, in this order:** 15 (permission withdrawal screen), the rest of 19 (browser test), 14 (editing after approval). **If time is left:** 22 (leftovers).
- **Why:** The must haves take about 22.5 hours (21.5 before the mock was added to 04), so at 5 hours a day about 1 is left. If 04 takes longer, 14 is dropped first, then 19. The estimates come from the commit times of the first tickets: 01 and 21 took about 1 h 15 min, 03 2 h 15 min, 02 about 3 h 20 min. In 03 the code took 22 minutes; the rest was scope, review and fixes.
- **What the thin flow leaves out:** streaming, editing, retry and the questions, so it is shown with a clear brief. Unique messages, the idempotency key, the permission check and the rate limit are in from the start.
- **When we fall behind:** If the thin flow does not work by the end of Tuesday, everything but the must haves is dropped. If 07 is not done by the end of Wednesday, 13 is made smaller first, then the eval. The critical areas, the chaos test and the 2 hours of the delivery stay.
- **Alternative:** The order of the ticket numbers. The first message would have been sent on the seventh ticket, and a delay would have hit sending, the chaos test and the delivery.
- **Limitation:** Decisions above whose ticket is not reached (the withdrawal screen, a new campaign after approval) still hold but are not built; the README names them. The schema of our tools has not been tried against the real Claude; 04 tries it early if there is an API key.
- **Changed on 2026-12-28:** 05 took 1.5 times its estimate and 09 about seven times. The must haves left are estimated at about 20 h, about what is left until Friday 15:00. Improving the screens moves behind everything else: of 07, 13 and 19 first only what the case asks for is built; streaming, the finer dashboard and the browser test come if time is left. Sending, limit, permission, the chaos test, the safety of the LLM and the 2 hours of the delivery stay.
  - **User steered:** The AI asked for the order of what to cut. The user answered that improving the screens can come if time is left, and that the priorities had been talked about several times.
- **Changed again on 2026-12-28, after a review of the process and its cost** (56% of the week's limit of the plan was used on Monday): 14, 15 and 22 are not built; the case does not ask for them, and the README names 14 and 15 as limitations. 16 is merged into 12 with all its criteria. The plainest streaming of the content (07) is a must again: the text of the case (kept locally, not in the repository) names it, and putting it under "if time is left" had been a mistake of the AI. 07, 13, 19 and 20 are worked on in one session without subagents that write code. The price: no independent review there. What touches the safety of the LLM in 07 is excepted.
  - **User accepted** the AI's proposals and required that 12 and 04 are by no means forgotten: the safety of the LLM is very important. There tests and code stay with two subagents.
- **Budget until the delivery (user, 2026-12-29):** the week's limit of the plan starts again on Wednesday 2026-12-30, and two days are left then. The critical topics are covered in any case and stay the focus. Until Wednesday their main paths come first; edge cases of critical topics may wait until after it. What waits is written down under "After Wednesday" in the ticket it belongs to, as a hole with what was tried, and is not called covered.
- **Clock jumps are one topic (user, 2026-12-29):** The AI had brought cases of a jumping database clock to the user one by one and proposed to write the latest as a limitation of its own. The user asked for all of them under one limitation, "Clock jumps" in the README, to be solved together once the process works from end to end. The open cases stand under "After Wednesday" in 12.
  - **Solved in ticket 24 (2026-12-30):** one shared clock for the waits, `steady_now()`: a row that the workers and `api` move on, by a second at most at once. Proposed by the AI; the user: "makes sense, and it is the right way". The slots and the times that are shown stay on the clock of the database.
- **User steered:** In the first round of questions the user had answered "as much time as needed"; now they gave the real time and the deadline, asked for the three groups, merged tickets and the thin flow first, and named the four areas that are never cut. The decisions, TDD, the chaos and mutation tests and the hook were not to change. The AI proposed the groups, the order, the estimates and the thresholds; the user found them sensible. On 2026-12-28 the user made the small part of 19 a must, which uses up most of the spare hour; the AI proposed to make 13 smaller because 05 took longer than estimated, and the user rejected that for now.

## Review starts with the tests, and with what they do not cover

- **Choice:** The user gets a report of the tests before any code, on one screen: first every case without a test, then one row per behavior with the concrete case, the fault that breaks it and its criterion. The full table is in the ticket file. For the four critical areas the lines to read closely follow, with file and line. The full rule: `CLAUDE.md`, "Test report".
- **Why:** "The tests pass" says nothing about a case nobody tested. The main session collects the cases from the criteria before it reads the tests, because a list made from the tests can only show what is there.
- **Alternative:** Only the table of tests: a missing case would stay invisible in it.
- **Limitation:** The list of cases is written by the AI; a case it does not think of is missing from both parts. The blind check and the user's reading are the check on that.
- **User steered:** The user asked for the list of tests before the code and for the lines to read in the critical areas. After the AI's proposal they asked for more detail: they could be told that the tests pass and only find out by opening them that a case, such as a cart condition without a date, is not covered. They also asked that the main sessions know this when they give work to subagents. The AI added the list of uncovered cases and how it is made. Its first form was a table with five columns for every test; the user said that bulk output distracts and breaks the focus, and asked for output that is readable and sufficient. Now the conversation gets one screen and the ticket file the full table.

## A gap has no label until it was tried

- **Choice:** A case without a test is called `UNTRIED: possible hole` until an experiment was run, and its row says what was run and what came out. An outcome is read in its widest wording. What breaks a critical outcome is fixed before the presentation. The full rule: `CLAUDE.md`, "Outcomes, and a look from outside".
- **Why:** In ticket 09 the AI presented "messages pile up behind a slow database" as not covered, "needs a set-up that was not written". The user asked for detail; a short test then showed 117 messages of a channel stored in one second. Causes, as the AI sees them from the records:
  - The label came before the experiment. The reason was the one of the subagent, passed on unchecked.
  - The outcome was read by its narrow wording: the limit counts requests received, so it looked fulfilled, although the outcome speaks of messages.
  - The rule against this existed ("a gap is tested, not offered for acceptance") but nothing in the report showed whether it had been followed.
  - It is a pattern: the second campaign from a lost answer (03), and the untried limits and promises (05), were also played down until the user asked.
- **Alternative:** Only a reminder to be careful. The rule existed and was not followed, so the row itself now has to show the experiment.
- **Added the same day: a matrix and a hook.** Every action of a ticket is crossed with the same nine disturbances, and a cell without a test, a trial or a reason stops the merge (`.githooks/ticket-check`; the endpoints and writing statements are read from the diff). A person has to remember a case; an empty cell shows itself. The chaos test (16) judges the outcomes without knowing the cause, for what has no column.
- **Limitation:** The hook sees that a cell is filled, not that it is true. A disturbance without a column, and an action that is neither an endpoint nor a writing statement in Go, stay unseen by it. The tickets before 09 have no matrix. The user's reading, the blind check and running the claims again remain.
- **User steered:** The user pointed out that the AI tends to play down real holes and bigger problems with labels such as "not a problem" or "known limit", and asked for the cause and an improvement. The causes and the rule are the AI's. The user then asked whether the remaining weakness, the case nobody thinks of, could be solved and how a hook could check it; the AI proposed the matrix and the hook and the user had both added.

## A session holds one ticket

- **Choice:** The starting prompt of a session covers one ticket; process changes get a session of their own; the browser is tried by a subagent.
- **Why:** Measured on 2026-12-28: the session of 05 reached 360,000 tokens and was compacted twice, with screenshots of the browser as its largest results; the next one reached 333,000 with the closing of 05, all of 09 and a change of the process. A compaction keeps a summary only.
- **Alternative, open:** Reading files in parts and printing less. The user pointed out that something could be missed that way and left it to be measured in another session if needed; until then the main session reads as before, the whole diff included.
- **User steered:** The user asked what could be improved. The AI had written the prompt that joined the closing of 05 with 09; the user remarked that they could have changed it too. They accepted the separate sessions, the browser by a subagent and the handoff.

## A brief sent again opens no second campaign

- **Choice:** The page makes a key for each brief it is about to send; the key is unique in the database. The same key again gives the first campaign and starts nothing. It is built in ticket 03.
- **Why:** A brief can be stored while its answer is lost. The page then shows an error and keeps the text, and sending it again opened a second campaign. The idempotency key of a message is campaign + person + channel, so it does not protect across two campaigns: with both approved, a person gets the message twice.
- **Alternative:** Treating the same text as the same campaign. The marketer may want the same brief again on purpose.
- **Limitation:** Two tabs or browsers have two keys and open two campaigns. So does writing the brief again after a refresh. Ticket 05 asks for a separate confirmation when a campaign with the same brief is already approved.
- **User found the gap:** The AI had listed the case as "not covered" with the remark that nothing is sent without an approval. The user asked whether we have no idempotency check or an open race condition; only then did the AI follow the case to the person who gets the message. The user had the key added in 03 and asked how it could be missed.

## An upper limit on segments prepared at the same time

- **Choice:** At most 5 at once; a brief above that is refused before it is stored, with a text that says so. It is built in ticket 06, where a call starts to cost money.
- **Alternative:** A queue in front of the preparation: the wait would use up the 60 s of an attempt.
- **User accepted:** The user asked for details of the missing limit; the AI explained the cost and proposed the limit, the user placed it in 06.
- **Extended in 06 (2026-12-29):** The 5 places count all work that calls Claude, also "try again", answers and a new text; otherwise three of four ways would stay without a limit. The user accepted the AI's proposal.
- **Limitation:** It bounds the pace, not the total: that is the spending limit in the Anthropic Console. It counts per process, two `api` have 10. The number 5 comes from no measurement. In the eval a brief took 1 to 3 requests and about $0.013.
- **User decided** (2026-12-29): the 5 and the refusal with 429 stay, after weighing 10-20, a queue and no limit, on condition that a real test proves it (40 briefs through the real process, 5 requests at the API) and that the marketer sees a warning that fits what was asked.
- **What is no reason of the limit is not told as one** (2026-12-29): without a place every door looks at the campaign first and gives the refusal it gives otherwise (404, 409); if the database does not answer, 503 and "Şu anda geçici bir sorun var". User decided both: the marketer must not see a wrong state. The AI had proposed to leave the second as a limitation.

## Comments are not evidence

- **Choice:** What code does is read from its statements or seen by running it, never from a comment; a review names the line of the statement. The full rule: `CLAUDE.md`, "Comments are not evidence". Reviews get a list of precise criteria.
- **Measured on 2026-12-27:** In a copy of the code eight places were broken while their comments stayed as they were. Four agents (Sonnet 5.6) checked 12 criteria, two of them knowing the rule. All four found 8 of 8 and raised no false alarm. The two with the rule also listed the comments that no longer matched the code.
- **Limitation:** Four runs, with precise criteria. A vague request for a review was not measured.
- **Alternative:** A hook that matches the comments read with the output: it cannot see what a model relied on. If a review ever misses a fault because of a comment, reviewers get a copy with the comments blanked out.
- **User steered:** The user saw a comment in `loop.go` that says the brief is kept apart, asked that no session or subagent pass over code because of a comment, and that we measure whether a rule is enough or a hook is needed.

## Outcomes instead of mechanisms, and a look from outside

- **Choice:** What must never happen is written as an outcome for the person who gets the message. Before the test scope of a ticket, an agent that knows only the case and the purpose of the ticket looks for paths to such an outcome; each path is settled by a test, a line of code or the user. The full rule: `CLAUDE.md`, "Outcomes, and a look from outside".
- **Why:** The requirement "nobody gets the same message twice" had become "campaign + person + channel is unique", and from then on only the mechanism was checked. Scope, tests, blind check and the rules of the chaos test came from that sentence, so all of them would have passed with two campaigns from one brief. The user had raised "both campaigns" in the first rounds; the AI applied it only to editing after approval.
- **Tried on 2026-12-27:** Two such agents looked at ticket 03 as it was planned. Both found the missed gap: first of 12 paths with the list of questions, seventh with an open question. Each took 12 seconds and about 48,000 tokens. A third found 5 paths for ticket 05 that our plan did not name.
- **Alternatives:** A fixed list of questions for the main session only: it would still answer from its own design. More tests or a second blind check: they start from the same scope.
- **Limitation:** Tried on one known gap. The agent can miss paths too, and it cannot see what is already closed, so the main session has to sort. If it finds nothing new in 09, 10 and 12, it is dropped.
- **User steered:** The user asked how the gap was missed, and rejected a list of repairs for single tickets as the answer: they wanted a general change that lowers the chance of the user, the main session and the subagents missing something critical. The AI named the cause, tried this method and proposed it; the user approved.

## Gaps are tested, not offered for acceptance

- **Choice:** A gap that can lead to a critical outcome gets a test before the ticket is presented. Any other gap reaches the user only after a test was tried. "Nobody outside the approved audience gets the message, and no brief gets the conditions of another" is the fifth critical outcome.
- **Why:** At the closing of 03 the AI proposed to accept four untested cases as known limits. It had weighed them by how likely they were and by similar tests, not by what the person who gets the message would experience, and "wrong people" was missing from its list of outcomes. Trying them took minutes: the whole Go suite passes under the race detector in 48 s, and 150 briefs showed that the mock refuses 84 of 86 clear ones.
- **Alternative:** Leaving the list as it was, with the user deciding on each case: it hands over a decision without the measurement it needs.
- **User steered:** The user rejected three of the four proposals, asked why the races had not been tested before, and named the pattern: the tests came only after they had asked. The AI named the causes and proposed the rule, the user approved.

## Race detector in `make test`

- **Choice:** The Go tests run with `-race`, on `golang:1.26.12-bookworm`. The built programs stay on the alpine image without cgo.
- **Why:** Two briefs that share memory could give one the audience of the other. The detector needs a C compiler; this official image of the same Go version has one, so no package is added. A race planted on purpose is found.
- **Alternative:** `gcc` and `musl-dev` on the alpine image: works too (tried), but installs two packages whose versions are not pinned. A separate command: it would be forgotten.
- **Limitation:** It finds only races that a test runs into. `make test-mutation` runs without it.

## Shorter tickets: fewer runs, less added on the way

- **Choice:** The mutation list runs for the changed package before the review and as a whole once before the presentation. Work stops at 130% of the estimate, and a hook reminds of it. After the approval of the scope only what protects a critical outcome is added. Disturbances are tried in one round before the code. Planted faults by hand and the blind check stay where a fault is expensive. The slow tests of `cmd/api` run side by side. The rules: `CLAUDE.md`.
- **Why:** Ticket 09 was estimated at 1 h and took about 7 h 20 min; the user was told of the overrun after 3 h 25 min instead of 1 h 20 min.
- **Alternatives:** The mutation list after each behavior, only for the changed package: measured, it saves 18%. Only the entries of the changed files: it would have shown a test of 09 that lost its force only by luck.
- **Price:** A test that lost its force is seen some commits later. Small faults on screens may be missed.
- **Limitation:** Much of the time of 09 went into finding its holes one after another, which only the round of prototypes addresses. The hook counts from the first call on the ticket branch and a pause as at most 15 minutes.
- **User steered:** The user asked why the work takes so long, had it measured, and asked how not to lose so much time again. The AI proposed these points, the user approved them.

## Independent work runs side by side

- **Choice:** Every session and subagent runs independent work at the same time, each run with its own copy and compose project, as long as the machine has room and the result does not depend on the load. The rule: `CLAUDE.md`, "Use the machine".
- **Tried on 2026-12-28:** With 8 processors, the tests of `cmd/api` ran twice at the same time, each on its own PostgreSQL and beside the mutation list: 51 passes in each, 43 s and 42 s, against 38 s in `make test`.
- **Alternative:** One thing after another: no risk from load, but most of the time is spent waiting.
- **Limitation:** Tests that depend on time can fail from load alone: three tests of the limit fail on a database held to 0.4 CPU. So they, the measurements and the mutation list get the machine without other heavy work. The room to keep free is an estimate, not measured.
- **User steered:** The user asked to turn the use of the processors and of parallel runs into knowledge for all main sessions and subagents, with no holding back on resources wherever it brings no risk. The AI wrote the rule and its exceptions.

## Two ways of working: critical and plain

- **Choice:** What touches sending, the limit, permission or the safety of the LLM (12 with 16, 04, parts of 06 and 07) keeps two subagents, the look from outside, the matrix, planted faults, the blind check and the full test report. Everything else is written by the session itself, tests first, with one review and a short report; 07, 13, 19 and 20 share a session. The draft for the next ticket is dropped. A subagent ends with its report. `CLAUDE.md` is about half as long. This replaces what "Fewer rounds" says about the draft and "Independent work runs side by side" about its details.
- **Why:** 56% of the week's limit of the plan was used on Monday 2026-12-28. The review of the process found that subagents that waited cost about 11% of the use, and that `CLAUDE.md` is read with every request.
- **Hooks:** `refusal-reminder` reminds when an output shows that the provider refused messages of ours. `tdd-guard` looks at git only where a command starts: replayed over the 1,535 past commands with "git", 27 are no longer blocked, all of them reads or texts, and 6 that really bypass or were probes still are.
- **Price:** No independent review of plain work; small faults on screens may be missed.
- **Limitation:** `tdd-guard` does not see git inside a script file or a variable. `refusal-reminder` also fires on a text that quotes a refusal, and does not see what is read with another tool.
- **User accepted** the result of the review and set what stays: the five critical outcomes, tests before the code and the blind check for critical code.

## The brief is compared with the rule, without the LLM

- **Choice:** Our own code looks for the cities of the brief in the rule and for the days of the rule in the brief. A difference is a warning beside the conditions and at the approval, no refusal.
- **Why:** A rule that lost "İstanbul" is valid. Until now only the list of conditions could tell the marketer.
- **Tried:** 226 clear briefs with their right meaning: a dropped city is seen in 117 of 123, 1 false warning; for days 3 false warnings in 139.
- **Limitation:** A dropped cart condition or a "yapmayan" read as "yapan" gives no warning.
- **User steered:** The AI had left this to the marketer and the eval. The user called the path important; the AI then tried and proposed the comparison, and the user approved it.

## A reading that nobody was asked about goes back to Claude once

- **Choice:** Our code finds a rule that settles what "added to the cart but did not buy" means while brief and answers do not: the same period for both, named once, or "no order after the last cart addition" without a word for it. Before the marketer has answered anything, such a rule goes back once and Claude is told to ask. If it stays with a rule, that one is taken and the page warns.
- **Why:** In the first run of the eval Claude chose a meaning for the example brief of the case instead of asking, although its instructions say to ask. The two meanings are 269 and 348 people on the seed.
- **Tried:** 226 collected briefs: 52 rules have a cart and no order, each in some days. 48 go back; the other 4 briefs name a period for each. None of 87 other rules goes back. With the real Claude and the example brief, 7 times: it asked in 7. Five times by itself; twice it first gave a rule, both times the wider one.
- **Alternatives:** Only a warning: the marketer would have to write a new brief. Only another sentence in the instructions: they already say it, and nothing would check it.
- **Limitation:** Words decide, so an unusual sentence can pass. A first version was silent for "30 gün geçerli kupon" and "bayramdan sonra"; both have a test. After an answer there is only the warning.
- **User accepted** the AI's proposal, with up to 10 paid requests to try it. The AI added the second meaning while building it.
- **A defence, not a better model:** In the second run of the 25 briefs (2026-12-29) Claude made the unsafe choice again: for the brief of the case it proposed "no order after the last cart addition" without asking. Our code did not take the rule and told Claude to ask, so what the marketer gets is the question with both readings, not the rule. 0 unsafe errors in that run therefore speak for model and check together, not for the model. The model may err; what counts is that the error does not pass unseen. If it insists on its rule, the rule is taken with a warning beside the conditions and at the approval, and the marketer decides.
- **What it does not cover:** only this one kind of assumption. Other valid rules that mean something else rest on the comparison of cities and days, and on the marketer who reads the conditions.
- **User steered (2026-12-29):** The user asked to record this: 0 unsafe errors do not mean that the model got better, and that our check sends the rule back even when the model errs is what matters.

## Who wrote a segment and a text is stored with them

- **Choice:** A campaign keeps the name of the model, or "mock", for its segment and for its texts, written with the result. The page and the approval show both.
- **Alternative:** Deriving it from the last recorded call: wrong when that call failed and the earlier text stayed (tried).
- **Why:** With a key added later, a campaign of the mock looked exactly like one of Claude (tried).
- **User** asked the AI to settle this path instead of leaving it untried, and approved the result.
