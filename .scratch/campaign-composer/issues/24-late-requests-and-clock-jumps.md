# 24: Late requests and clock jumps

**What to build:** The holes that were left under "After Wednesday" in 12 are closed: requests that arrive late, a wrong `Retry-After`, and a clock that jumps.

**Blocked by:** nothing. Critical: two subagents, matrix, planted faults and blind check (`CLAUDE.md`, "How a ticket is carried out")

**Status:** ready-for-agent

**Estimate:** given with the scope. **Actual:** -

- [ ] Every case under "After Wednesday" in `12-errors-and-retry.md` is closed with a test, or the user accepts what is left. The cases and what was tried stand there and are not repeated here
- [ ] "Sending" and "Clock jumps" in the README's known limitations say what is still true

## Comments

- **User decided (2026-12-29):** solved before the delivery. The AI had proposed to leave them as limitations. The clock jumps are one topic and are not brought to the user one by one.
