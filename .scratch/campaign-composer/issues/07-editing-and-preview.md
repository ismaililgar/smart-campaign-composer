# 07: Streaming content, editing and preview

**What to build:** The content streams to the screen live. The marketer edits the texts, can turn a channel off, and sees before approval how the message will look for real recipients.

**Blocked by:** 05 (Content and approval)

**Status:** done

**Estimate:** 2.5 h, 40 min of them the user. **Actual:** 1 h 29 min (counted by the hook)

**Must have (user, 2026-12-28):** the plainest form of the content streamed to the screen, which the case names (its text is kept locally, not in the repository). What touches the output of the LLM or the text of a brief is critical and is worked on as in 04; the rest is done in one session.

- [x] Every save creates a new version; a save based on an old version is rejected and a refresh is requested
- [x] The preview is shown with 3 real recipients, including the one who gets the longest message
- [x] Length is measured after the variables are filled with the real values of all recipients; exceeding a limit for even one person gives a blocking error
- [x] The character count counts Turkish letters as one character
- [x] A percentage or amount typed by hand that is not in the brief only produces a warning
- [x] The segment cannot be edited; the screen points to changing the brief and producing a new campaign
- [x] The text is shown as plain text; HTML does not run
- [x] From 04: a text typed by hand that holds an API key or a card number is neither stored nor sent
- [x] From 12, first (user, 2026-12-29): `TestARequestOnAClosedConnectionIsNotRepeated` no longer counts the look at `/readyz` as a repeated message, and `TestRetryAfterSaysHowLongTheChannelWaits` reckons from the moment the request left. Only the way of measuring changes, not what is expected; both pass under load

Streaming (from 05):

- [x] The LLM streams JSON bound to a schema; the browser receives the SMS, subject and body field by field over SSE
- [x] The content is stored only when the stream has ended and the whole has been validated; content cut off midway never becomes approvable

- [x] A save whose answer was lost and that is sent again with the same text succeeds instead of saying that the version is old

## Prototypes

Run in a copy outside the repository before the scope (2026-12-29).

| Tried | What came out |
|---|---|
| 20 different saves at once; the same save 20 times at once | One taken, 19 refused; all 20 succeed, the version goes up by 1 |
| A save repeated after somebody else has saved; a save while a text is written | Refused; refused |
| A production that ends after its time, with a save by hand in between | Its result is not taken, the text by hand stays |
| Approval against save, 60 times | 59 approvals and 1 save won; no text was queued that had not been seen |
| The samples of the preview on 5,000 people | The three are those with the longest texts, 18 ms |
| The answer cut at each of 477 places | Always the beginning of the real text (37 differences were a fault of the trial: its third input held another text) |
| LLM with an error, an answer cut short, a panic; a reader that never reads; 3 readers | The earlier text stays, state `failed`; the production does not wait; one call for all readers |
| 3 campaigns at once with 2 readers each | Each reader saw only its own text; 3 calls |
| `api` stopped with an open stream | 5.0 s and an error; with the streams closed first 2 ms and none |
| A page that takes the version when "Kaydet" is clicked | A second click after a refusal overwrote the text of the other tab; with the version from the start of the editing it was refused again. In both the approval stayed open with an unsaved text |
| Texts typed by hand through `content.Check` | "bitti.Hemen" and "{{first_name}}.Hemen" count as links, "Posta kodunu" as a code, 👨‍👩‍👧 is refused, ❤️ passes |
| The two tests of 12 with one processor and six busy loops | See S5 |

## Design

- `llm.Request.Piece`: the client hands over each piece of an answer as it arrives. The answer itself is still the `Response`; pieces are never stored.
- `composer.Stream` is `Write` with a function that gets the texts so far, from the start of each of the two tries.
- `GET /api/campaigns/{id}/content` (SSE): `event: text` with all texts so far, so that a reader who comes late or misses some has everything; `event: end`. It starts nothing. The page goes on asking as before, so a lost stream costs only the live view.
- `PUT /api/campaigns/{id}/texts`: `version` and the texts of the channels that are on.
- `campaigns.texts_typed` (migration 011): the stored texts were typed by hand.
- `GET /api/campaigns/{id}/approval` also gives `samples`, from the snapshot of the numbers.

