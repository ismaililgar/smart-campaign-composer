# 20: Delivery

**What to build:** Someone seeing the project for the first time installs it, tries it and learns its limits from the README alone.

**Blocked by:** every must have ticket (`DECISIONS.md`, "Scope and order until the delivery"); a ticket not done is written in the README

**Status:** ready-for-agent

**Estimate:** 2 h, 60 min of them the user; target Friday 2027-01-01 15:00, deadline 17:00. **Actual:** -

- [ ] In a clean copy, `docker compose up` and `make test` work without `.env`; their output is verified
- [ ] The README covers setup, a short architecture, the flows to try and the known limitations; it explains why the case's brief starts with a question
- [ ] `make audit` is run again and the images are looked at once more by hand; the remaining findings are written in the README's known limitations (see `DECISIONS.md`, "`npm audit` findings" and "Third-party packages and images")
- [ ] The README links to the evidence of the trial with the real Claude
- [ ] The mock is improved from the real answers of Claude in `eval/results/` (moved from 06; user, 2026-12-29). Not in the estimate above: how much of it is done is settled with the scope
- [ ] `README.md`, `DECISIONS.md`, `GLOSSARY.md`, the ADR, `CLAUDE.md` and `docs/agents/` are compared with the code; every command in them is run
- [ ] Finished tickets are `done`; those not done are stated in the README
- [ ] The skills in use really support the project; unused ones are removed
- [ ] `ai-sessions/` contains the masked raw records of all sessions; every line is valid JSON
- [ ] The repository and its history are scanned for keys, emails and personal data
