# 05: Content and approval

**What to build:** Once the segment is validated, the SMS text and the email subject and body are produced, checked by the backend and shown. The marketer approves the version they saw: the campaign is locked, the recipient list is fixed and the messages enter the queue. The content appears at once; streaming comes with 07.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** in progress

**Estimate:** 2 h 10 min, 1 h of them the user (first 2.5 h; given again on 2026-12-28 with the paths). **Actual:** -

- [ ] If the segment is not valid, no content call is made; the content call has no tools
- [ ] Only the variables `first_name`, `last_name` and `city` are accepted
- [ ] The limits of 160 characters for SMS, 80 for the subject and 2,000 for the body are applied; text above a limit is shown with its error
- [ ] Content with a link that is not in the brief is rejected
- [ ] If a percentage or amount is not in the brief and answers, the content is produced once more; if it still does not match, an error is shown
- [ ] The marketer can have the content produced again
- [ ] No content is produced for a channel that is turned off
- [ ] The content is JSON bound to a schema and is stored only after the whole has been validated

Approval (from 08):

- [ ] The recipient list is computed again at the moment of approval; the approval and queueing the messages are in one transaction
- [ ] Campaign + person + channel is a unique constraint in the database
- [ ] If the same approval arrives concurrently or again, it is carried out once and the first result is returned
- [ ] If the version has changed, the approval is rejected
- [ ] The length check is repeated with the real recipients at the moment of approval; it cannot be approved if a limit is exceeded
- [ ] It cannot be approved if the recipient list is empty
- [ ] No message is created on a channel for a person without permission for it
- [ ] An approved campaign cannot be changed
- [ ] The result of the approval shows the number of recipients per channel
- [ ] The mutation list is extended with the rules of this ticket and `make test-mutation` passes

Paths found by the look from outside (2026-12-27); the scope settles each, and the estimate is given again with it:

- [ ] A content call that ends after the approval, or after a newer one, changes nothing: checked in the same write
- [ ] If a campaign with the same brief is already approved, the approval needs a separate confirmation; the backend refuses it without one, also when both are approved at the same time
- [ ] If the number of recipients at the approval differs from the one the marketer saw, they are told and decide again; from which difference on is a question to the user
- [ ] "Produce again" sent twice or at the same time makes one call of the LLM; one that was cut off does not block the campaign
- [ ] An email subject with a line break or another control character is rejected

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

- **Mutation list (row 61, A10):** faults in `content`, the approval SQL and the versions, at least one for each of: permission, channel, version, list, repeat, length, empty list, late result, each check code.
- **Existing tests:** `appRights` gets the table `messages`. Helpers that count the calls of the LLM (`counting`, `counted` and the like in `internal/httpapi` and `cmd/api`) leave out content requests; their expected numbers stay. Both go in with `Test-Change-Approved`.
- **By hand:** the whole way in the browser with the mock, with briefs that are not examples.

## Comments

- **2026-12-28, questions before the scope:** S1 (separate confirmation for the same brief or the same segment rule), S2 (asked again at every difference of the list, also with equal numbers), S3 (the marketer turns a channel off before the approval; the choice is stored), S4 (every number written in digits is looked for in the brief), S6 (a text above a limit is shown with its error and cannot be approved) and S7 (one fixed text per channel from the mock) were proposed by the AI and approved by the user. S5 (what happens when "produce again" fails) the user wanted in more detail.
- **2026-12-28, three proposed limits questioned:** The AI had listed as out of scope: a number of the brief used in another meaning, an amount or percentage written in words, and links and codes the mock does not understand. The user did not take them as they were and asked to weigh each. The AI proposed a warning for a number that is only an audience condition, comparing numbers in words, and a mock that knows links and codes.
- **2026-12-28, untried proposals sent back:** The AI had presented the words that promise something ("ücretsiz") and the rule for codes without having tried them, and left links without `https://` as a limit of the mock. The user had both tried and asked for a solution to the limit. The trial (54 texts and 11 briefs in a throwaway copy) found two leaks the AI had not named: a code in small letters, and `{{first_name}}.com`, which gives every recipient a link; the AI's own expected result for the second was wrong at first. Both are closed in the prototype. A missing space after a full stop ("bitti.Hemen") is taken for a link: it costs a second call, at worst an error. Awaits the user.
- **2026-12-28, S5 and the three limits approved:** The user approved S5 as detailed and all three additions with the rules of the trial.
- **2026-12-28, scope approved:** The user corrected the wording of two consequences ("gets it twice", "half the audience"): they are possibilities under a condition, and it can be any number of times or any part of the audience. The rows already covered that, so they stayed.
