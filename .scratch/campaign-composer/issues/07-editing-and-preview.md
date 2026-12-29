# 07: Streaming content, editing and preview

**What to build:** The content streams to the screen live. The marketer edits the texts, can turn a channel off, and sees before approval how the message will look for real recipients.

**Blocked by:** 05 (Content and approval)

**Status:** in-progress

**Estimate:** 2.5 h, 40 min of them the user. **Actual:** -

**Must have (user, 2026-12-28):** the plainest form of the content streamed to the screen, which the case names (`docs/case.md:202`). What touches the output of the LLM or the text of a brief is critical and is worked on as in 04; the rest is done in one session.

- [ ] Every save creates a new version; a save based on an old version is rejected and a refresh is requested
- [ ] The preview is shown with 3 real recipients, including the one who gets the longest message
- [ ] Length is measured after the variables are filled with the real values of all recipients; exceeding a limit for even one person gives a blocking error
- [ ] The character count counts Turkish letters as one character
- [ ] A percentage or amount typed by hand that is not in the brief only produces a warning
- [ ] The segment cannot be edited; the screen points to changing the brief and producing a new campaign
- [ ] The text is shown as plain text; HTML does not run
- [ ] From 04: a text typed by hand that holds an API key or a card number is neither stored nor sent
- [ ] From 12, first (user, 2026-12-29): `TestARequestOnAClosedConnectionIsNotRepeated` no longer counts the look at `/readyz` as a repeated message, and `TestRetryAfterSaysHowLongTheChannelWaits` reckons from the moment the request left. Only the way of measuring changes, not what is expected; both pass under load

Streaming (from 05):

- [ ] The LLM streams JSON bound to a schema; the browser receives the SMS, subject and body field by field over SSE
- [ ] The content is stored only when the stream has ended and the whole has been validated; content cut off midway never becomes approvable

- [ ] A save whose answer was lost and that is sent again with the same text succeeds instead of saying that the version is old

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
