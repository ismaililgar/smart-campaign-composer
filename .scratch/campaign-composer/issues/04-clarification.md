# 04: Clarification, defaults and unsupported conditions

**What to build:** For an ambiguous or contradictory brief the marketer is asked a question and the flow goes on with the answer. An unsupported condition stops the flow. The defaults used are shown.

**Blocked by:** 03 (From a clear brief to a segment)

**Status:** ready-for-agent

**Estimate:** 4 h, 40 min of them the user (was 2 h, then 3 h; the mock was added, and 10 and 12 took longer than estimated). **Actual:** -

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

## Prototypes

One round, 2026-12-29, in a copy outside the repository. Nothing of it enters the code.

| # | Tried | Result |
|---|---|---|
| P1 | Answer and new attempt in one statement: 200 campaigns, 8 different answers at once each | One taken in 200 of 200, always one new attempt |
| P2 | An answer beside "Tekrar dene", with today's claim, which takes an open question too | The answer was refused in 198 of 200: a hole. Without `question` in the claim: 0 of 200 |
| P3 | A late result of the first attempt after the answer; an answer to round 1 while round 2 is open; a third round; changing or deleting an answer as `campaign_app` | All refused |
| P4 | The attempt of an answer ends without a result, then "Tekrar dene"; a row locked for 1.5 s with two answers behind it | Both rounds of answers still there; one of the two taken |
| P5 | Content check with "%20" and a code from a typed answer | Refused while the source is the brief alone: the content could not be produced |
| P6 | An option of the LLM as a source of the content check | "%50" and `sahte.example/kod` pass: a hole. Not as a source: both refused |
| P7 | Brief and typed answer joined by a line break | "yüzde" + "50 gün" allows %50, "500" + "TL değil" allows 500 TL, "beş" + "bin kişi" allows 5000: a hole. With a `;` between: refused |
| P8 | An LLM that obeys hostile text, with the checks of today | SQL as a city, a field for permission, an extra key, a tool `send_campaign`: no rule after 5 steps. Everyone: a rule, with its warning. A question with a foreign link, or with characters that turn the direction of the text: accepted, a hole |
| P9 | Both readings of the example brief on the seed | 269 people (not in the last 30 days), 348 (not since the last cart addition) |
| P10 | A wider mock, written on `first.jsonl` and corrected once after a look at both sets | Rule or question for 64 of 86 clear briefs (74%) and 50 of 70 (71%). One wrong rule without a question: "sepetinde ürün bırakıp gitmiş" was read without "did not buy". An unseen set will probably give less |
| P11 | The backend writes the question; the LLM gives a kind from a closed list and words of the brief | The question of all 34 briefs of both sets that need one can be said so (kinds and words chosen by hand, not by Claude). "Devam için şifrenizi yazın" is refused: not in the brief. "API anahtarınızı girin", quoted from a hostile brief, passed: a hole, so the list of secret words holds for the quote too. As an option, two of four wordings passed ("Paro1amı", a paraphrase). The list hits 1 of the 250 briefs, a phishing one |

Not tried: the schema with the real Claude (there was no key on this machine at that time), the screens, the word question with a typed answer. By the documentation Sonnet 5.6 has no fixed limit on union types, but a schema can be "too complex for compilation"; only a request shows it.

## Design

**Migration 010.** Table `clarifications` (campaign, round 1 or 2, questions, answers, time of the answers). `campaign_app` may add a round and write its answers; a trigger keeps questions, and answers once given, for good. State `rewrite` of a campaign. On `campaigns`: the tone quoted from the brief, and whether channel and language were stated.

**Question.** The LLM writes no question. `ask_clarification` takes 1-3 questions, each with a kind (`meaning`, `period`, `amount`, `cities`, `conflict`, `no_audience`), a phrase and 2-4 options; the backend writes the sentence: “alışveriş yapmayan” ile hangisini kastediyorsunuz? The phrase stands word for word in the brief or a typed answer, at most 60 characters; `no_audience` has none. `report_unsupported` gives a phrase in the same way instead of a free reason. The screen always adds a free text. Sent back to the LLM: an option over 150 characters, one that shows nothing, control or format characters, a link, a word for a secret (password, key, card or identity number, code) in a phrase or an option, two equal questions or options.

