# Issue tracker: Local Markdown

Issues and specs for this repo live as markdown files in `.scratch/`. They are committed.

## Conventions

- One feature per directory: `.scratch/<feature-slug>/`
- There is no separate spec: the scope stands in each ticket, the decisions in `DECISIONS.md`
- Implementation issues are one file per ticket at `.scratch/<feature-slug>/issues/<NN>-<slug>.md`, numbered from `01`, never a single combined tickets file
- State is a `Status:` line near the top of each file: `ready-for-agent`, then `done` once every acceptance criterion is met and checked off, or an open one is named in the ticket with the reason; `merged into NN` if another ticket took over its criteria; `not planned` if the user dropped it
- Comments append to the bottom of the file under a `## Comments` heading

## When a skill says "publish to the issue tracker"

Create a new file under `.scratch/<feature-slug>/` (creating the directory if needed).

## When a skill says "fetch the relevant ticket"

Read the file at the referenced path.
