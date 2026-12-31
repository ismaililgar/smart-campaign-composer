# 13: Live dashboard and metrics

**What to build:** The marketer watches the sending without refreshing the page. `/metrics` shows the total of all workers in Prometheus format.

**Blocked by:** 12 (Errors, retry and stopping)

**Status:** done

**Estimate:** 1.5 h, 20 min of them the user. **Actual:** about 1 h 15 min with 19, 14:35 to 15:50 on 2026-12-29, 35 min of them the runs of the mutation list and the tests; without the review by the user; the list after it took 25 min more.

- [x] SSE sends a full summary once a second; when the connection drops and comes back, the screen returns to the correct state
- [x] The number of messages in each state and the current speed are shown per channel; the numbers add up to the recipient list
- [x] "Uncertain" and "failed" are shown separately, with an explanation of what they mean
- [x] The marketer is not offered a "retry" button
- [x] After the approval the campaign page and the list say "Gönderiliyor", "Durduruluyor", "Durduruldu" or "Tamamlandı" instead of "Hazır" (from 12, approved by the user on 2026-12-29)
- [x] The stream closes when the campaign ends; a browser that closes the screen leaves no work open on the server

Metrics (from 18):

- [x] The message totals by state and channel, the retry and 429 totals and the queue length are read from the database
- [x] The totals stay correct even if a worker restarts
- [x] Labels contain no personal data and no value that grows without limit per campaign
- [x] The output is tested to conform to the Prometheus format

## Test scope

**Status:** approved by the user (2026-12-29), with S1-S5 as proposed. The user wants everything that had not been tried in the questions to be tried and completed.

| # | Case | Expected | Basis |
|---|---|---|---|
| 1 | The stream: a first, a late and a returning reader | A full summary at once, then one a second | Criterion 1 |
| 2 | Per channel, every one of the 7 states | The numbers add up to the recipient list | Criterion 2 |
| 3 | Speed: nothing sent, sending, ended | 0; the mean of the last 5 s; not shown | Criterion 2, S3 |
| 4 | The campaign ends, the browser leaves, does not read, `api` stops, the database fails | The stream closes and leaves nothing open on the server | Last criterion |
| 5 | A campaign that is not approved or does not exist | No stream, an error | Criterion 1 |
| 6 | "Belirsiz" and "gönderilemedi" | Apart, each explained; no button to retry | Criteria 3, 4 |
| 7 | The state on the page and in the list | "Gönderiliyor", "Durduruluyor", "Durduruldu", "Tamamlandı" | Criterion 5 |
| 8 | A hidden tab; a server that stands still | S1, S2 | Criterion 1 |
| 9 | `/metrics`: empty database, all states, a worker that died, a database that cannot be reached | Right totals; 503 without the database | Metrics 1, 2 |
| 10 | `/metrics`: format and labels | Valid for Prometheus; only channel and state, no personal data | Metrics 3, 4 |
| 14 | The list stays open while a campaign is prepared or sent | Read again every 5 s; not when all is done, the tab is hidden or the page is left | User, 2026-12-29, after the presentation |

## Questions

| # | Question | Answer |
|---|---|---|
| S1 | Many tabs: with 6 open streams a 7th tab did not load at all (HTTP/1.1, 6 connections to a host) | A hidden tab closes its stream and opens it again when it is shown. Tried with 8 real tabs: the last one worked. 7 windows side by side: not tried when asked. **Approved** |
| S2 | `api` stood still for 11 s and the browser reported no error | After 5 s without a summary the page says that the connection is lost and when the last one came, and tries again. The problem was tried, the answer not. **Approved** |
| S3 | Which speed | Messages of this campaign accepted in the last 5 s, per channel; 0 while another campaign is before it. `campaign_app` may read `attempts`. The query was tried (32 to 80 a second), the right not. **Approved** |
| S4 | What counts as a retry | A request that sent a message again. The number of the attempt says too much: 1,266 instead of 935 in a trial. **Approved** |
| S5 | Who judges the format | `promtool` of Prometheus, in the test images only. Tried by hand, not inside `make test`. **Approved** |

