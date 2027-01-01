# How to read the sessions

Raw records of Claude Code.
A few simple follow-up questions were talked through informally in a personal chat, which is not shared. No decisions were made there: every decision was made, with its reasons, in the Claude Code sessions in this folder and recorded in DECISIONS.md.
The conversations are mostly in Turkish, the user's language; the repository is in English. Times are UTC, as in the files; Türkiye is UTC+3.

**In numbers:** 47 main sessions from 2026-12-26 to 2027-01-01 with 118 subagents, one `.jsonl` file each, about 303 MB. The user sent 283 prompts in the main sessions; 29 of them begin with pasted text.

## With 10 minutes

1. Read "Where the user steered" below and open two or three of the places.
2. Run command 1 for one session, for example `363d4832` (the limit of 100 a second): it prints only what the user sent.
3. Compare with the "User ..." lines in [DECISIONS.md](../DECISIONS.md), which the AI wrote. The records are the evidence for them.

## The files

- `<start>_<session id>.jsonl`: a main session, in which the user talks to Claude.
- `<start>_<session id>_subagent_agent-<id>.jsonl`: a subagent started by that session.

`<start>` is the first time in the file, in UTC. A subagent can carry an earlier start than its real one, because its file may begin with copies of older prompts of the user. Every line is a JSON object. Nothing was shortened or rewritten.

**Masked** (rule: [CLAUDE.md](../CLAUDE.md), "ai-sessions/"):

| Placeholder | Stands for |
|---|---|
| `[USER]` | The user name of the computer, mostly in paths |
| `[NAME]` | A person's name, also the maintainers of npm packages next to their addresses |
| `[EMAIL]` | An email address |
| `[ORG_ID]`, `[ACCOUNT_ID]` | The ids of the Claude organization and account, also shortened or as a hash |
| `[PROJECT]` | The folder of another project on the same computer |
| `[TEMP_ID]` | The id in the path of the temporary folder of macOS |
| `[API_KEY]` | Text in the form of an API key that is not in the code of this repository. The real key was searched for and is in no record |

Two screenshots with account data, and an overview in the last session that showed one of them, were replaced by a masked picture. Keys, card numbers and addresses that are still readable are test data, as far as a search of the files could tell.

## How the files belong together

- **`/clear` ends a session and starts a new one**, with a new id, a new file and an empty context. The line of type `derived-from` near the top names the session before (`"via": "clear"`).
- **How the work goes on:** the new session knows nothing of the old one. It gets a starting prompt, usually written by the session before and pasted by the user, and reads the ticket file (`## State` while a ticket is open, `## Handoff` when it is done), `CLAUDE.md` and `DECISIONS.md`. So a long, well-formed first prompt is mostly the AI's text, sent by the user, sometimes with answers added. An "approved" in it repeats an approval; the approval itself is in the session before.
- **An automatic summary** (compaction) happens when the context is full. The file stays the same: a line `"subtype": "compact_boundary"`, then a `user` line with `"isCompactSummary": true`, written by Claude. 17 times in the main sessions.
- **Subagents** begin with an empty context and the prompt of the main session. Claude Code also gives most of them copies of what the user had typed, marked as background (in 104 of the 118 files). They do not see the answers of the main session. Their report comes back as a message, and the main session tells the user what it makes of it.

## Who said it

Many lines of type `user` were not written by the user. The field `origin` tells:

| Line | Who |
|---|---|
| `type: user`, `origin.kind: human`, `promptSource: typed` | The user typed or pasted it |
| The same with `promptSource: suggestion_accepted` | A short answer that Claude Code suggested and the user accepted: 34 of the 283, for example "I approve, commit it". Weaker evidence than a typed answer |
| `type: attachment`, `attachment.type: queued_command`, `origin.kind: human` | The user typed it while Claude was working (3 times) |
| `toolUseResult.answers` | The user chose an answer to a question of Claude (4 times) |
| `origin.kind: peer` | The report of a subagent |
| `origin.kind: coordinator`, in subagent files | A later message of the main session to its subagent |
| `origin.kind: task-notification` | Claude Code: a background run or a subagent has ended |
| `toolUseResult` is there | The output of a tool: a command, a file, a test run |
| `isMeta: true`, or text that begins with `<local-command` or `<command-name>` | Claude Code: reminders, skills, commands such as `/clear` |
| `type: assistant` | Claude: `text` is what the user sees, `tool_use` a call, `thinking` its thoughts |

