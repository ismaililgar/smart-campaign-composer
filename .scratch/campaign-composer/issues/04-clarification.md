# 04: Clarification, defaults and unsupported conditions

**What to build:** For an ambiguous or contradictory brief the marketer is asked a question and the flow goes on with the answer. An unsupported condition stops the flow. The defaults used are shown.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** ready-for-agent

**Estimate:** 3 h, 40 min of them the user (was 2 h; the mock was added). **Actual:** -

**Way of working (user, 2026-12-28): critical, not to be forgotten or cut; the safety of the LLM is very important.** Tests by one subagent and code by another, planted faults and the blind check stay, whatever is made leaner elsewhere.

- [ ] The case's example brief opens the question "Alışveriş yapmayan ile hangisini kastediyorsunuz?" (which meaning of "did not shop" is intended) with two readings and a free text option
- [ ] A different rule results from each reading, and the flow goes on by itself
- [ ] A missing time range produces a question
- [ ] All questions come at once; if the brief is still ambiguous after 2 rounds, the marketer is asked to rewrite it
- [ ] The answers are passed as untrusted data too
- [ ] The brief "İstanbul'daki kadın kullanıcılar" (women in İstanbul) stops and says that gender is not supported; no partial segment is produced
- [ ] An unstated channel, tone or language comes from the closed list in the backend and is shown as a default that was used; a default that is not on the list is rejected
- [ ] If the brief asks for one channel, only that channel is proposed
- [ ] The screen has two ready example briefs, one that leads to a question and one that does not
- [ ] With an API key at hand, the schema of the tools is tried once against the real Claude, outside the repository; the result is written here for 06

The mock for people without an API key (approved by the user on 2026-12-27; measurements at the end of this file):

- [ ] It knows a wider language: weeks, months and years, number words, verb forms, registration, "never ordered", excluded cities, "more than" and "less than", text without Turkish letters
- [ ] If the audience is understood but a word is not, it asks whether the word changes who is meant, and the question shows the conditions it understood
- [ ] A leftover word that may say who is meant ("hariç", "çıkarıp", "veya", "kadın", a number, a verb in the negative) stops the brief; the screen names the word
- [ ] The example briefs can be clicked into the text field
- [ ] Measured with a third set of briefs that nobody working on the mock has seen: no wrong rule without a question, and a rule or a question for at least 75% of the clear briefs; the result is written in the README

Contradictions and a choice of tones moved to `22-leftovers.md`.

## Draft

Written while ticket 03 was in progress and updated after its agent review. Not presented to the user, nothing tried. It may still change with the user's review of 03; the session of 04 checks it against the code.

**Gaps**