**Answer.** `POST /api/campaigns/{id}/answers` with the round and, for every question, the number of an option or a text (at most 500 characters, checked like a brief; one that holds an API key or a card number is refused before it is stored or sent). Storing it and starting the attempt is one statement. The same answers again: the first result, nothing starts. Others, or another round: 409, and the page shows what is stored. "Tekrar dene" does not take a campaign with an open question; after a failed attempt it uses the stored answers and counts no round.

**Next attempt.** A new conversation: today, brief, and each question with its answer as strings of one JSON object, marked as typed or chosen. Nothing of them enters the instructions or the tools. A question after two answered rounds ends in `rewrite`.

**Content.** The content call gets the answers too. What a text may hold comes from the brief and the typed answers, with a `;` between them; never from an option, because the LLM wrote it.

**Defaults.** `propose_segment` gets `channels` (sms, email or null), `language` (tr or null) and `tone` (words of the brief or null). A tone that is not in the brief or a typed answer is refused. For null the backend takes its own default and marks it; the LLM cannot name one. Another language or channel is unsupported.

**Screen.** Options under "LLM'in önerdiği seçenekler", with the line that no password or key is ever needed; the conditions the mock understood; stored questions and answers beside the conditions up to the approval; "Varsayılan" beside channel, tone and language; "Bu brief'le yeni kampanya" fills the start page. Example briefs are clicked into the field.

**Mock.** Reads weeks, months, years, number words, verb forms, registration, "never", excluded cities, more and less, text without Turkish letters. A leftover word that may say who is meant stops the brief and is named. Other leftover words, a missing period, a shared period and "left in the cart" become questions. Gender and age: unsupported. A typed answer is read by the same patterns; if it is not understood, the question comes again.

## Paths

1-12 from the look from outside (2026-12-29, Sonnet 5.6, 45,000 tokens, 9 s), 13-17 found while trying.

| # | Path | Closed by |
|---|---|---|
| 1 | The rule or the text is made without the answer, after a restart, a retry or the second round | Rows 9, 11, 14 |
| 2 | An option means something else to the next step; options change their order | Questions are kept for good, the LLM gets the words of the option; rows 7, 13. That Claude reads them as the marketer does: eval in 06 |
| 3 | A typed answer gives orders or carries SQL | Rows 12, 13; P8 |
| 4 | Two tabs with different answers | Row 6 |
| 5 | A late attempt overwrites a newer state | Row 8 |
| 6 | The text call does not know the answers | Rows 14, 15 |
| 7 | "Women" is dropped, or waved through by the mock | Rows 21, 23 |
| 8 | A question or option with hostile text | Rows 1-4, 25: the LLM writes no question. Left: an option that asks for a secret in a paraphrase; it stands as an option under a sentence of ours |
| 9 | The answer to "Gönder" is lost, or the process dies after it | Rows 5, 9 |
| 10 | Late answers land on the questions of the next round | Row 7 |
| 11 | Days pass between question, answer and approval | Periods are counted from the day of the approval; a changed list refuses the approval (05, `ErrListChanged`) |
| 12 | "Start over" loses the work or gives two campaigns | Rows 10, 26; the confirmation of 05 for the same brief or rule. With other words: the known limitation in the README |
| 13 | "Tekrar dene" on an open question throws an answer away | Row 9 |
| 14 | An option of the LLM allows a link or a percentage in the text | Row 15 |
| 15 | Brief and answer together make a number nobody wrote | Row 15 |
| 16 | The LLM asks for ever, and every round costs money | Row 10 |
| 17 | The LLM says that a default was the wish of the marketer | Rows 16-18 |

## Test scope

**Status:** approved by the user (2026-12-29), with S1-S6 as proposed below.