`isSidechain: true` marks the lines of a subagent. The other types (`mode`, `api-request`, `attachment`, ...) are bookkeeping.

## Commands

From the root of the repository, with python3 only.

```sh
# 1. What the user sent: file, line, time, text. Give one file, or ai-sessions/*.jsonl for all
cat > /tmp/typed.py <<'PY'
import json, os, sys
for name in sys.argv[1:]:
    short = os.path.basename(name)[:28]
    for n, line in enumerate(open(name), 1):
        d = json.loads(line)
        m = d if d["type"] == "user" else d.get("attachment") or {}
        if (m.get("origin") or {}).get("kind") != "human": continue
        text = m["message"]["content"] if "message" in m else m["prompt"]
        if not isinstance(text, str): text = " ".join(b.get("text", "[image]") for b in text)
        print(f"\n{short} line {n} {d['timestamp'][:16]} {d.get('promptSource', 'queued')}\n{text}")
PY
python3 /tmp/typed.py ai-sessions/*_0fc5b536*.jsonl

# 2. The text of the assistant in one session
python3 -c '
import json, sys
for n, line in enumerate(open(sys.argv[1]), 1):
    d = json.loads(line)
    if d["type"] == "assistant":
        for b in d["message"]["content"]:
            if b["type"] == "text": print(f"\n--- line {n}\n" + b["text"])' ai-sessions/2026-12-26T14-57-14_0fc5b536*.jsonl

# 3. The prompt of every subagent, 300 characters of each
python3 -c '
import json, sys
for name in sys.argv[1:]:
    for line in open(name):
        d = json.loads(line)
        if d["type"] == "user" and not d.get("isMeta") and "toolUseResult" not in d:
            print("\n" + name + "\n" + str(d["message"]["content"])[:300]); break' ai-sessions/*_subagent_*.jsonl
```

## All main sessions

"Sub" is the number of subagents. Where a ticket has several sessions, each continues the one above.