## Paths

1-12 from the look from outside (2026-12-29, 46,000 tokens, 25 s), 13-14 found while trying.

| # | Path | Closed by |
|---|---|---|
| 1 | Approval of a text that is no longer the one on the screen | The approval names the version (05); every save raises it, row 8 |
| 2 | A save or a production during the approval | Row 9 |
| 3 | A late stream overwrites the text typed by hand | Rows 9, 10 |
| 4 | A half-written text becomes a real one | Row 6 |
| 5 | Unsaved changes at the approval | Row 17 |
| 6 | Three samples look right, somebody else gets a text that is too long or has braces | Rows 11, 14, 15; the approval measures again with the list of that moment (05) |
| 7 | Two tabs save over each other | Rows 8, 17 |
| 8 | Pieces of one stream in another campaign or production | Rows 2, 4 |
| 9 | A channel switched around an approval | 05: the choice raises the version and the approval names the list |
| 10 | Opening the stream again pays again | Row 4 |
| 11 | A text acts instead of being shown; a check is passed by | Rows 11, 12, 18. A text typed by hand never goes to the LLM |
| 12 | The answer to a save or an approval is lost | Row 10; the approval in 05 |
| 13 | An open stream holds up the end of the process | Row 7 |
| 14 | "Yeniden üret" deletes what was typed by hand | Row 13, 17 |
| - | Outside this ticket: lost answer of the provider, permission withdrawn, limit across workers, audience moves after the approval | 10, 12, 05. Real people in the preview: name and texts only, never to the LLM (row 14) |

## Test scope

**Status:** approved by the user (2026-12-29), with S1-S5 as proposed. Everything that had not been tried has to be tried and closed before the presentation.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. The answer is read while it is written** (critical) | | | |
| 1 | The answer cut at every place, with escapes, emoji as pairs and split bytes; spaces; fields in any order | Each view is a beginning of the real texts and never goes back within a try; the last one is the whole | Streaming 1 |
| 2 | A second try after a bad answer; a channel that is off; unknown keys, nested values, nonsense | Starts empty again; its text is never shown; nothing is shown, nothing breaks | Streaming 1, path 8 |
| 3 | The mock | Gives its answer in several pieces that make up the answer | Streaming 1 |
| **B2. The stream to the browser** (critical) | | | |
| 4 | A reader from the start, a late one, several, one that comes back; two campaigns at once; nothing is being written; unknown and odd numbers | All texts so far, then the end; own texts only; no further call of the LLM; ends at once; 404 for what is no number | Streaming 1, paths 8, 10 |
| 5 | A reader that never reads; one that leaves | The production goes on at its speed | Path 10 |
| 6 | Error, answer cut short, panic, process stopped in the middle | The stream ends; no half text is stored or can be approved; an earlier text stays | Streaming 2, path 4 |
| 7 | `api` stopped with an open stream | Ends at once and without an error | Path 13 |
| **B3. Texts typed by hand** (critical) | | | |
| 8 | Save; old version; 20 different at once; two tabs | New version; 409; one taken | Criterion 1 |
| 9 | Save while a text is written, after the approval, at the same time as the approval; a late production after a save | 409; what is queued is what was approved; not taken | Paths 2, 3 |
| 10 | The same save again: twice, 20 at once, after a lost answer, after another save, after the approval | Succeeds, one version; refused if another text is stored | Last criterion, path 12 |
| 11 | Per field: missing, empty, invisible, 4,000 and 4,001 characters, unknown variable, control and direction marks, broken character, API key, card number, text for a channel that is off, wrong kinds | 400 with a sentence, nothing stored, nothing logged | Criterion from 04, path 11 |
| 12 | Percentage, amount, number, link and code that are not in the brief; SQL, HTML | Stored as typed; one warning each for the first five | Criterion 5, S1 |
| 13 | `typed` after a save, after a production that worked and one that failed; a save after a failed or missing production | true, false, true; the text by hand is the text, no old problem is shown | S2 |
| **B4. Preview with real recipients** (plain) | | | |
| 14 | Different people with the longest SMS, subject and body; the same one for all; fewer than 3; permission for one channel; a channel off; nobody; no text | These three, filled up from the list; only recipients, only the texts they get; no address | Criterion 2, S3 |
| 15 | 160/161, 80/81, 2,000/2,001 characters for one person, with Turkish letters and emoji | Allowed, or blocked with the number of people | Criteria 3, 4 |
| **B5. The page** (plain) | | | |
| 16 | Live texts, label, end, stream lost, page left, production by another tab | Shown under "Yazılıyor, henüz denetlenmedi"; the page goes on asking; the stream is closed | Streaming 1, S4 |
| 17 | Editing: save, refusal, lost answer, the version from the start of the editing, unsaved changes, "Yeniden üret" after a text by hand | What was typed stays, the stored text is shown beside it; approval, channels and production are closed meanwhile; asks first | Criterion 1, S2, paths 5, 7, 14 |
| 18 | Count of characters with ş, ı, İ, emoji; HTML; the segment | One each; shown as text; the page says to change the brief | Criteria 4, 6, 7 |
| **B0. The two tests of 12** (first) | | | |
| 19 | Both under load | Pass; a faulty wait is still noticed | Criterion from 12, S5 |
| **By hand** | The whole flow in a real browser with the mock: stream, label, edit, conflict in two tabs, preview, approval | | |