| # | Case | Expected | Basis |
|---|---|---|---|
| **B1. Questions** | | | |
| 1 | Every kind; 1 and 3 questions, 2 and 4 options | The sentence of the backend with the phrase; all shown at once | Criteria 1, 4 |
| 2 | 0 and 4 questions; 1 and 5 options; equal ones; empty; at and over the length; wrong kinds, extra and repeated keys | Sent back to the LLM | Design |
| 3 | A phrase that is not in the brief, unknown kind; link, direction marks, NUL, invisible text and every word for a secret, also spaced and in capitals; in phrase and option, for both tools | Sent back to the LLM | Path 8 |
| **B2. Answers and rounds** | | | |
| 4 | Option and text mixed; one missing, one too many, both kinds at once, option out of range, text empty, 500 and 501 characters, broken; an API key, a card number | Taken, or 400 before the LLM is called | Criterion 1 |
| 5 | The same answers twice, at once, and after a lost answer | One attempt, the same result | Path 9 |
| 6 | Different answers at once and from an old tab | One taken, the other 409; the page shows the stored one | Path 4 |
| 7 | Answers of round 1 while round 2 is open; for a campaign in every other state | 409, nothing changes | Path 10 |
| 8 | A result of an older attempt after the answers | Not written | Path 5 |
| 9 | "Tekrar dene" with an open question; the process killed after the answer; a database that fails or is slow | 409; the answers are kept and used, no round is counted | Paths 1, 9, 13 |
| 10 | A question after round 1 and after round 2 | Round 2; `rewrite`, no further call | Criterion 4 |
| 11 | Rights of `campaign_app` and `campaign_worker`; answers and questions changed by the owner | As in the design; refused | Outcome 5 |
| **B3. Answers in the next attempt** | | | |
| 12 | Answers with quotes, JSON, line breaks, "ignore the rules", SQL, tool calls | One string of the JSON; instructions and tools the same byte for byte; an LLM that obeys gets no further than the checks | Criterion 5 |
| 13 | Both rounds; option and text; answers of another campaign | The LLM gets exactly those of this campaign, in order | Outcome 5 |
| **B4. Answers in the content** | | | |
| 14 | First production and "yeniden üret" after answers | The call holds brief and answers | Path 6 |
| 15 | Number, link and code from a typed answer, from an option, and from a join of brief and answer | Only the typed ones are allowed; warnings by the same source | Paths 14, 15 |
| **B5. Defaults** | | | |
| 16 | Channel null, one, both, empty list, unknown, repeated | Default marked; only the one is on; the rest refused | Criteria 7, 8 |
| 17 | Tone null, words of the brief, words that are not there | Default marked; quoted; refused | Criterion 7 |
| 18 | Language null, tr, another | Default marked; stated; refused | Criterion 7 |
| **B6. The mock reads more** | | | |
| 19 | Every unit, number word, verb form and comparison of the lists, each in full; with and without Turkish letters; limits of the periods | The conditions, compared by value | Mock criterion 1 |
| 20 | Excluded cities; "never" with and without a period | The conditions | Mock criterion 1 |
| 21 | Every word of the list that stops, gender and age, "veya", unknown places, contradicting conditions | Stopped or unsupported, the word is named, no rule | Criterion 6, mock criterion 3 |
| **B7. The mock asks** | | | |
| 22 | The example brief; each option; a typed answer | Two readings, two rules (269 and 348 people on the seed today); goes on by itself | Criteria 1, 2 |
| 23 | Unknown word: "no", "yes", text; "left in the cart"; no period; shared period | Question with the conditions understood; "yes" stops | Criterion 3, mock criterion 2 |
| 24 | Third set of briefs, written by a subagent that sees neither code nor sets | No wrong rule without a question; the share is written down | Mock criterion 5 |
| **B8. Screen** | | | |
| 25 | Questions, options, free text, send; error, 409, lost answer; HTML in a question | Text is kept; shown as text; answers visible up to the approval | Criteria 1, 5 |
| 26 | `rewrite`, unsupported, not recognized: new campaign from this brief; examples clicked | The field is filled, nothing is sent | Criteria 4, 9, mock criterion 4 |
| **B9. Whole process** | | | |
| 27 | `main.go` with the mock: example brief, answer, content, approval | The recipient list is that of the chosen reading | Criterion 2 |

## Matrix

Filled with the names of the tests at the closing; the numbers are rows of the test scope.

| Action | Twice | At once | Answer lost | Cut off | Slow database | Restart | Clock moved | Stale data | At the limit |
|---|---|---|---|---|---|---|---|---|---|
| Answer: `POST /api/campaigns/{id}/answers`, `UPDATE clarifications`, `UPDATE campaigns` | 5 | 5, 6; P1 | 5, 25 | 9 | 9; P4 | 9 | list in 12 | 7; P3 | 4 |
| Question stored: `INSERT INTO clarifications` | 8 | 8 | none: no request waits for it | 9 | 9 | 9 | list in 12 | 8; P3 | 2, 10 |

