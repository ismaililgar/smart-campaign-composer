# 21: Database role, seed switch and audit

**What to build:** The app runs with only the database rights it needs, fake people are added only where they are asked for, and one command checks every third-party part for known vulnerabilities. Comes before 03 and 09.

**Blocked by:** 02 (Segment rule)

**Status:** ready-for-agent

- [ ] The connection that serves requests uses a role that is not a superuser and cannot change the schema; a test shows that it is refused
- [ ] Migrations still run on startup with a single `docker compose up`, without `.env`. What an existing `pgdata` volume needs is tried and written in the README
- [ ] Migrations alone add no people. The seed runs only when a setting asks for it; `compose.yaml` turns it on, so the app still starts with 5,000 people
- [ ] Without the setting, an empty people table stays empty and the app works
- [ ] JIT is off for the app's connections; the heavy rule in `DECISIONS.md`, "Scale of the recipient count", is measured again and the result is written there
- [ ] `make audit` checks the Go packages, the npm packages and every base image, needing only Docker on the host. It is separate from `make test`, because it needs the network and its result changes over time
- [ ] `make audit` fails on a finding that is not on a list of accepted findings in the repository; every entry on the list has a reason. The command is shown to fail when an entry is removed
- [ ] The findings in the `alpine` and `postgres` images are assessed one by one: fixed by a newer or smaller image, or accepted with a reason
- [ ] `README.md`, `CLAUDE.md` and `DECISIONS.md` describe the new behavior, and the limitations that are gone are removed

**Out of scope:** login, backups, CI.