## Questions

| # | Question | Answer |
|---|---|---|
| S1 | A link or code typed by hand that is not in the brief | Only a warning; for the LLM it stays refused. Tried: a refusal stops innocent texts ("bitti.Hemen", "Posta kodunu"). **Approved** |
| S2 | "Yeniden üret" after a text typed by hand | Ask first; a column says that it was typed. Not tried when asked. **Approved**, to be tried |
| S3 | Which three people | Those with the longest SMS, subject and body, filled up from the list; no phone and no address. Tried. **Approved** |
| S4 | The stream shows a text before it is checked | Yes, under a label. The stream was tried, the label not. **Approved**, to be tried |
| S5 | `TestRetryAfterSaysHowLongTheChannelWaits`: reckoning from the moment the request left is not enough under load (7.2 s instead of 5) | At least the wait after the arrival, at most the wait after the end of the attempt. Tried: 66 of 66 measured cases passed where the old measure failed in 10; 2 more had no outcome within 15 s. **Approved** |

## Matrix

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Save of typed texts: `PUT /api/campaigns/{id}/texts`, `UPDATE campaigns` | TestASavedTextIsStoredAsTypedAndARepeatChangesNothing | TestASaveAProductionAndAnApprovalAtOnce | TestSetTextsRefusalsAndRepeats | tried: browser gone 0.5 s after the request, row locked for 3 s: stored once, the repeat gives 200 and the same version | tried: row locked for 3 s: both of two equal saves 200, version up by 1; for 25 s: 500 after 5.0 s, nothing stored | tried: `api` killed 0.5 s into a save that waited: stored once (version 5 to 6), two repeats 200 and still 6 | TestAProductionPastItsTimeIsNotTakenAfterASave | TestAVersionToComeIsNotSaved | TestABadTextIsRefusedAndNeitherStoredNorLogged |

## Test report

`red`: the main session saw the test fail on an assertion at its `test:` commit. `planted`: it passes from the start and fails with that fault put into the code. Files without a folder of `internal/` in front are of the page (`*.test.ts`) or `cmd/api`.

`make test` passes at `2e115e7` (273 tests of the page, all Go packages, the chaos test with its fixed seed). The mutation list after the limit of the length: 772 faults, 771 caught in the whole run; the test of the last one stood in another package. With a test beside the code the list of `internal/content` was run again: 67 of 67. Only that test file had been added. The tests of the `Red-Test` commits were run in copies by the main session: 26 failed, one passes from the start (`TestALengthCountsLettersAndEmoji`). Blind check: 19 tests, one failed and was right.

**Not covered**