| Start (UTC) | Id | Topic | What came out | Sub | What they did |
|---|---|---|---|---|---|
| 12-26 10:22 | `d0a29850` | Setup | The skills in the repository | 1 | Status line of the terminal |
| 12-26 10:26 | `cfd37175` | The case, question by question | First decisions, glossary, tickets, way of working | 0 | |
| 12-26 13:59 | `ad267202` | A question about Claude Code | Nothing for the project | 0 | |
| 12-26 14:00 | `b7af2042` | Credit for the API | Nothing for the project | 0 | |
| 12-26 14:55 | `1bf7530e` | Saving the records | First masked copies | 0 | |
| 12-26 14:57 | `0fc5b536` | Ticket 01 | The skeleton; tests before code become a rule with a hook | 1 | Code and tests |
| 12-26 16:20 | `197b4e1b` | Saving, private repository | A limit for the size of commits | 0 | |
| 12-26 16:25 | `a113aa3b` | Ticket 02 | The segment rule, mutation tests, everything in English | 2 | Code and tests |
| 12-26 21:14 | `17b3f253` | Ticket 21 | The database role; why there are so many commits | 1 | Code and tests |
| 12-26 22:34 | `b3767b7c` | Ticket 03 | From brief to segment; a branch per ticket | 4 | Code and tests, two blind checks, research on commits |
| 12-27 18:39 | `d3f3df4a` | None | Opened and cleared, no prompt | 0 | |
| 12-27 18:39 | `7842d3d8` | None | Opened and cleared, no prompt | 0 | |
| 12-27 18:40 | `b19ef022` | Saving the records | Masked copies, pushed | 0 | |
| 12-27 18:44 | `1540d647` | Ticket 03, closing | The plan until the delivery; a repeated brief stays one campaign | 10 | Fixes, 4 trials of the rule on comments, 3 looks for failure paths, 2 sets of briefs |
| 12-27 21:26 | `d0777569` | Ticket 05 | Texts and the approval | 6 | Tests, code, look from outside, blind check, 2 sets of texts |
| 12-28 06:00 | `00ad4367` | Ticket 05 closed, 09 | The mock provider; the table of what was tried and its hook | 3 | Look from outside, tests and code, blind check |
| 12-28 07:56 | `4ddf2d7b` | Ticket 09 | Holes of the provider closed | 4 | Fixes, 3 measurements of the test time |
| 12-28 13:24 | `af3b066c` | Way of working | Tests twice as fast | 0 | |
| 12-28 14:15 | `361a45e8` | Ticket 23 | Warnings for number words | 2 | Look from outside, tests and code |
| 12-28 14:59 | `363d4832` | Ticket 10 | Sending within the limit, also after a stall of the network | 9 | 2 pairs of tests and code, look from outside, blind check, the browser, 2 analyses |
| 12-28 22:01 | `5de49229` | Way of working | `CLAUDE.md` about half as long | 0 | |
| 12-28 22:09 | `23bebead` | Ticket 12 | Retries, stopping, the chaos test | 11 | Tests and code apart, look from outside, blind check, chaos test, the browser |
| 12-29 06:30 | `ce87da8b` | Ticket 04 | Questions; keys and cards masked; a wider mock | 14 | Tests and code apart, look from outside, blind check, 2 sets of briefs, the browser |
| 12-29 09:33 | `10dda84a` | Ticket 07 | Live texts, editing, preview | 6 | Tests and code apart, look from outside, blind check |
| 12-29 11:34 | `4d0ab81b` | Tickets 13, 19 | The live page, the browser test | 0 | |
| 12-29 13:24 | `7e518b1c` | Ticket 06 | The Claude client, at most 5 preparations at once | 8 | Tests and code apart, look from outside |
| 12-29 14:59 | `d725f304` | Ticket 06 | Interrupted at once | 0 | |
| 12-29 14:59 | `0e5326d8` | State of the tickets | An overview | 0 | |
| 12-29 15:01 | `1211bea2` | Ticket 06 | The last behaviors before the review | 0 | |
| 12-29 15:35 | `04ced437` | Ticket 06 | The review | 2 | Blind checks |
| 12-29 16:04 | `ec4f1d36` | Ticket 06 | Four answers of the user built | 2 | Tests, code |
| 12-29 17:16 | `415515c0` | Ticket 06 | The eval, with the mock | 0 | |
| 12-29 17:41 | `a9c22cc0` | Ticket 06 | The first paid run | 0 | |
| 12-29 18:38 | `08f26675` | Ticket 06 | The second paid run; safe and unsafe errors; closed | 1 | The browser with the real Claude |
| 12-29 19:00 | `79313cfb` | Ticket 20 | A better mock, 20 unseen briefs | 1 | Wrote the briefs |
| 12-29 19:46 | `61c6d131` | Ticket 20 | Paid runs with Sonnet and Haiku | 0 | |
| 12-29 20:57 | `56eaca38` | Ticket 24 | The two cases of an uncertain message; the design | 1 | Look from outside |
| 12-29 22:04 | `7e968bec` | Ticket 24 | Trials of the approved changes of tests | 0 | |
| 12-29 22:20 | `9b595411` | Ticket 24 | The provider can cancel; the steady clock | 4 | Tests and code apart |
| 12-29 23:15 | `dd11a6d1` | Ticket 24 | The worker cancels; waits by the steady clock | 8 | Tests and code apart |
| 12-30 05:59 | `ea8e4a1f` | Ticket 24 | Late requests count; the chaos test with clock jumps | 7 | Tests and code apart, chaos test |
| 12-30 10:02 | `07e2121c` | Ticket 24 | Two more holes in the limit closed; merged | 2 | Tests, code |
| 12-31 19:57 | `c56946e6` | Ticket 20 | The delivery checked; why Sonnet and not Haiku | 1 | Installed from the README alone |
| 12-31 22:41 | `ed084e94` | Tickets 20, 25, reports | One design; checks of the delivery; these guides | 7 | 4 reports, a page of the delivery report, pgAdmin with queries, the guides |
| 01-01 00:17 | `72ea1a31` | Saving the records | All records copied and masked, a shorter README, the push and the check of a clean clone | 0 | |
| 01-01 10:35 | `2a4f7b1e` | Last check before the delivery, ticket 26 | A clean clone from GitHub tried; the column "Toplam" of the people is now "Farklı kişi"; a test of the approval that failed by chance is fixed; merged and pushed | 0 | |
| 01-01 11:20 | `21672a8a` | Saving the records | The session of ticket 26 copied and masked; the numbers here and in `docs/commits.md` counted again; pushed | 0 | |

