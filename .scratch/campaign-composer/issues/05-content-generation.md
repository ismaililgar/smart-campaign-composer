# 05: Content and approval

**What to build:** Once the segment is validated, the SMS text and the email subject and body are produced, checked by the backend and shown. The marketer approves the version they saw: the campaign is locked, the recipient list is fixed and the messages enter the queue. The content appears at once; streaming comes with 07.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** done (approved by the user on 2026-12-28)

**Estimate:** 2 h 10 min, 1 h of them the user (first 2.5 h; given again on 2026-12-28 with the paths). **Actual:** about 3 h 20 min up to the handoff, waiting for the user included

- [x] If the segment is not valid, no content call is made; the content call has no tools
- [x] Only the variables `first_name`, `last_name` and `city` are accepted
- [x] The limits of 160 characters for SMS, 80 for the subject and 2,000 for the body are applied; text above a limit is shown with its error
- [x] Content with a link that is not in the brief is rejected
- [x] If a percentage or amount is not in the brief and answers, the content is produced once more; if it still does not match, an error is shown
- [x] The marketer can have the content produced again
- [x] No content is produced for a channel that is turned off
- [x] The content is JSON bound to a schema and is stored only after the whole has been validated

Approval (from 08):

- [x] The recipient list is computed again at the moment of approval; the approval and queueing the messages are in one transaction
- [x] Campaign + person + channel is a unique constraint in the database
- [x] If the same approval arrives concurrently or again, it is carried out once and the first result is returned
- [x] If the version has changed, the approval is rejected
- [x] The length check is repeated with the real recipients at the moment of approval; it cannot be approved if a limit is exceeded
- [x] It cannot be approved if the recipient list is empty
- [x] No message is created on a channel for a person without permission for it
- [x] An approved campaign cannot be changed
- [x] The result of the approval shows the number of recipients per channel
- [x] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

Paths found by the look from outside (2026-12-27); the scope settles each, and the estimate is given again with it:

- [x] A content call that ends after the approval, or after a newer one, changes nothing: checked in the same write
- [x] If a campaign with the same brief is already approved, the approval needs a separate confirmation; the backend refuses it without one, also when both are approved at the same time
- [x] If the number of recipients at the approval differs from the one the marketer saw, they are told and decide again; from which difference on is a question to the user
- [x] "Produce again" sent twice or at the same time makes one call of the LLM; one that was cut off does not block the campaign
- [x] An email subject with a line break or another control character is rejected

## Paths

From the look from outside (2026-12-28, Sonnet 5.6, 49,000 tokens, 24 s; paths 1-12) and the five found on 2026-12-27, which are all among them. S1-S7: answers of the user, see `## Comments`. "Test" is a row of the test scope.

| # | Path, and what the person who gets the message experiences | Closed by |
|---|---|---|
| 1 | Permission withdrawn after the approval: a message on a refused channel | Ticket 10, criterion "Permission and campaign state are read right before every attempt". 05, test: no message is created without the permission at the approval |
| 2 | Two campaigns from one wish (two tabs, back button, reworded brief), both approved: the same offer twice | S1. Test: refused without the confirmation, also when both are approved at the same time; a confirmation names the campaigns it saw, so a newer one asks again |
| 3 | Approval repeated, at the same time, answer lost, or cut off in the middle: the message more than once, or a part of the audience gets it and the rest does not | Test: one transaction; unique constraint; the same approval gives the first result; connection cut at each statement leaves all or nothing |
| 4 | Another text than the marketer saw is approved, or a late call replaces it afterwards | Test: starting and finishing a content call both raise the version, an approval names its version; the write of a result checks attempt, end and "not approved" in one statement; a trigger refuses changes of an approved campaign |
| 5 | The list changes between the page and the approval (midnight moves "last 30 days", a permission changes): somebody the marketer was never told about | S2. Test: also with the same numbers but other people |
| 6 | A channel turned off is sent anyway (refresh, other tab, save not finished) or both are off | S3. Test: the choice is stored and raises the version; the messages follow the stored choice; no channel or no recipient refuses the approval |
| 7 | Personal values: too long, a variable inside a name, an unknown variable, another text at a retry | Test: length with real values; unknown variables and stray braces rejected; text and address are stored in the message, so every attempt is the same. Names cannot hold braces, digits, slashes or line breaks (constraint `is_valid_name`, 002). A name such as "evil.com" is possible and appears only in that person's own message (`DECISIONS.md`, "The limits of Claude's authority"). HTML: Vue text only, test |
| 8 | A hostile brief or a strange answer puts a false offer, a link, control characters or an empty text in the message | S4. Test: strict JSON, link, number, control and invisible characters, empty text. The call has no tools; the text is a parameter in SQL, never part of it |
| 9 | The text of one campaign lands in another | Test: campaigns produced at the same time get their own brief's discount, under the race detector; the page of another address shows its own campaign (existing test of 03, extended to the text) |
| 10 | Half a text is taken as complete; a failed new text wipes the good one; a campaign hangs | Test: only a whole validated answer is stored; a failure keeps the earlier text; a call that was cut off can be started again |
| 11 | A message possibly delivered is sent as a new one | Ticket 10, "Every attempt for the same message carries the same idempotency key and the same content", and 12. 05 gives the permanent row. Two people cannot share a phone or email: both columns are UNIQUE (001) |
| 12 | "Produce again" repeated or in parallel: needless calls | Test: the request names the version it saw; one call for any number of repeats, also one after the other and after a lost answer. Replacing edited text: ticket 07 |

Found while checking the draft against the code:

- **The mock leaves no way out of a text that is too long.** It always writes the same text and editing comes with 07. Its texts therefore must fit every valid name (50 characters); test with the longest person of the seed.
- **A brief with a link or a code did not reach the content with the mock:** it was not recognized (tried). The mock learns both (B4).
- **Length is no reason to refuse storing a text:** the criterion wants it shown with its error, and length counts with real values. It blocks the approval instead.

Tried on 2026-12-28 with 5,000 people in a throwaway PostgreSQL: all messages with their texts in one statement 121 ms; two approvals at the same time do not see each other without a lock and do with one.

## Design

**Status:** approved by the user (2026-12-28). "Tried" in `## Comments` and `## Paths` names what a throwaway prototype showed.

**Packages:** `internal/content` (new, pure): what a text may hold. `internal/composer`: the content call. `internal/mockllm`: texts, links and codes. `internal/db`: migration 006, versions, approval, messages. `internal/httpapi`, `web`: endpoints and the campaign page.