| Case | What the marketer / the person would experience | Tried | Why no test |
|---|---|---|---|
| A card number divided between the SMS and the subject | Both halves are stored and sent; the page warns of two numbers that are not in the brief | "41111111" and "11111111": 200, two warnings | Each half is an ordinary number; every field is looked at by itself |
| A key in capital letters (`SK-ANT-...`) | Stored and sent | Blind check: 200 | Keys are case sensitive, so it is none |
| What was typed is gone after leaving the page before "Kaydet" | The marketer writes it again; no question on leaving | In the browser: back on the page the editor is closed, the stored text stands | Nothing wrong is stored or sent |
| "Kaydet" without a change | "Yeniden üret" asks about a text typed by hand that the LLM wrote | Blind check: `typed` becomes true | One question too many, nothing is lost |
| An invented discount while the text is written | It stands on the screen for 1 to 2 seconds under the label; with a refused answer it disappears | Blind check: an answer with a repeated key was shown and then refused | Accepted by the user (S4) |
| An emoji joined from several (👨‍👩‍👧) | The save is refused with a sentence that names the character; the page had counted it as 5 characters | In the browser: counted as 5 | Accepted with S1, `DECISIONS.md` |
| Many open streams | Nothing is noticed | 1,000 readers of one production: all got the end, `/readyz` in 1 ms, text stored. No upper bound in the code | One marketer on this computer |
| The tokens an answer really takes | A right text could be cut off by a limit that is too low, and the marketer would see an error | Not with the real Claude: the 8,000 are reckoned from 2,240 letters and room for thinking, measured only with fake answers | No API key here; 06 measures it (criterion added) |
| Pieces of the real Claude | The live view could come in larger steps | 25 ms and 4 letters a piece in the mock: 23 steps in 0.8 s | No API key in the evaluation; 06 |

**Closed by another ticket**

| Case | Where and how |
|---|---|
| The page in a real browser as a test that runs again | 19 |
| Streaming from the real Claude | 06 |

**Covered**