Assumed and shown to the user: the list is read when it is opened; a stopped campaign of which nothing was cancelled is "Tamamlandı", as before; `/metrics` has no login and stands on the same port, which is open to this computer only.

## Tried after the approval

| Question | What was run | Result |
|---|---|---|
| S1 | 8 real tabs and 8 windows side by side in Chromium, a campaign being sent | Tabs: the last one counts along, the first one again after it is shown. Windows: 6 count along, **the 7th and 8th do not load** |
| S2 | Real browser; `api` frozen from about second 4 to 14, killed at about 20, back at 24 | The notice came after 5 s of silence, and at once after the kill; both times it went away by itself and the numbers went on |
| S3 | The running system as `campaign_app`, provider with 20% and 5% errors | 46.6 and 40.4 a second on the page while the campaign was sent |
| S5 | `promtool` inside `make test` | Passes; a metric without its type is caught by a test |
| `/metrics` and sending | 100 campaigns, about 667,000 messages; sending measured for 8 to 12 s | 172.3 a second alone, 173.7 while `/metrics` was read without a pause (26 reads, 0.46 s on average), 173.5 after |

## Test report

`red`: failed on an assertion at its `test:` commit, seen again by the main session in a copy. `planted`: passes from the start and fails with that fault in the code. The whole mutation list: 798 of 798 caught, 26 of them new; `make test` passes at `ea92735`. The tests of the first four `Red-Test` commits fail in a copy; those of the list were seen red before their commit.

**Not covered**

| Case | What the marketer / the person would experience | Tried | Why no test |
|---|---|---|---|
| 7 or more windows with campaigns being sent, all visible at once | From the 7th on the window stays empty until another is closed or hidden | 8 windows: 7 and 8 did not load | A limit of the browser over HTTP/1.1; in the README |
| The dashboard on a phone | The speed and the first numbers are visible, the rest after scrolling the table sideways | 400 px: the table has 579 px in 368 | Only the width of a computer is tested (19) |
| The list while `api` cannot be reached | It keeps the last states and does not say that they are old | Test: after a failed read the old state stays and the next read puts it right | The page of the campaign tells it; that the list says nothing is in the README |
| `/metrics` on far more messages | A read takes longer, over 4 s perhaps none comes | 667,000 messages: 0.46 to 0.9 s | Time depends on the computer |

**Covered**

| File:line | Case and expected result | Known by |
|---|---|---|
| db/by_channel_test.go:37 | 7 states with different numbers on each channel, beside a second campaign: counted apart | red |
| db/by_channel_test.go:76 | Speed: only what this campaign had accepted in the last 5 s | red |
| db/by_channel_test.go:131 | Sending, stopping, stopped, completed: the same on the page and in the list | red |
| db/channel_totals_test.go:14 | 11 histories of attempts: 5 retries, 2 429s, 3 in the queue | planted: 5 faults of the count |
| db/role_test.go, worker_role_test.go | The app reads four columns of `attempts`, not the reasons | red; planted |
| httpapi/by_channel_test.go:25, 45 | The same over HTTP, with the Turkish names of the states | red |
| httpapi/progress_stream_test.go:126 | First, late and returning reader: a full summary at once, then one a second, then the end | red |
| httpapi/progress_stream_test.go:176 | Not approved 409, unknown 404 | red |
| httpapi/progress_stream_test.go:194 | A reader that leaves leaves no work behind | red |
| httpapi/progress_stream_test.go:215 | The database fails: the stream closes without "end" | red |
| httpapi/progress_stream_test.go:258 | `api` stops: the stream closes within 0.5 s without "end" | planted: "end" sent, stop not noticed |
| httpapi/metrics_test.go:80, 86 | Empty database: every number is there and 0; all states, retries and 429s, a dead worker; labels are channel and state only | red |
| httpapi/metrics_test.go:145 | Without the database 503 and no number | red |
| httpapi/metrics_test.go:169, 188 | Valid for `promtool`; counter and gauge | red; planted: no type |
| cmd/api/progress_test.go:18, 55 | The real process stops at once while watched, and serves `/metrics` | red |
| CampaignWatch.test.ts:135, 152 | Every state, the speed and the sum per channel; no channel that is off, no speed at the end | red |
| CampaignWatch.test.ts:162 | "Gönderilemedi" and "Belirsiz" explained where there is one; no button to try again | red |
| CampaignWatch.test.ts:186 | One stream and no reads beside it | red |
| CampaignWatch.test.ts:213 | No stream before the approval, after the end or after leaving | planted: stream and listener stay |
| CampaignWatch.test.ts:230 | After a stop no older numbers | red |
| CampaignWatch.test.ts:251, 273 | A cut and a silent connection: notice with the time of the last summary, then watched again | red |
| httpapi/list_sending_test.go:12 | The list says which campaigns are being sent or stopped | red |
| CampaignList.test.ts | An open list is read every 5 s while something is prepared or sent; not when all is done, hidden or left | red; planted |
| CampaignWatch.test.ts:299, 316, 327 | A hidden tab holds no connection, is right when shown, and reports no lost one | red |