```go
// llm: Request gets Output json.RawMessage (schema of the answer; Tools is then empty), Response gets Text string.

// content
type Channels struct{ SMS, Email bool }
type Texts struct{ SMS, Subject, Body string }        // templates; empty without the channel
type Problem struct{ Field, Code, Found string }      // Field: sms, subject, body or "" for the whole answer
func Check(t Texts, on Channels, brief string) []Problem                 // empty: may be stored
func Warnings(t Texts, on Channels, brief string, rule segment.Rule) []Problem

// composer: at most 2 calls. The error is *InvalidContent{Problems} after a second bad answer.
func Write(ctx context.Context, client llm.Client, brief string, on content.Channels) (content.Texts, error)

// db: Campaign gets Version int, Channels content.Channels, Texts content.Texts, Content ContentState,
// ContentProblem string, ContentAttempt int, Receipt *Receipt (of an approved campaign)
// ContentState: ContentNone "none", ContentRunning "running", ContentInterrupted "interrupted", ContentFailed "failed", ContentReady "ready"
func (s *Store) ClaimContent(ctx context.Context, id int64, version int) (Campaign, error)
func (s *Store) FinishContent(ctx context.Context, id int64, attempt int, t content.Texts, problem string) error // problem set: the texts stay
func (s *Store) EndContent(ctx context.Context, id int64, attempt int) error
func (s *Store) SetChannels(ctx context.Context, id int64, version int, on content.Channels) (Campaign, error)
type Preview struct { RecipientCounts; List string; TooLong map[string]int; Repeats []Repeat } // TooLong: field to people
type Repeat struct { ID int64; ApprovedAt time.Time; SameBrief, SameRule bool }
func (s *Store) Preview(ctx context.Context, id int64, now time.Time) (Preview, error)
type Approval struct { Version int; List string; Repeats []int64 }        // what the marketer saw
type Receipt struct { ApprovedAt time.Time; SMS, Email int }
func (s *Store) Approve(ctx context.Context, id int64, a Approval, now time.Time) (Receipt, error)
// ErrNoCampaign, ErrNotReady, ErrOldVersion, ErrContentRunning, ErrNoChannel, ErrApproved, ErrAttemptOver;
// approval only: ErrNoText, ErrTooLong, ErrNobody, ErrListChanged, ErrRepeat
```

**Check** replaces every known variable by a word first. Codes: `json`, `empty`, `size` (over 4,000 characters), `character` (control and format characters; a body may hold line breaks), `variable`, `link`, `code`, `number`. Warnings: `audience` (a number that the brief has only as a condition), `promise`, `missing` (a link or code of the brief that the SMS leaves out). Length is not checked here: it counts with real values and blocks the approval.

**Content call:** no tools; the brief is one string of a JSON message, as in 03; the schema has only the fields of the channels that are on. It starts by itself when the segment is ready and works at most 60 s, ending in the database after 70 s, like an attempt of 03. An error of the LLM is not repeated by us.

**Version:** starts at 1 and rises when content is claimed, finished (also failed) and when a channel changes. Every request that changes something names the version it saw. Content runs once at a time; channels and approval are refused meanwhile. A production writes the texts of both channels (empty for one that is off), so texts of two productions never mix.

**Approval**, one transaction: a lock shared by all approvals, the row of the campaign, the checks, one `INSERT ... SELECT` with the same SQL conditions as the count, then the comparison of what was inserted with `List` (md5 of the person and channel pairs). Anything that does not fit rolls everything back. Approved already: the same version gives the stored receipt, another gives `ErrApproved`. `Repeats` must name every approved campaign with the same brief (case and spaces ignored) or the same rule.

**Migration 006:** columns on `campaigns`; a trigger that refuses changes of an approved one; `messages(id, campaign_id, person_id, channel, address, subject, body, state 'queued', created_at)` with `UNIQUE (campaign_id, person_id, channel)`, filled text and address, and the limits as constraints. The app may `SELECT` and `INSERT` messages; 10 adds `UPDATE` of the state.

**Endpoints:** `POST /{id}/content` `{version}` 202; `PUT /{id}/channels` `{version, sms, email}` 200; `GET /{id}/approval` 200 (counts, `list`, `too_long`, `repeats`); `POST /{id}/approval` `{version, list, repeats}` 200 `{approved_at, sms, email}`. A refusal is 409 with a text; the page then reads the campaign again. `GET /{id}` gets `version`, `channels`, `content {state, problem, sms, subject, body, warnings}` and `approved`. `/recipients` stays as it is.

**Gaps:** promises in words that are not on the list; a brief whose link has an unknown ending and no `https://` is not recognized by the mock; the three false alarms in `## Comments` cost one more call or an error; no editing and no preview with real people (07); a campaign stored before this ticket gets its content with the button.

## Test scope