| File:line | Case and expected result | Known by |
|---|---|---|
| composer/stream_test.go:54 | The answer cut at every place: every view is a beginning of the real texts | red |
| composer/stream_test.go:89 | A text is shown as far as it is written | red |
| composer/stream_test.go:109 | A second try starts empty; a channel that is off is never shown | red |
| composer/stream_test.go:124 | Unknown keys, nested values and nonsense show nothing | red |
| composer/stream_test.go:163 | Only the whole answer makes the result, never the pieces | red |
| composer/answer_limit_test.go:41 | An answer is stopped at the 4,001st letter of a text, in both tries | red |
| composer/answer_limit_test.go:73 | What goes on beside the texts is stopped at 64 KB | red |
| composer/answer_limit_test.go:90 | A good answer after a stopped one is taken; no piece goes back | red |
| composer/answer_limit_test.go:121 | 4,000 letters in every text are not stopped | planted: stopped at 4,000 |
| composer/answer_limit_test.go:142 | The end of the caller is no bad answer | planted: taken for one |
| composer/answer_limit_test.go:158 | Every request has a limit of 8,000 tokens | red |
| httpapi/long_answer_test.go:18 | 200,000 letters: the earlier text stays, the reason is shown, at most 6 MB reach the browser | red (268 MB) |
| content/too_long_test.go:11 | 4,000 letters are not too long, 4,001 are, in every text | planted: 4,000 counts as too long |
| composer/stream_limits_test.go:14 | A repeated key changes nothing on the screen | planted: the last one counts |
| composer/stream_limits_test.go:27 | 200,000 letters are not shown whole | planted: no bound |
| mockllm/pieces_test.go:34 | The pieces of the mock make up its answer | red |
| mockllm/paced_test.go:15 | The mock stops when it is told to | planted: it goes on |
| httpapi/stream_test.go:221 | Early, late, several and returning readers get all texts and the end; one call | red |
| httpapi/stream_test.go:287 | Two campaigns at once keep their texts | red; planted: the same texts for all |
| httpapi/stream_test.go:307 | Nothing written ends at once; 404 for what is no number | red |
| httpapi/stream_test.go:330 | A reader that does not read or leaves does not hold the production | red |
| httpapi/stream_test.go:369 | Error, short answer, panic, stop: the stream ends, nothing is stored, the earlier text stays | red |
| httpapi/stream_test.go:413 | A broken first text cannot be approved | red |
| httpapi/live_test.go:11 | An earlier production leaves the next one alone | planted: it removes its entry |
| httpapi/texts_stale_test.go:78 | Lines of the stream inside a text stay text | planted: data written without JSON |
| cmd/api/stream_test.go:16 | The process stops at once with an open stream | red |
| cmd/api/stream_blocked_test.go:34 | It stops in under 3 s with a browser that stands still | red (4.7 s) |
| httpapi/texts_test.go:64 | A save is stored as typed; the same again changes nothing | red |
| httpapi/texts_test.go:108 | 20 different saves: one taken; 20 equal: all succeed, one version | red |
| httpapi/texts_test.go:152 | No save while a text is written or without a segment | red |
| httpapi/texts_test.go:184 | Every bad input per field: 400, nothing stored or logged | red |
| httpapi/texts_test.go:263 | Only the texts of the channels that are on | red |
| httpapi/texts_test.go:289 | Percentage, amount, number, link, code: stored with one warning; SQL and HTML stay text | red |
| httpapi/texts_test.go:325 | `typed` after a save, a failed and a good production | red |
| httpapi/texts_stale_test.go:25 | A bad text with an old version is no repeat | planted: empty, zero byte, no text let through |
| httpapi/texts_stale_test.go:55 | A version to come is not saved unchecked | planted: the check left out |
| httpapi/texts_stale_test.go:133 | Save, production and approval at once, 40 rounds: one wins, only the seen text is queued | planted: a save that does not look at the campaign |
| httpapi/secret_digits_test.go:11 | A card in any digits of Unicode and a key of full width are found | red |
| db/texts_test.go:19 | A save stores with a new version; a field not sent stays | red |
| db/texts_test.go:58 | Refusals and repeats, also after the approval | red |
| db/texts_test.go:101 | A late production does not overwrite a save | red |
| db/texts_test.go:119 | Save against approval, 30 rounds: only what was approved is queued | red |
| db/texts_fields_test.go:14 | A save ends an old problem; a production ends `typed` | planted: both left out |
| db/texts_fields_test.go:33 | A text for a channel that is off is not stored | planted: the condition left out |
| db/texts_fields_test.go:57 | The longest text has the most letters, not bytes | planted: bytes counted |
| db/samples_test.go:14 | The three with the longest SMS, subject and body; only recipients, only what they get | red |
| db/samples_test.go:82 | 160/161, 80/81, 2,000/2,001 with Turkish letters and emoji | planted: characters counted as bytes |
| httpapi/samples_test.go:12 | Samples reach the page without an address | red |
| CampaignStream.test.ts:132 | Live texts under the label, no approval, end | red |
| CampaignStream.test.ts:163 | Beside the earlier text | red |
| CampaignStream.test.ts:173 | A channel that is off is left out | red; planted: shown |
| CampaignStream.test.ts:183 | A lost stream is opened again, one at a time; closed on leaving | red |
| CampaignStream.test.ts:200 | Streams that end at once do not loop | red |
| CampaignStream.test.ts:212 | An earlier live text is not shown with a new production | planted: the text is kept |
| CampaignStream.test.ts:230 | No stream without a production | red |
| CampaignEditing.test.ts:117 | Starts from the stored texts, saves with the version | red |
| CampaignEditing.test.ts:135 | Only the channels that are on | red |
| CampaignEditing.test.ts:146 | Not while running or after the approval; possible after a failure | red |
| CampaignEditing.test.ts:159 | Approval, channels and production closed until saved or given up | red; planted: each left open |
| CampaignEditing.test.ts:177 | One save on a double click | red |
| CampaignEditing.test.ts:189 | Never over the text of another tab; what was typed stays | red; planted: no conflict |
| CampaignEditing.test.ts:215 | A refusal keeps what was typed | red |
| CampaignEditing.test.ts:228 | A lost answer of a stored text is a success | red |
| CampaignEditing.test.ts:243 | The same again if nothing is known | red |
| CampaignEditing.test.ts:262 | "Yeniden üret" asks first after a typed text | red; planted: never, always |
| CampaignEditing.test.ts:281 | Count: ş, İ, emoji one each | red; planted: `length` |
| CampaignEditing.test.ts:303 | Preview with names, texts as text, lengths | red |
| CampaignEditing.test.ts:319 | No preview while editing | red; planted: shown |
| CampaignEditing.test.ts:329 | The segment cannot be edited; the page says what to do | red |

