# 13: Live dashboard

**What to build:** The marketer watches the sending without refreshing the page.

**Blocked by:** 10 (Sending)

**Status:** ready-for-agent

- [ ] SSE sends a full summary once a second; when the connection drops and comes back, the screen returns to the correct state
- [ ] The number of messages in each state and the current speed are shown per channel; the numbers add up to the recipient list
- [ ] The message list can be filtered by state, is paginated, and shows the number of attempts and the reason for an error
- [ ] "Uncertain" and "failed" are shown separately, with an explanation of what they mean
- [ ] The marketer is not offered a "retry" button
- [ ] The stream closes when the campaign ends; a browser that closes the screen leaves no work open on the server