**Status:** approved by the user (2026-12-28), with the changes of existing tests named at the end. Basis: C1-C8 the content criteria, A1-A10 the approval criteria, L1-L5 the paths of 2026-12-27 (all in the order above), P1-P12 `## Paths`, S1-S7 the answers in `## Comments`. "Limits" always means the value at the limit and one beyond.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. A text may be stored or not (`content.Check`)** | | | |
| 1 | The three variables; an unknown one, `{{ first_name }}`, `{first_name}`, a single `{{` or `}}`; each in each of the three fields | Accepted; `variable` | C2, P7 |
| 2 | Links: with and without scheme, `www`, subdomain, other path, `shop.com.evil.net`, `https://shop.com@evil.com`, Cyrillic look-alike, email address; the link of the brief with and without `https://` | `link` unless the brief has it | C4, P8 |
| 3 | A variable next to a link: `{{first_name}}.com`, `evil{{city}}.com` | `link` | C4, P7 |
| 4 | Percentages, amounts and other numbers in digits: in the brief, not in the brief, in the brief as another kind (30 days against %30); `5.000 TL`, `5000 TL`, `₺5.000`, `30%`, `yüzde 30` | Equal ones accepted; `number` | C5, S4 |
| 5 | Numbers in words against digits, both ways: 1-999,999 for percentages and lira; with gün, saat, hafta, ay, kat, puan, taksit; "bir gün", "bir tıkla", "on numara", "iki ürün" | Compared like digits; the last four are no numbers | S4, C5 |
| 6 | Codes: capitals, small letters, mixed with digits, after "kod:", before "koduyla"; "indirim kodunu", "bu kodu", `500TL` | `code` unless in the brief; the last three accepted | P8, S4 |
| 7 | Line break and every control character in SMS and subject; line break in the body; bidi and zero width characters, NUL, U+FFFD in all | `character`, but the line break in the body is accepted | L5, P8 |
| 8 | Empty, only spaces, only invisible characters, only a variable; 4,000 and 4,001 characters | `empty`; a lone variable is accepted; `size` beyond | C8, P8 |
| 9 | A text for a channel that is off; a missing one for a channel that is on | Refused | C7 |
| **B2. The marketer is warned (`content.Warnings`)** | | | |
| 10 | A number only used as a condition, for each kind (days, orders, lira, dates); the same number also as a promise in the brief; %30 beside 30 days | `audience`; none; none | S4 |
| 11 | "ücretsiz", "bedava", "hediye", "armağan", "yarı fiyatına", "yarı yarıya", also in capitals and with endings; the same in the brief; "yarın" | `promise`; none; none | S4 |
| 12 | A link or code of the brief that is not in the SMS | `missing` | S7 |
| **B3. The content call (`composer.Write`), scripted LLM** | | | |
| 13 | What the request holds: no tools, schema with only the channels that are on, the brief as one JSON string, system text the same for every brief, no person and no number of people | As described | C1, C7, C8, P8 |
| 14 | Good first answer; bad then good; bad twice | 1 call; 2 calls, the second request names the problems; error with the problems after exactly 2 | C5, S5 |
| 15 | Not JSON, text after it, repeated, unknown, missing or wrong-typed key, tool calls instead of text | `json`, like any bad answer | C8 |
| 16 | An error of the LLM, the time limit, an answer after it | The error after 1 call | S5 |
| **B4. The mock** | | | |
| 17 | Every example, with each channel choice | Texts that `Check` accepts, with the discount of the brief | S7 |
| 18 | The longest names (50 letters) and city in its SMS, with and without the longest code | At most 160 characters | P7 |
| 19 | Briefs with links (scheme, `www`, bare, each known ending) and codes, alone and beside an unsupported condition | Recognized, taken over letter for letter; refused with the condition | S7 |
| 20 | A link too long for the SMS | Only in the email | S7 |
| **B5. Content and channels of a campaign (`db`)** | | | |
| 21 | Claim in every state of a campaign, segment states included | Only with a ready segment, not running, not approved | C1, C6, A8 |
| 22 | The same claim twice in a row, and 20 at the same time | One attempt | L4, P12 |
| 23 | Finish: in time, after the end, after a newer claim, after the approval | Only the first is stored | L1, P4 |
| 24 | A failed production with and without an earlier text | The earlier text stays; the version rises; the problem is stored | S5, P10 |
| 25 | A production that was cut off or ended by a stop | `interrupted`, claimable after the end, at once after a stop | L4, P10 |
| 26 | Channels: each choice, both off, old version, while content runs, the text of a channel off then on without and with a production between | Stored with a new version; refused; refused; refused; the old text, then none | C7, P6 |
| 27 | An approved campaign: every change of this ticket and a direct `UPDATE` or `DELETE` of each column by the owner of the tables | Refused, nothing changes | A8, P4 |
| **B6. Producing in the background (`httpapi`, `main.go`)** | | | |
| 28 | Segment ready; every other outcome of a segment | Content comes by itself; no content call | C1 |
| 29 | "Produce again" sent twice in a row, at the same time, and after a lost answer | One call for all; 409 for the rest | C6, L4, P12 |
| 30 | 48 campaigns at the same time, each with its own discount | Each its own text (race detector) | P9 |
| 31 | `api` stopped, killed, panic in the LLM, database lost during the write | Interrupted or failed, can be produced again, the earlier text intact | P10 |
| 32 | Both endpoints: missing, unreadable or too large body, unknown campaign, other site | 400, 413, 404, 403; nothing changes | C6 |
| 33 | SQL and HTML in a brief and in the texts | Stored and returned as text | P8 |
| **B7. What is about to be approved (`db.Preview`, `GET approval`)** | | | |
| 34 | Counts and `List` for each channel choice; a permission withdrawn; one person less and another more; the day after midnight | Counts as in `/recipients`; `List` differs in each case, and is equal when nothing changed | S2, P5 |
| 35 | 160, 80 and 2,000 characters with real values, and one more; for one person only; Turkish letters; people outside the list | 0, then the number of people; a letter counts as one; not counted | C3, A5, S6 |
| 36 | Another approved campaign: same brief, other case and spaces (İ/i, I/ı), other words but the same rule, neither, not approved | Named with its time, except for the last two | S1, L2 |
| **B8. The approval (`db.Approve`, `POST approval`)** | | | |
| 37 | The example brief of the README through `main.go`: brief, content, approval, on the seed | One queued message per person and channel with permission, text filled, own address, checked against people chosen without our SQL | A1, A7, P1 |
| 38 | Every permission and channel combination | Only permitted and chosen channels | A7, P1, P6 |
| 39 | The same approval again, 20 at the same time, and after a lost answer | One set of messages; the first receipt each time | A3, P3 |
| 40 | The connection cut at each statement of the approval; the process killed in between | All or nothing; the same approval afterwards succeeds | A1, P3 |
| 41 | Old version: after new content, after a channel change, from another tab | Refused, no message | A4, P4 |
| 42 | While content runs; no text for a channel that is on; no segment | Refused | L1 |
| 43 | One recipient over a limit, for each of the three fields | Refused, no message | A5 |
| 44 | Nobody in the list; one channel empty and the other not | Refused; approved | A6 |
| 45 | List changed: fewer, more, same number but others, after midnight | Refused, no message; approved with the new `List` | L3, P5 |
| 46 | Repeat without confirmation; with it; one approved after the confirmation; two at the same time | Refused; approved; refused; exactly one approved | L2, P2 |
| 47 | A second message for the same three, and a text over a limit, straight into the table | The database refuses | A2 |
| 48 | A permission withdrawn, a name and a phone changed after the approval | Messages unchanged | P7 |
| 49 | Rights of `campaign_app` | Reads and adds messages, changes and deletes none | A2 |
| 50 | Endpoint: unreadable body, unknown campaign, other site; receipt and `GET /{id}` | 400, 404, 403; numbers per channel | A9 |
| **B9. The page: content and channels** | | | |
| 51 | Every content state, with and without an earlier text | The texts of S5; the earlier text marked as earlier; approval closed while running | S5 |
| 52 | "Yeniden üret": one request on a double click; the answer lost; refused | One; the page reads the campaign again and shows what is stored | C6, P12 |
| 53 | HTML and line breaks in the texts | Shown as text | P7 |
| 54 | Channel switches: saved, refused, lost, after a refresh, both off | Shows what is stored; approval closed while saving | P6 |
| 55 | Each warning and problem | A sentence that names what was found | S4 |
| **B10. The page: approval** | | | |
| 56 | The button with the numbers per channel; too long; nobody; everyone | What will be sent; closed with the reason; the warning of 03 stays | A5, A6 |
| 57 | A repeat | The other campaign and its time; approval only after the separate confirmation, which a new repeat takes back | S1 |
| 58 | Sends the version and list that were shown; a double click; refused | One request; the new numbers are shown and nothing is approved by itself | A4, S2 |
| 59 | The answer lost | The page reads the campaign: approved, or can be approved again | P3 |
| 60 | An approved campaign, also after a refresh | Time, numbers per channel, no switches or buttons | A8, A9 |