By hand, in Chrome with the mock and briefs that are not among the examples, in a compose project of its own: live texts in 23 steps under the label, beside the earlier text; approval, production and channels closed while editing; an unknown variable refused with what was typed kept; a link and a code warned about; the question before "Yeniden üret", and "Vazgeç" left the version as it was; a save of another tab gave the conflict, "Kaydet" closed, both texts to be seen; 214 messages queued, none different from the template that was shown, the longest SMS that of the first sample.

## Comments

- **Hole found and fixed (outcome of the criterion from 04):** a card number in the digits of another script (66 kinds) and a key in letters of full width were stored, sent and given to the LLM. It was so for briefs and answers since 04 and 05, too. Found by the blind check; `04aef2e`, `plain` in `internal/httpapi/secret.go`.
- **Fault found and fixed:** a browser that stands still while its connection is full held the end of `api` up for 4.7 to 5.0 s, at times with an error. The subagent had named it as untried; `0171b82`, `88a225a`.
- **Gaps in the tests:** the list had left 12 of 41 new faults uncaught. Nine were held by a second layer; bad texts with an old version, a version to come, and an earlier production that ends beside a new one had no test. All 12 are caught now. In the page 1 of 24 planted faults showed a missing test (an earlier live text at the start of a new production); two others change nothing, because `save()` and `change()` stop the same case.
- **User decided (2026-12-29):** `GET /approval` has seven keys instead of six. The AI proposed `samples` in the same answer, so that numbers and samples are of one moment, or an endpoint of its own; the user took the first.
- **User found a limit missing (2026-12-29):** the AI had presented 268 MB to one reader for an answer of 200,000 letters as harmless. The user answered that this makes no sense when a text that may be stored has at most 4,000 letters, asked to limit the production too, and to set a limit of tokens for the real LLM in 06, which the documents did not have. Only what was shown had been limited; the LLM wrote on and would have been paid for. Now the call ends at the first text above 4,000 letters: 3.2 MB instead of 268 MB, 0.65 s instead of 34 s in the same test.
- **Test changes approved:** `b1b5679` (two tests of 12 measured differently, S5), `afb769d` (seven keys).
- **A subagent called `TestABadRequestForContentOrChannelsChangesNothing` wrong** after one failure in three runs. Not seen again: 60 times on the code before this ticket and 60 on the new one, each also with one processor. It stays as it is; if it fails again, its reading of the race with `Stop` is the first thing to look at.
- **Approved by the user (2026-12-29)**, with one addition for after Wednesday: outputs of the eval with Sonnet 5.6 and with Haiku (06).

## Handoff

- **Next:** 13 with 19 in one session, then 06, then 20, each with a clean context. The handoff of 13 starts with what is left of this order.
- **For 13:** `internal/httpapi/stream.go` has an SSE that works: a write limit for a reader that stands still, `EndStreams` through `RegisterOnShutdown`. Without both, the end of `api` waits for 5 s. `followTexts` in `web/src/api.ts` closes on every error; the page opens the stream again with its next read.
- **For 19:** the content is produced by itself after the segment, so the live text is there for 1 to 2 s only. The button of a save stays closed until its answer; a script that clicks earlier does nothing. jsdom has no `EventSource`; the page tests bring their own.
- **For 06:** pieces go to `Request.Piece`, the limit is `Request.MaxTokens`. An answer that is too long ends the context of the call; its error is then expected and no failure of Claude. A stopped answer does not go back as `Assistant`.
- **Pinned rows:** `GET /approval` has seven keys. A code added to `onlyWarns` in `internal/httpapi/content.go` lets typed texts through with a warning.
- **Mutation list:** it runs only the tests of the package of the changed file, so a function needs a test in its own package. A test that reads a stream needs a limit of time, or its fault ends as `TIMED OUT`.
- **Methods that worked:** a run of only the new faults before the whole list (10 min); the blind check, which found the card numbers in other digits.
- **To avoid:** calling a large number harmless in the report without asking whether it makes sense: 268 MB was a missing limit.