23 faults were planted into the page by hand, four more after the stream client was simplified; all were caught but one of the first round: opening a stream for a tab that has one. It changes nothing, because the old one is closed first. Two others of that round were not caught either; the double closing they removed was needless and is gone, and the four faults of the second round stand in its place.

**Found in the review**

- The speed was cut off at the edge of the page at 640 px; seen in a real browser only. Fixed; the browser test of 19 checks the width. The `Red-Test` line of that fix (`90884c9`) names a test that did not see the fault, which was a mistake; the check in `697ce6b` does.
- The first run of the new list missed 9 faults, because their tests stood in another package. Each has a test beside its code now.
- `TestLoginOfTheProcessStoppedWithAReaderThatStandsStill` (07, `cmd/api/stream_blocked_test.go:35`) fails always on macOS outside Docker, also without this ticket. Its text of 30,000 letters has been stopped by the limit of 4,000 since 07, so it no longer fills the connection as its comment says. In `make test` it passed. **The user approved** the change the AI proposed (2026-12-29): three texts of 4,000 letters, the most that is allowed. It now passes 4 of 4 on macOS and 4 of 4 in the test image, and fails 2 of 2 when a stop does not shorten the wait for the reader (4.2 and 4.7 s).

## Comments

- **User, 2026-12-29, at the presentation:** asked whether a list that keeps old states meets the case. It does (two places of the case, whose text is kept locally, ask for the live state of the sending, which the campaign page has), but an open list could go on saying "Gönderiliyor" after the end. The AI proposed to read it again every 5 s while something changes; the user approved, and also one merge for 13 and 19, whose commits stand on one branch.
- **Found by the last change:** the new field `sending` stood in the answer of one campaign too, where `sending` is a number of messages, and broke `TestTheStopEndpoint`. The AI had committed it (`655e6ec`) without looking at the result of the tests; `ea92735` puts it into the list only. No test was changed. Tried in a real browser: the open list went from "Gönderiliyor" to "Tamamlandı" by itself after 5 s.

## Handoff

- **Next:** 06, then 20, each with a clean context. The handoff of 06 starts with what is left of this order.
- **For 06:** the browser test and the chaos test run with the mock and must stay so: compose passes no key to them. The browser test needs the live text to stay visible for a moment (`e2e/campaign.spec.ts`, `live`); the pace of the mock is part of that.
- **For 06:** token use could go to `/metrics` (`internal/db/totals.go`, `internal/httpapi/metrics.go`), if at all: labels never per campaign, and `campaign_app` reads only four columns of `attempts`.
- **For 20:** the first `make test` downloads the browser (1.3 GB) and `promtool`; the evaluators need a network for it.
- **Browser:** the container of the browser shares the network of `api`; over any other name than localhost no brief can be sent. For Firefox and WebKit take the image `mcr.microsoft.com/playwright` of the same version.
- **On macOS** `go vet ./internal/...` fails for `internal/provider` (Linux only); in Docker it passes.
- **To avoid:** counting a planted fault as caught when the app did not even build (two of six the first time): look for the failed assertion. Committing in the same command as the test run without looking at its result.