- 03 stores and shows a question as one text. Several questions with options and a free text need a structure, in the tool schema, in the table and on screen.
- How the flow goes on after an answer is not written: the same conversation (Claude's thinking blocks would have to be stored) or a new one.
- "2 rounds" needs a counter that survives a restart, and a state for "please rewrite the brief".
- In 03 a campaign in the state `question` can be tried again; with answers this has to mean something else.
- Who decides that a default was used is not written: the LLM reports it, or the backend sees that a value is missing.
- Channel, tone and language have no place in the output of the LLM yet. Tone and language matter only from 05 on, the channel already for the number of people.
- Whether a missing time range is asked for the number of orders and spending too: 02 left this open, there "no period" means all time and the screen says so.
- The mock refuses every word it does not know, so today a brief with "kadın" is "not recognized", not "gender is not supported".
- Contradictions have no definition. Some can be seen in the rule (at least 5 and at most 2 orders), others only in the text.
- An answer in free text can contain a new condition, an unsupported one or an injection.
- The marketer can leave a question open for days; "last 30 days" then counts from another day than when the brief was written.

**Questions**

| # | Question | Proposed answer |
|---|---|---|
| Q1 | Same conversation or a new one after an answer? | A new one: brief, questions and answers together as JSON data. Nothing of Claude's messages has to be stored, and a retry works the same way |
| Q2 | Form of a question? | Text, 2-4 options, always a free text field added by the screen. At most 3 questions at once |
| Q3 | Must every question be answered? | Yes, one option or a text; the answers of a round are sent together |
| Q4 | Limits of a free text? | 500 characters each; same checks as the brief |
| Q5 | After the second round is still unclear? | The campaign ends in "rewrite the brief"; its text can be taken over into a new campaign |
| Q6 | A brief without a time range? | Cart and purchase: ask. Number of orders and spending: no question, "tüm zamanlar" is shown, because the rule has that meaning |
| Q7 | Who reports defaults? | `propose_segment` gets `channels`, `tone` and `language`, each a value of a closed list or `null`. For `null` the backend fills in the default and marks it; the LLM cannot name a default itself |
| Q8 | A tone or language outside the list? | Language other than Turkish: unsupported. Tone: a closed list of a few, to be decided with 05 |
| Q9 | Contradictions in the mock? | One pattern: the lower limit of a total is above its upper limit. Real contradictions are measured with Claude in 17 |
| Q10 | Unsupported conditions in the mock? | A short list of words for gender and age gives `report_unsupported`; everything else stays "not recognized" |
| Q11 | One channel in the brief? | The numbers on screen are those of that channel; the other is shown as turned off |
| Q12 | Answers and a second open tab? | Answers carry the round they belong to; those of an earlier round are refused |
| Q13 | Does 04 need a design note? | `CLAUDE.md` names only 02, 03, 08 and 10. The table and the tool schema change, so half a page is proposed |

**Note from the closing of 03: the mock fed by real answers**

- The user has an API key with $15 of credit. Their view: testing with a mock alone is expensive, because it rests on guesses; testing with the real LLM alone burns credit. They want the mock to be fed by real answers of the LLM. Not decided how; the session of 04 proposes it.
- Idea of the AI, not tried: a client in front of Claude that stores each request with its response as a file (no key, no headers). `make test` plays the files back: they show that our loop, schema and validation handle what Claude really sends, without a key and without cost. A recording is found by the exact request, so a changed prompt or schema makes it stale; that must fail loudly and never fall back to a guess.
- The mock in the running app stays honest: it may answer a recorded brief with the recorded answer, every other brief as today. The screen goes on saying that it is a mock.
- A recorded answer shows what Claude said once, not that it says so again: the eval of 06 stays.
- The trial of the schema in this ticket is the first recording. Before it: an estimate of its cost, and `./scripts/set-api-key.sh`; the key is never pasted into a conversation, because the session records are published.

**From the review of 03**
- "Son 90 günde en az 3 sipariş veren ve en az 5.000 TL harcayan": it is unclear whether the period holds for the spending too. The mock of 03 refuses it (user's decision); here it becomes a question, like the example brief of the case.
- The mock of 03 also refuses "3'ten fazla sipariş" and "5.000 TL'den az": safe, but a marketer is likely to write so.
- An empty or broken text is refused before the LLM is called, because each call costs money (user's decision). The same holds for a free text answer (Q4).
- Q13: the tests come from an agent that sees no code, so it needs at least the signatures; one more reason for the half page.

**The mock for people without an API key (2026-12-27, approved by the user)**

- The user: no API key is handed over, so the evaluators will most probably use the mock; both a wrong rule and "not recognized" are bad there. The AI had proposed to accept the gap.
- Measured with briefs written by two agents that saw neither the code nor the example list (`.scratch/campaign-composer/mock-briefs/`). The mock of 03 on `first.jsonl` (150): no wrong rule, but 84 of the 86 clear briefs are not recognized; the other 2 end in the question.
- Tried with a prototype outside the repository: a wider language (folded Turkish letters, number words, weeks, months and years, verb forms, registration, "never", excluded cities, "more than"), and a question when the audience is understood but a word is not: "I understood ...; I do not know 'VIP': does it change who is meant?". A leftover word that may say who is meant ("hariç", "veya", a number, a verb in the negative) still stops the brief.
- Result on `second.jsonl` (100), which the prototype was not adjusted to: of 70 clear briefs 6 give a rule, 8 the question about "did not shop", 16 the question about a word, 40 are not recognized. No wrong rule without a question. In 3 questions the audience shown was wrong ("çıkarıp", "ne ... ne", "urfa ve antepte"), so the question must show the conditions, and these words belong to those that stop.
- Most frequent reasons for the 40: "6 aydır", "bu hafta" and "geçen hafta", "kayıt olup", "never ordered" beside a cart, nouns with other endings, "daha önce" with a number.
- Both sets have now been seen. The finished mock is measured with a third one.