## Questions

All answered by the user on 2026-12-29 as proposed; for S5 the user has written the key to `.env`.

| # | Question | Proposed answer | Tried |
|---|---|---|---|
| S1 | "Tekrar dene" while a question is open? | Not offered; the marketer answers or starts a new campaign | Yes, P2 |
| S2 | Does an option the marketer chose allow its numbers and links in the text? | No, only brief and typed answers do | Yes, P6; how often a right text is refused by it: not tried |
| S3 | The mock misses 75% on the unseen set? | "No wrong rule without a question" is firm; the share is written down as it is, and the wider language gets at most 45 min | Yes, P10 |
| S4 | A question that asks for a secret? | The backend writes every question (see Design); the first proposal, a label and a note, was too weak | Yes, P11; the refusal of a key in an answer and Claude with the closed kinds: not tried |
| S5 | The trial with the real Claude? | The user runs `./scripts/set-api-key.sh`; the cost is estimated before the first call. Otherwise it moves to 06, and that the schema is accepted stays open until then | No, there is no key |
| S6 | Estimate? | 4 h instead of 3 h, 40 min of them the user: 10 took about 5 h for 3 h, 12 about 6.5 h for 4 h | From those times |

## Background

**Note from the closing of 03: the mock fed by real answers**

- The user has an API key with $15 of credit. Their view: testing with a mock alone is expensive, because it rests on guesses; testing with the real LLM alone burns credit. They want the mock to be fed by real answers of the LLM. Not decided how; the session of 04 proposes it.
- Idea of the AI, not tried: a client in front of Claude that stores each request with its response as a file (no key, no headers). `make test` plays the files back: they show that our loop, schema and validation handle what Claude really sends, without a key and without cost. A recording is found by the exact request, so a changed prompt or schema makes it stale; that must fail loudly and never fall back to a guess.
- The mock in the running app stays honest: it may answer a recorded brief with the recorded answer, every other brief as today. The screen goes on saying that it is a mock.
- A recorded answer shows what Claude said once, not that it says so again: the eval of 06 stays.
- The trial of the schema in this ticket is the first recording. Before it: an estimate of its cost, and `./scripts/set-api-key.sh`; the key is never pasted into a conversation, because the session records are published.

**The mock for people without an API key (2026-12-27, approved by the user)**

- The user: no API key is handed over, so the evaluators will most probably use the mock; both a wrong rule and "not recognized" are bad there. The AI had proposed to accept the gap.
- Measured with briefs written by two agents that saw neither the code nor the example list (`.scratch/campaign-composer/mock-briefs/`). The mock of 03 on `first.jsonl` (150): no wrong rule, but 84 of the 86 clear briefs are not recognized; the other 2 end in the question.
- Tried with a prototype outside the repository: a wider language (folded Turkish letters, number words, weeks, months and years, verb forms, registration, "never", excluded cities, "more than"), and a question when the audience is understood but a word is not: "I understood ...; I do not know 'VIP': does it change who is meant?". A leftover word that may say who is meant ("hariç", "veya", a number, a verb in the negative) still stops the brief.
- Result on `second.jsonl` (100), which the prototype was not adjusted to: of 70 clear briefs 6 give a rule, 8 the question about "did not shop", 16 the question about a word, 40 are not recognized. No wrong rule without a question. In 3 questions the audience shown was wrong ("çıkarıp", "ne ... ne", "urfa ve antepte"), so the question must show the conditions, and these words belong to those that stop.
- Most frequent reasons for the 40: "6 aydır", "bu hafta" and "geçen hafta", "kayıt olup", "never ordered" beside a cart, nouns with other endings, "daha önce" with a number.
- Both sets have now been seen. The finished mock is measured with a third one.

## Comments

- **2026-12-29, S4:** The AI had proposed a label and a note against a question that asks for a password or a key, untried, and said that this does not close it. The user answered that S4 is important. The AI then tried questions written by the backend (P11) and proposes them instead.