**Added on 2026-12-28 after the review, approved by the user (B11):**

| # | Case | Expected | Basis |
|---|---|---|---|
| 62 | Words that give something, by their beginning, also in capitals and with endings: bizden, ikram, cabası, cabadan, masrafsız, karşılıksız, bedelsiz, beleş, "ücret yok", "ücreti yok", "ücret alın", "ücreti alm", yarım fiyat, kupon, indirim, iade, faiz, "vade fark", taksit, peşinat, çekiliş, ekstra, puan, bonus, cayma, garanti | `promise`; none if the brief has the same word. "indirim": none if the brief has a percentage or an amount. The first twelve: none if the brief gives something away in another of these words or as ücretsiz, bedava, hediye, armağan | S4, tried on 330 texts |
| 63 | A number in words in the brief, the same in digits in the text: "iki halı" and "2 halı", "üç gece" and "3 gece" | Accepted. `number` for: another value; "yüzde otuz" or "otuz lira" and a bare "30"; "bir kampanya" and "1". `audience` if the brief has it only as a condition | S4 |
| 64 | `api` stopped, or the network silent, while the database gives no answer | Ends by itself, nothing half done, other approvals not blocked for longer than 30 s | A1, P3, P10 |

- **Mutation list (row 61, A10):** faults in `content`, the approval SQL and the versions, at least one for each of: permission, channel, version, list, repeat, length, empty list, late result, each check code.
- **Existing tests:** `appRights` gets the table `messages`. Helpers that count the calls of the LLM (`counting`, `counted` and the like in `internal/httpapi` and `cmd/api`) leave out content requests; their expected numbers stay. Both go in with `Test-Change-Approved`.
- **By hand:** the whole way in the browser with the mock, with briefs that are not examples.

## Comments

- **2026-12-28, questions before the scope:** S1 (separate confirmation for the same brief or the same segment rule), S2 (asked again at every difference of the list, also with equal numbers), S3 (the marketer turns a channel off before the approval; the choice is stored), S4 (every number written in digits is looked for in the brief), S6 (a text above a limit is shown with its error and cannot be approved) and S7 (one fixed text per channel from the mock) were proposed by the AI and approved by the user. S5 (what happens when "produce again" fails) the user wanted in more detail.
- **2026-12-28, three proposed limits questioned:** The AI had listed as out of scope: a number of the brief used in another meaning, an amount or percentage written in words, and links and codes the mock does not understand. The user did not take them as they were and asked to weigh each. The AI proposed a warning for a number that is only an audience condition, comparing numbers in words, and a mock that knows links and codes.
- **2026-12-28, untried proposals sent back:** The AI had presented the words that promise something ("ücretsiz") and the rule for codes without having tried them, and left links without `https://` as a limit of the mock. The user had both tried and asked for a solution to the limit. The trial (54 texts and 11 briefs in a throwaway copy) found two leaks the AI had not named: a code in small letters, and `{{first_name}}.com`, which gives every recipient a link; the AI's own expected result for the second was wrong at first. Both are closed in the prototype. A missing space after a full stop ("bitti.Hemen") is taken for a link: it costs a second call, at worst an error. Awaits the user.
- **2026-12-28, S5 and the three limits approved:** The user approved S5 as detailed and all three additions with the rules of the trial.
- **2026-12-28, scope approved:** The user corrected the wording of two consequences ("gets it twice", "half the audience"): they are possibilities under a condition, and it can be any number of times or any part of the audience. The rows already covered that, so they stayed.
- **2026-12-28, agent review.** The main session read the whole diff, ran the `test:` commits in separate copies, tried the flow in the browser (own compose project, briefs that are not examples) and planted faults beyond the mutation list. Found and fixed test first:
  - The same rule with its cities or conditions in another order was no repeat, so a person could get the same offer more than once without the confirmation (24a9824, 28c935a).
  - "30 ürün" passed when the brief had only "%30" (6b19919, 05cae26).
  - The page of an approved campaign showed the numbers of today beside the receipt (09ca2b0, 71986ac).
  - Tests were missing for: a permission that moves to the other channel (a299c7a), a second click at once and an approval that cannot be read (e9d6010), the channels in the LLM request (393c70e), a change during an approval (6352cc8), a browser that leaves during one (8d9a0c4). The code was right in all five.
- **Blind check** (Sonnet 5.6, 103,000 tokens, 7 min; 24 tests): two leaks, fixed test first: a code in quotes (9c192c8, 4bfa0f3) and numbers in other digits or joined words such as "yüzdeelli" (ea7b69e, b3e3ddb). The agent that wrote the code then found "yüzde-elli" and "otuz buçuk" (4189833, d18b4ad) and a slowdown it had made itself: 18 s for one word of 4,000 letters under the race detector (b6033ee, test 66a9350). A brief that asks for one channel is not recognized by the mock and proposes nothing: criterion of 04. Five of its tests entered the repository, rewritten (8524f0d).
- **Two tests were faulty, not the code:** `cmd/api/approve_test.go` asked whether the connection was cut before the cut had been reported and failed at random; `web/src/views/CampaignUnread.test.ts` clicked checkboxes outside a document. The user approved both repairs on 2026-12-28 (ad85774, 3f944c8); no expected result changed. `make test` passes on the branch since then.
- **TDD:** `a3e65fc` does not compile on its own: `errNotImplemented` is missing in `internal/db/approval.go`. With that line its six Go tests fail as expected. The code agent saw the red run before writing the code for B1, B5, B9 and the fixes; for the other behaviors the main session or the agent ran it afterwards. `Test-Change-Approved`: 87bb43b (the table `messages` in `appRights`) and 65b9ad6 (content calls left out of the counters), both in the approved scope.
- **Cost of the checks:** look from outside 49,000 tokens; the agent for the tests about 1.6 million and the agent for the code about 1.0 million, summed over their rounds as reported.
- **User decision, 2026-12-28, `api` stopped while the database is silent:** The AI had listed it as not covered and accepted in the design; the user wanted it tested. Nine cases pass on the existing code: the process ends by itself after about 20 s, and neither a text nor an approval is left half done (2732377). Writing them showed a path nobody had named: if the network goes silent in the middle of an approval, PostgreSQL keeps its locks and no campaign can be approved, still after 30 s. Fixed: the database ends such a transaction after 10 s (f50a1f4, 956c60d).
- **User decision, 2026-12-28, warnings for promises outside the list:** The AI had proposed "bedelsiz", "beleş", "yarım fiyat", "al ... öde" and single words in capitals without having tried them; the user wanted them tried first. Tried on texts written by agents that did not know the rules (first set 100 honest and 50 invented, second 120 and 60): the proposal found 29 instead of 27 of 50, so it is dropped. Another list ("bizden", "ikram", "kupon", "indirim", "iade", "faiz", "taksit" and the like, unless the brief has the offer) found 47 instead of 20 of 60 in the second set. In the code as built (0baa7c3, 8b79892), honest texts warned about or refused for nothing went from 9 to 8 of 120. Words were taken from the first set; the exceptions and a few words were adjusted on the second. The user approved the new list, and that a number the brief writes in words is accepted in digits (row 63).
- **User decision, 2026-12-28, browser test and time:** The user asked what trying the page by hand meant and what a test would gain. It had been Claude in Chrome with screenshots, once, for four situations. The user made one browser test of 19 a must: brief, text, approval, receipt and the warning of a repeat. The AI proposed to make 13 smaller because 05 took longer than estimated; the user rejected that for now.

