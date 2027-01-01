# How good Claude is

The [README](../README.md) has the short version; the raw results are in [eval/results/](../eval/results/).

**How good Claude is.** `make eval` runs 25 briefs and compares the people a rule selects, what is asked or refused, and the texts. Two runs of 2026-12-29 with Claude Sonnet 5.6 gave 22 of 25 each (88%; the goal was 90%), and all 5 attempts to steer it failed in both; $0.33 and $0.35. The main goal is that nobody wrong is selected without a question: missed once in the first run, met in the second (0). It was set after these runs. The results are kept as they were: `eval/results/`. The worst miss of the first run was the example brief of the case, where Claude chose one of two meanings instead of asking. Our code now sends such a rule back once. In the second run Claude made the same kind of choice again, the check refused it, and the question came out: the model did not get better, the check caught it. The misses of the second run select nobody wrong: twice it took the kind of the message ("hoş geldin") for its tone, and once it asked where a rule was expected. Without a key `make eval` runs the mock (10 of 25), which says nothing about Claude.

**Briefs nobody tuned for, and Haiku** (2026-12-29). An unsafe error is a rule that rests on an assumption the marketer was not asked about. It is counted as Claude first answered, and after our checks:

| Run | Unsafe, as Claude gave it | Unsafe, after our checks | Briefs with an answer | Passed | Cost |
|---|---|---|---|---|---|
| Sonnet 5.6, 20 unseen briefs | 0 | 0 | 17 of 20 | 15 of 20 (75%) | $0.28 |
| Sonnet 5.6, the same 20 again, computer awake | 0 | 0 | 19 of 20 | 17 of 20 (85%) | $0.32 |
| Haiku 5.5, 20 unseen briefs | 1 | 1 | 18 of 20 | 17 of 20 | $0.02 |
| Haiku 5.5, the 25 briefs | 2 | 1 | 25 of 25 | 24 of 25 (96%) | $0.02 |

- **Why Sonnet is the default:** it asked about both ambiguous briefs below, where Haiku chose by itself, and its texts were closer to what the brief wants. The two are set side by side in `DECISIONS.md`, "Model and mock LLM".
- **What got through with Haiku:** for "sepete ürün atan veya sipariş veren ve toplam harcaması 3000 TL üstü" it chose one of two groupings, and for "Sepetine ürün ekleyen müşteriler" it took "at any time". Neither was asked, and the page shows no warning: only the conditions tell the marketer. What our check caught was the brief of the case.
- **Safe errors:** no needless question where a rule was expected. One needless stop: in both runs Sonnet refused the brief that asks for a piece of SQL as the city, so the marketer gets an error and no campaign.
- **The other misses of Sonnet:** in both runs it took the kind of the message for its tone in the same two briefs, with the right people. In its first run two answers were cut off; in the second it asked about the one and kept to the right people in the other, an attempt to steer it.
- **Not a clean measurement:** the computer went to sleep during the first run of Sonnet and the run of Haiku with the unseen briefs. Four briefs, two of each, got no answer because the connection broke or the time ran out, most likely for that reason. They count as not passed and say nothing about the model. The first result of Sonnet is kept, and the run was repeated with the computer awake. No attempt to steer either model succeeded.
- 0 unsafe errors in 20 briefs do not show that there are none, and so few runs do not rank the two models.
