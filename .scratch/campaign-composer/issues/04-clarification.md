# 04: Clarification, defaults and unsupported conditions

**What to build:** For an ambiguous or contradictory brief the marketer is asked a question and the flow goes on with the answer. An unsupported condition stops the flow. The defaults used are shown.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** ready-for-agent

- [ ] The case's example brief opens the question "Alışveriş yapmayan ile hangisini kastediyorsunuz?" (which meaning of "did not shop" is intended) with two readings and a free text option
- [ ] A different rule results from each reading, and the flow goes on by itself
- [ ] A missing time range and a contradiction produce a question
- [ ] All questions come at once; if the brief is still ambiguous after 2 rounds, the marketer is asked to rewrite it
- [ ] The answers are passed as untrusted data too
- [ ] The brief "İstanbul'daki kadın kullanıcılar" (women in İstanbul) stops and says that gender is not supported; no partial segment is produced
- [ ] An unstated channel, tone or language comes from the closed list in the backend and is shown as a default that was used; a default that is not on the list is rejected
- [ ] If the brief asks for one channel, only that channel is proposed
- [ ] The screen has two ready example briefs, one that leads to a question and one that does not
