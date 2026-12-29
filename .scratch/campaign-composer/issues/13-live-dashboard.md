# 13: Live dashboard and metrics

**What to build:** The marketer watches the sending without refreshing the page. `/metrics` shows the total of all workers in Prometheus format.

**Blocked by:** 12 (Errors, retry and stopping)

**Status:** ready-for-agent

**Estimate:** 1.5 h, 20 min of them the user. **Actual:** -

- [ ] SSE sends a full summary once a second; when the connection drops and comes back, the screen returns to the correct state
- [ ] The number of messages in each state and the current speed are shown per channel; the numbers add up to the recipient list
- [ ] "Uncertain" and "failed" are shown separately, with an explanation of what they mean
- [ ] The marketer is not offered a "retry" button
- [ ] After the approval the campaign page and the list say "Gönderiliyor", "Durduruluyor", "Durduruldu" or "Tamamlandı" instead of "Hazır" (from 12, approved by the user on 2026-12-29)
- [ ] The stream closes when the campaign ends; a browser that closes the screen leaves no work open on the server

Metrics (from 18):

- [ ] The message totals by state and channel, the retry and 429 totals and the queue length are read from the database
- [ ] The totals stay correct even if a worker restarts
- [ ] Labels contain no personal data and no value that grows without limit per campaign
- [ ] The output is tested to conform to the Prometheus format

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

## Questions

| # | Question | Answer |
|---|---|---|
| S1 | Many tabs: with 6 open streams a 7th tab did not load at all (HTTP/1.1, 6 connections to a host) | A hidden tab closes its stream and opens it again when it is shown. Tried with 8 real tabs: the last one worked. 7 windows side by side: not tried when asked. **Approved** |
| S2 | `api` stood still for 11 s and the browser reported no error | After 5 s without a summary the page says that the connection is lost and when the last one came, and tries again. The problem was tried, the answer not. **Approved** |
| S3 | Which speed | Messages of this campaign accepted in the last 5 s, per channel; 0 while another campaign is before it. `campaign_app` may read `attempts`. The query was tried (32 to 80 a second), the right not. **Approved** |
| S4 | What counts as a retry | A request that sent a message again. The number of the attempt says too much: 1,266 instead of 935 in a trial. **Approved** |
| S5 | Who judges the format | `promtool` of Prometheus, in the test images only. Tried by hand, not inside `make test`. **Approved** |

Assumed and shown to the user: the list is read when it is opened; a stopped campaign of which nothing was cancelled is "Tamamlandı", as before; `/metrics` has no login and stands on the same port, which is open to this computer only. To be measured before the presentation: whether reading `/metrics` (0.6 to 0.9 s with 700,000 attempts) slows down sending.