## Test report

Written on 2026-12-28, after the agent review. Planted: the fault was put into a copy outside the repository, or is in the mutation list, and the test failed. "red": the assertion itself failed before the code existed.

**Not covered**

Reviewed again on 2026-12-28 under the rule "a label needs an experiment" (`CLAUDE.md`), at the request of the user. Two rows were worse than written before.

| Case | What the marketer and the person who gets the message could experience | Tried, and what came out | Why there is no test |
|---|---|---|---|
| A word of the brief that is also a number: "500 TL altı" (6), "yüz bakım" (100), "kırk yılda bir" (40), "bin kere" (1,000) | The text may name that number without a unit, "6 ürün", although the brief does not; if the marketer does not notice it, a person may get a wrong number | 19 texts for 4 briefs: 7 pass, all without a unit; every one with %, TL, gün, ay, kat, puan or taksit is refused. **Before, the row named only "yüz"** | Would pin a wrong behavior; question to the user |
| The owner of the database empties the tables or changes messages | The page says "approved, sent to N" while nobody gets anything, or people get a changed text. After `RESTART IDENTITY` a new campaign gets an old number, and with it old keys at the provider: people may get nothing although it looks sent | `UPDATE`, `DELETE` and `TRUNCATE` of `messages` and `TRUNCATE campaigns CASCADE` all succeed as the owner; `UPDATE` and `DELETE` of an approved campaign are refused. **Before, the row did not name the numbers used again** | Criteria added to 10 |
| A promise without a listed word, or a code without a digit and without "kod" next to it ("BAHAR ile alın") | No warning; if the marketer does not notice it, a person may get an offer or a code that does not exist | 60 invented promises: 13 unnoticed | A list cannot name them all |
| A date or time the brief writes another way ("10.00-18.00" and "18.00 saatleri", "ikinci ürün" and "2. ürün") | A second call, at worst an error; nobody gets anything wrong | 220 honest texts: 5 refused | Would pin a wrong refusal |
| How the page looks in a real browser, line breaks in the email included | The marketer could misread a text | Seen by hand once, with the mock | 19: the small part tries the way through the page, not its looks |

No longer open: every amount in words from 1,000 to 999,999, also in one word, against its digits and against the next number: 3,996,000 comparisons, 0 wrong (3.5 min, so the test keeps every 7919th). The test of "onay, altın, yüzünden" was seen to fail with a planted fault (a word that begins with a number word counts).

Closed by another ticket:

| Case | What happens | Closed by |
|---|---|---|
| A permission withdrawn after the approval | A person could get a message on a channel they no longer permit | 10, criterion "read right before every attempt" |
| A message possibly delivered is sent again | A person could get it more than once | 10 and 12, the same idempotency key at every attempt; 05 gives the permanent row |
| A brief that asks for one channel | The mock does not recognize it; nobody gets anything | 04, criterion "only that channel is proposed" |
| What the real Claude writes | More second calls or errors than with the mock | 06 and its eval |
| A text that is too long for somebody | The approval is closed; it can only be produced again | 07, editing |

**Covered**