## Where the user steered

Id and line of the file, then what happened. To read a place, run command 1 for the file and look for the line; the proposal of the AI stands just before it.

| Place | What the user did |
|---|---|
| `cfd37175` line 159, 12-26 13:03 | Rejected that Claude takes the likely reading of "added to the cart but did not buy": it must not read minds and has to ask. Also rejected a flat list of conditions |
| `0fc5b536` line 308, 12-26 15:50 | The AI had called two tests changed to fit the code "harmless". The user called it manipulating the test and asked for tests first, with a hook if needed |
| `a113aa3b` line 461, 12-26 18:22 | Reading the tests, asked what happens to a cart condition without a time. "Ever" and "never" were missing in the design |
| `17b3f253` line 216, 12-26 21:22 | Objected to more than 230 commits and asked for the cause |
| `1540d647` line 392, 12-27 19:17 | Asked whether the same brief sent twice at once is an open race; it was a way to a second message. Found a comment in `loop.go` that must not stand in for reading the code |
| `1540d647` line 1036, 12-27 20:36 | Did not accept limits the AI wanted to leave untested, and named the pattern: tests came only after the user asked |
| `00ad4367` line 776, 12-28 07:38 | Told the AI that it plays real holes down with labels such as "known limit", and asked for the cause |
| `4ddf2d7b` line 639, 12-28 10:06 | Asked why two providers at once and a slow commit, with 101 in a second, were presented as not covered |
| `363d4832` line 1722, 12-28 20:11 | After 115 requests in a second behind a stalled network: the limit cannot be left to the provider. Chose the prototype |
| `ce87da8b` line 2374, 12-29 08:17 | Did not let keys and card numbers wait for a later ticket; asked for every changed expectation as "was, becomes, why" |
| `10dda84a` line 1345, 12-29 10:51 | Found 268 MB for one reader unreasonable where 4,000 characters can be stored, and had the production limited |
| `56eaca38` line 358, 12-29 21:55 | Took apart two cases the AI had described as one, and set the rule for each: the page has to show the truth |
| `2a4f7b1e` line 276, 01-01 10:42 | Said that the total of the people is not right. The number was, its heading was not: it counts different people, not messages |
| `2a4f7b1e` line 546, 01-01 11:03 | The AI had advised twice to leave a test that fails by chance until after the delivery. The user wanted no false alarm and had it fixed at once, in a clone, with all tests run |

## How to judge them

- Look at the moments after a presentation: does the user ask, reject or only approve? Many answers are one word ("uygun"). The approvals of a whole scope at once are the weakest evidence.
- Compare what a subagent reports with what the main session ran itself afterwards.

## What is missing

- **The last copy.** The session that copied `21672a8a`, counted the numbers here again and committed both is not in this folder: it was still open. Claude did that work at the request of the user; it changed no code and no test.
- **Long outputs of tools.** Claude Code keeps them in separate text files; the record has their beginning and the path. Those files are not copied.
- **The settings of a subagent** (its type and title) stand in the call of the main session, not in its own file.
- **"Blind" is relative.** A blind check was told not to look at code or tests, and worked in a copy. It could still see the prompts of the user that Claude Code passes on.
