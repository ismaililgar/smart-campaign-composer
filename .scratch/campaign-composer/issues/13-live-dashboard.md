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