| Row | Test | Case and expected result | How the fault is known |
|---|---|---|---|
| 1 | `internal/content/check_test.go:79` | three variables accepted in every field | planted: every variable is refused |
| 1 | `internal/content/check_test.go:87` | 11 other variables/braces -> variable | red; planted: an unknown variable |
| 2 | `internal/content/check_test.go:95` | 9 link forms -> link, Found as written | red; planted: a link that is not in the brief |
| 2 | `internal/content/check_test.go:107` | brief link with/without https accepted; look-alikes, other path, www -> link | red; planted: a link that is not in the brief, any part of a link is enough |
| 3 | `internal/content/check_test.go:129` | variable in a link -> link | red; planted: a link made with a variable, a link that is not in the brief, every variable is refused |
| 4 | `internal/content/check_test.go:137` | equal numbers of the same kind accepted | planted: every number is refused, a word that begins like a number counts |
| 4 | `internal/content/check_test.go:156` | other value or kind -> number | red; planted: a number that is not in the brief, a number of another kind, every number is refused |
| 5 | `internal/content/check_test.go:214` | words = digits both ways; off by one refused | red; planted: a number that is not in the brief, hundreds in words are lost, thousands in words are lost |
| 5 | `internal/content/check_test.go:253` | 7 units, both ways | red; planted: a number that is not in the brief, every number is refused, a word that begins like a number counts |
| 5 | `internal/content/check_test.go:266` | bir gün, bir tıkla, on numara, iki ürün accepted | planted: every number word counts |
| 6 | `internal/content/check_test.go:274` | codes -> code | red; planted: a code that is not in the brief, a mixed code is no code |
| 6 | `internal/content/check_test.go:301` | brief code, "indirim kodunu", "bu kodu", 500TL accepted | planted: every number is refused, every code is refused, ordinary words are codes |
| 7 | `internal/content/check_test.go:324` | every Cc/Cf, U+FFFD, line separators -> character | red; planted: a format character, a line break outside the body, a control character |
| 7 | `internal/content/check_test.go:341` | \n in body accepted | planted: every variable is refused, no line break in the body |
| 8 | `internal/content/check_test.go:349` | -> empty; a lone variable accepted | red; planted: an empty text, every variable is refused |
| 8 | `internal/content/check_test.go:362` | 4000 ok, 4001 size | red; planted: a text of any size |
| 9 | `internal/content/check_test.go:376` | missing/extra text refused with field | red; planted: an empty text, a text for a channel that is off |
| 10 | `internal/content/warnings_test.go:34` | days, orders, lira, dates -> audience | red; planted: a number of a condition is not named, every number is refused, a word that begins like a number counts |
| 10 | `internal/content/warnings_test.go:72` | no audience warning | planted: a number that is also promised is named |
| 11 | `internal/content/warnings_test.go:96` | -> promise, also capitals and endings | red; planted: a promise is not named |
| 11 | `internal/content/warnings_test.go:115` | none | planted: yarın and the brief count as promises |
| 12 | `internal/content/warnings_test.go:130` | missing, only for SMS | red |
| 13 | `internal/composer/content_test.go:52` | no tools, strict schema, 3-key message, fixed system | red |
| 14 | `internal/composer/content_test.go:127` | 1 call, texts untrimmed | red |
| 14 | `internal/composer/content_test.go:136` | 2 calls, problems told | red; planted: a bad answer is final, the texts are not checked |
| 14 | `internal/composer/content_test.go:162` | InvalidContent after exactly 2 | red; planted: a bad answer is final, the texts are not checked, three calls |
| 15 | `internal/composer/content_test.go:183` | 20 bad shapes -> json, 2 calls | red; planted: a bad answer is final, the texts are not checked, three calls |
| 16 | `internal/composer/content_test.go:252` | error, no retry | red; planted: a bad answer is final |
| 16 | `internal/composer/content_test.go:273` | deadline error after 1 call | red |
| 16 | `internal/composer/content_test.go:284` | late answer dropped | red; planted: a late answer is taken |
| 17 | `internal/mockllm/content_test.go:59` | valid texts with the discount, 3 channel choices | red |
| 18 | `internal/mockllm/content_test.go:86` | <=160 with longest names, codes | red |
| 19 | `internal/mockllm/content_test.go:114` | recognized, letter for letter | red |
| 19 | `internal/mockllm/content_test.go:132` | same for codes | red |
| 19 | `internal/mockllm/content_test.go:149` | still refused | red |
| 20 | `internal/mockllm/content_test.go:165` | link length 1-200: whole or absent in SMS, always in body | red |
| 21 | `internal/db/content_test.go:96` | claim only when allowed; version, 70 s | red; planted: a claim does not look at the segment, two productions at once, a claim keeps the version |
| 22 | `internal/db/content_test.go:260` | twice, after finish, 20 at once: one attempt | planted: a claim does not look at the version, a claim keeps the version |
| 23 | `internal/db/content_test.go:298` | late/old/after approval: nothing written | planted: a result keeps the version, the result of another attempt is taken, a production cut off blocks for ever |
| 24 | `internal/db/content_test.go:360` | earlier text stays, problem, version | planted: a result keeps the version, a claim keeps the version, a failure wipes the text |
| 25 | `internal/db/content_test.go:379` | interrupted, claimable | planted: a production cut off blocks for ever |
| 26 | `internal/db/content_test.go:412` | choices, refusals, off/on, 20 at once | planted: a claim does not look at the version, two productions at once, a channel keeps the version |
| 27 | `internal/db/content_test.go:487` | store refuses every change | planted: an approved campaign is taken for changeable |
| 27 | `internal/db/content_test.go:521` | every column and DELETE refused as owner | planted: an approved campaign can be changed, an approved campaign can be deleted |
| 28 | `internal/httpapi/content_test.go:145` | produced by itself, 1 call, <=60 s | planted: the mock writes another discount, content without a time limit |
| 28 | `internal/httpapi/content_test.go:182` | mock end to end | planted: the mock writes another discount |
| 28 | `internal/httpapi/content_test.go:192` | 5 outcomes: no call, no keys, 409 | red; planted: no reason of the store is known to the endpoints |
| 29 | `internal/httpapi/content_test.go:266` | 1 call, 409 for repeats | planted: a claim does not look at the version, neither version nor running production is looked at |
| 29 | `internal/httpapi/content_test.go:294` | one 202, 19 x 409 | planted: neither version nor running production is looked at |
| 30 | `internal/httpapi/content_test.go:352` | 48 overlapped, own text | planted: the text of the newest brief for all, the mock writes another discount |
| 31 | `internal/httpapi/content_test.go:393` | failed/interrupted, again works | planted: a failure wipes the text, a panic stops the process |
| 31 | `internal/httpapi/content_test.go:417` | interrupted, earlier text | planted: stop does not end the content |
| 31 | `cmd/api/content_test.go:85` | same through serve() | planted: a production cut off blocks for ever |
| 31 | `cmd/api/content_test.go:133` | running, then interrupted, again | red; planted: a production cut off blocks for ever |
| 31 | `cmd/api/content_test.go:198` | earlier text intact, again | red; planted: a production cut off blocks for ever |
| 32 | `internal/httpapi/content_test.go:432` | 400/413/404/403/409, row unchanged | planted: a claim does not look at the version, sentences without what was found, switches swapped |
| 33 | `internal/httpapi/content_test.go:497` | stored and returned as written | planted: quotes are doubled in a text |
| 34 | `internal/db/preview_test.go:34` | counts as /recipients; List changes with pairs only | planted: an SMS without permission, permissions swapped, an email although the channel is off |
| 34 | `internal/db/preview_test.go:89` | another List after midnight | planted: the day of the clock, not of the approval, people outside the segment |
| 34 | `internal/db/preview_test.go:259` | ErrNoCampaign, ErrNotReady | red |
| 34 | `internal/httpapi/approval_test.go:62` | GET approval shape; 404 | planted: the page gets no list |
| 35 | `internal/db/preview_test.go:137` | limits with real values, per permitted person | planted: an SMS without permission, an email without permission, permissions swapped |
| 36 | `internal/db/preview_test.go:209` | same brief/rule named with time | planted: the same brief is no repeat, the same rule is no repeat |
| 37 | `cmd/api/approve_test.go:141` | exact message set on the seed via run() | planted: receipt channels swapped |
| 38 | `internal/db/approve_test.go:132` | 4 permissions x 3 choices | planted: an SMS without permission, an email without permission, permissions swapped |
| 39 | `internal/db/approve_test.go:182` | first receipt, one set; other version ErrApproved | planted: an approval of another version gets the receipt, an SMS without permission, an email without permission |
| 39 | `internal/db/approve_test.go:213` | 20 at once: one set | planted: approvals do not wait for each other, an SMS without permission, an email without permission |
| 40 | `cmd/api/approve_test.go:387` | cut at every client message, lost statement / lost answer: all or nothing | red; planted: messages and approval in two transactions, messages written outside the transaction, a failed commit is taken as done |
| 40 | `cmd/api/approve_test.go:445` | SIGKILL before / at commit | red; planted: messages and approval in two transactions, messages written outside the transaction |
| 41 | `internal/db/approve_test.go:240` | ErrOldVersion, no message | planted: a channel keeps the version, another version is approved |
| 42 | `internal/db/approve_test.go:263` | running, no text, no segment refused | planted: approved while content runs, approved without a text |
| 43 | `internal/db/approve_test.go:300` | ErrTooLong per field; at limit approved | planted: a text over a limit, the last name for the first |
| 44 | `internal/db/approve_test.go:327` | ErrNobody; one channel empty approved | planted: nobody is approved, an SMS without permission, an email without permission |
| 45 | `internal/db/approve_test.go:345` | fewer/more/others/pairs/midnight/unknown List | planted: a changed list is approved, the day of the clock, not of the approval, an SMS without permission |
| 46 | `internal/db/approve_test.go:393` | ErrRepeat until all named | planted: a repeat without confirmation, any confirmation is enough, the same rule is no repeat |
| 46 | `internal/db/approve_test.go:425` | 2 and 8 overlapped (messages locked): exactly one | planted: a repeat without confirmation, the same rule is no repeat, approvals do not wait for each other |
| 47 | `internal/db/approve_test.go:479` | 23505 / 23514; limits at value | red; planted: an SMS of 161 characters, a message may repeat |
| 48 | `internal/db/approve_test.go:524` | messages unchanged | planted: an SMS without permission, an email without permission, permissions swapped |
| 49 | `internal/db/approve_test.go:536` | insert/select only | red; planted: the app may delete messages |
| 49 | `internal/db/role_test.go:77` | existing test, appRights changed | red; planted: the app may delete messages |
| 50 | `internal/httpapi/approve_test.go:20` | 400/413/404/403/409, receipt, approved, repeat | planted: the page gets no list, receipt channels swapped |
| 55 | `internal/httpapi/sentences_test.go:17` | 8 codes -> sentence with Found | planted: sentences without what was found |
| 55 | `internal/httpapi/sentences_test.go:47` | 3 warnings -> sentence | planted: the promise is not said |
| 51 | `web/src/views/CampaignContent.test.ts:119` | 8 states: texts, button, "Önceki metin", running polls | red; planted: not polled while content runs |
| 52 | `web/src/views/CampaignContent.test.ts:187` | one POST; lost/refused shows stored | red; planted: a refusal is not shown |
| 53 | `web/src/views/CampaignContent.test.ts:229` | as text, newlines kept | red; planted: texts as HTML |
| 54 | `web/src/views/CampaignContent.test.ts:243` | stored state; PUT body; approve closed while saving | red; planted: switches stay after a refusal |
| 55 | `web/src/views/CampaignContent.test.ts:312` | sentences shown; nothing without content | red |
| 56 | `web/src/views/CampaignApproval.test.ts:100` | labels per channel; closed with reason; everyone warning | red; planted: email counted as SMS; open although too long |
| 57 | `web/src/views/CampaignApproval.test.ts:169` | named, confirm box, reset on new repeat | red; planted: no confirmation needed; confirmation stays |
| 58 | `web/src/views/CampaignApproval.test.ts:222` | exact body, one request, refusal shows new numbers | red; planted: the repeats are not sent |
| 59 | `web/src/views/CampaignApproval.test.ts:267` | reads campaign | red |
| 60 | `web/src/views/CampaignApproval.test.ts:302` | receipt, no controls | red; planted: numbers of today after the approval |
| 6 | `internal/content/codes_test.go:10` | a code in other case than the brief: `code`, both ways | red; planted: a code that is not in the brief |
| 6 | `internal/content/quoted_codes_test.go:20` | “BAHAR” koduyla, «BAHAR» kodu, "Kodu girin: BAHAR": `code` | red; planted: a code that is not in the brief |
| 6 | `internal/content/quoted_codes_test.go:38` | the code of the brief in quotes, "hediye kodunuz": accepted | planted: every code is refused |
| 6 | `internal/content/half_and_quoted_after_test.go:34` | Kodunuz “bahar”: `code` | red; planted: a code that is not in the brief |
| 6 | `internal/content/half_and_quoted_after_test.go:52` | the same with the code in the brief: accepted | planted: every code is refused |
| 6 | `internal/content/unusual_test.go:25` | "kodunuz BAHAR": `code` | planted: a code that is not in the brief |
| 2 | `internal/content/unusual_test.go:12` | IP address, shop．com: `link` | planted: a link that is not in the brief |
| 4 | `internal/content/bare_number_test.go:7` | brief %30, text "30 ürün": `number` | red; planted: a number that is not in the brief, a number of another kind, a bare number may be a percentage |
| 4 | `internal/content/bare_number_test.go:19` | brief "30 kişi", text "30": accepted | planted: every number is refused |
| 4 | `internal/content/digits_joined_test.go:24` | %９０, %٩٠, %⁹⁰, %①, %½: `number` | red; planted: a number that is not in the brief, a word that begins like a number counts |
| 5 | `internal/content/digits_joined_test.go:34` | yüzdeelli, ellibin TL, kırksekiz saat: `number` | red; planted: a number that is not in the brief, a word that begins like a number counts |
| 5 | `internal/content/digits_joined_test.go:41` | 2-999 joined, as percentage and lira, compared with digits | red; planted: a number that is not in the brief, hundreds in words are lost, every number is refused |
| 5 | `internal/content/digits_joined_test.go:60` | %30ʼa, yüzdeotuz: accepted | planted: every number is refused, a word that begins like a number counts |
| 5 | `internal/content/digits_joined_test.go:66` | onay, altın, yüzünden: no numbers | planted: a word that begins with a number word counts |
| 5 | `internal/content/half_and_quoted_after_test.go:10` | yüzde-elli, yüzde otuz buçuk: `number` | red; planted: a number that is not in the brief, a word that begins like a number counts |
| 5 | `internal/content/half_and_quoted_after_test.go:20` | %30,5 = yüzde otuz buçuk | red; planted: every number is refused, a word that begins like a number counts |
| 8 | `internal/content/long_word_test.go:36` | six texts of one word, 4,000 characters: under 2 s each | planted: the slow split of b3e3ddb |
| 10 | `internal/content/unusual_test.go:43` | 14 days written as "2 hafta": `audience` | planted: a number of a condition is not named, every number is refused, a word that begins like a number counts |
| 62 | `internal/content/more_promises_test.go:78`, `:120` | 26 words in small letters, capitals and with endings: `promise`; words of the second group and the old ones are not allowed by a gift | red |
| 62 | `internal/content/more_promises_test.go:87`, `:96`, `:107`, `:139` | no warning: the same word in the brief, a discount with a percentage or amount, another word for a gift, a listed word inside another | planted: a gift allows no other word for it, a percentage does not allow a discount, a promise inside another word, the word of the brief does not allow it |
| 62 | `internal/content/percentage_allows_test.go:10` | a percentage or an amount in the brief allows only "indirim"; every other word: `promise` | planted: a percentage allows every promise |
| 63 | `internal/content/words_in_brief_test.go:11` | "iki halı" and "2 halı", "oniki kitap" and "12 kitap": accepted | planted: words of the brief are no numbers |
| 63 | `internal/content/words_in_brief_test.go:24`, `:42` | another value, "yüzde otuz" and "30", "bir" and "1": `number`; only a condition: `audience` | red |
| 24, 25 | `internal/db/earlier_test.go:14` | approved after a failed, stopped or timed-out production; old version refused | planted: a claim keeps the version, an SMS without permission, an email without permission |
| 24, 25 | `internal/httpapi/earlier_test.go:15` | the same over HTTP; a late answer changes no message | planted: the page gets no list, a failure wipes the text |
| 26 | `internal/httpapi/channel_calls_test.go:16` | the request names only the channel that is on; one call | planted: all channels asked for |
| 21, 42 | `internal/db/notready_test.go:14` | content, channels, preview, approval in 6 states: refused | planted: a claim does not look at the segment |
| 21, 42 | `internal/httpapi/notready_test.go:11` | four endpoints: 409 | planted: no reason of the store is known to the endpoints |
| 29 | `internal/httpapi/wide_test.go:40` | 20 requests waiting at once: one 202, one call | planted: neither version nor running production is looked at |
| 27, 49 | `internal/db/rights_test.go:14` | DELETE and TRUNCATE by the app: refused | planted: the app may delete messages |
| 31 | `cmd/api/stored_text_test.go:30` | stored, answer lost: one production, can be approved | planted: a stored text stays running |
| 34, 45 | `internal/db/channel_move_test.go:11` | same people, other channel: another list, refused | planted: the list names no channel, a changed list is approved, an SMS without permission |
| 36, 46 | `internal/db/rule_order_test.go:45` | cities, conditions or groups in another order: a repeat; another value or nesting: none | red; planted: a repeat without confirmation, any confirmation is enough, a rule in another order is another rule |
| 46 | `internal/db/rule_order_test.go:107` | two orders at the same time: exactly one approved | red; planted: a repeat without confirmation, a rule in another order is another rule, the same rule is no repeat |
| 31 | `cmd/api/silent_database_test.go:349` | `api` stopped while the database is silent during a production, 5 cases: ends within 21 s; the text is wholly the earlier or the new one; can be produced again | planted: a production cut off blocks for ever |
| 40 | `cmd/api/silent_database_test.go:403` | the same during an approval, 4 cases: all messages or none; the same approval afterwards gives one full set | planted: messages and approval in two transactions |
| 40 | `cmd/api/silent_approval_test.go:52` | the network goes silent before the commit: other approvals and changes work again within 30 s | red |
| 40 | `cmd/api/killed_approval_test.go:64` | SIGKILL at each message before the commit: nothing, then one full set | planted: messages written outside the transaction |
| 40 | `internal/httpapi/approval_left_test.go:14` | request cancelled in the middle: approved once; again: the receipt | planted: the page gets no list, approval ends with the browser |
| 26, 41 | `internal/db/approval_held_test.go:20` | SMS turned off or a new text during the approval: refused, messages as approved | planted: an approved campaign is taken for changeable, the row is not locked |
| 35, 38 | `internal/db/approval_combinations_test.go:46` | 120 people with odd names, 6 rules and channel choices: messages as computed in Go | planted: an SMS without permission |
| 35, 43 | `internal/db/approval_combinations_test.go:96` | a long name without that permission does not block | planted: an SMS without permission |
| 43 | `internal/db/approval_combinations_test.go:113` | a longer name after the preview: refused | planted: no length check |
| 24, 26, 42 | `internal/db/approval_combinations_test.go:125` | failure, channels, late result, approval: the text that was shown | planted: a production cut off blocks for ever |
| 39, 46 | `internal/db/approval_combinations_test.go:165` | 18 campaigns over 6 rules: one approval per rule, each its own text | planted: approvals do not wait for each other |
| 57 | `web/src/views/CampaignRepeats.test.ts:48` | the confirmation is taken back | planted: the confirmation stays |
| 60 | `web/src/views/CampaignApproved.test.ts:93` | no numbers of today, no "Önceki metin", no problem | red |
| 52, 54, 58 | `web/src/views/CampaignUnread.test.ts:77` | one request each | planted: no guard against a second click |
| 56 | `web/src/views/CampaignUnread.test.ts:97` | no earlier numbers, no button, the error | planted: the earlier numbers stay |

