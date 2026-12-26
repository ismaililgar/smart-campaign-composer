# Domain Docs

How the engineering skills should consume and maintain this repo's domain documentation.

## Before exploring, read these

- **`GLOSSARY.md`** at the repo root
- **`DECISIONS.md`** at the repo root: the main decision log
- **`docs/adr/`**: ADRs that touch the area you're about to work in

If any of these don't exist, **proceed silently**. `/domain-modeling` (reached via `/grill-with-docs`) creates the glossary and ADRs lazily.

## Recording decisions

- Every decision goes in `DECISIONS.md`: what we chose, which alternatives we considered, why.
- Large, hard-to-reverse decisions get an ADR in `docs/adr/`. `DECISIONS.md` then holds only a short summary and a link. Never explain the same decision at length in both.
- When an ADR is replaced or deleted, update its `DECISIONS.md` entry in the same commit.

## Use the glossary's vocabulary

When your output names a domain concept (ticket title, test name, code), use the term as defined in `GLOSSARY.md`. If the concept is missing, either reconsider the word or note the gap for `/domain-modeling`.

## Flag ADR conflicts

If your output contradicts an existing ADR, say so explicitly rather than silently overriding it.

## Keep docs in sync

`GLOSSARY.md`, `DECISIONS.md`, ADRs, `docs/agents/*.md` and tickets must match the code. Update them in the same step as the change; check them all together before delivery.