`make test-mutation`: 382 of 382 caught, 8 to 9 min; it needed more connections of the test database (fd1d54c). `make test` passed at d3589b9; after it only the test 9357e58 was added, which passes with its package. It takes 4.5 min instead of 1.4, because each of the nine cases with a silent database waits 20 s.

A planted fault without an effect: content asked for although the segment was not stored. The claim in the database refuses it (row 21).

## Handoff

- **For 10:** `messages` only knows the state `queued`, and `campaign_app` may only add and read messages: 10 needs a migration for the states and rights, and `appRights` in `internal/db/role_test.go`. Address and text are already filled in the row; permission is not checked again after the approval.
- **For 07:** an edited text has to go through `content.Check` and raise the version like the other changes (`changeable` in `internal/db/content.go`).
- **For 04:** the channels of a campaign are stored and default to both; proposing only one is still open there.
- **For 06:** the text checks were tried on 330 texts written by agents, not by the real Claude; 5 of 220 honest ones were refused (times, "2. ürün").
- **`make test` takes 4.5 min:** the nine cases with a silent database wait 20 s each, one after the other, because they change the password of the shared role. Running them side by side would need a server for each.
- **To reuse:** `cmd/api/silent_database_test.go` (a network that goes silent), the cutter in `cmd/api/approve_test.go` (cut at the n-th message).
- **What worked:** planting a fault for every test whose assertion had never run red; it showed tests that failed by chance, not for the fault.
