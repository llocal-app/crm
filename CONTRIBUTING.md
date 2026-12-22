# Contributing

Read [AGENTS.md](AGENTS.md) first: how the code is laid out, its three rules, and how to run
and check it. A change to a table changes [docs/SCHEMA.md](docs/SCHEMA.md) in the same commit; a screen
follows [docs/DESIGN-CRM.md](docs/DESIGN-CRM.md), which wins over any picture; words go through the
catalog as [docs/LANGUAGES.md](docs/LANGUAGES.md) says.

## Before you send it

```bash
scripts/gate.sh                                  # vet, both modules' tests, the web build and the specs: a few minutes
GATE=go scripts/gate.sh                          # or web, or e2e: one part
GATE=e2e scripts/gate.sh e2e/<the spec you touched>
```

A change to `base/` is a change to every app built on it. It passes the whole gate, and is made so
that an app which does nothing stays as it was. Code only a CRM needs goes outside `base/`.

## What every change keeps to

- **Records are read through the engine's query builder and written through the engine**, so
  access holds. A new way in (an endpoint, a tool, a job) is added to the tests that sweep
  every way in (`TestEveryWayInIsSwept` and the hostile tests), never exempted from them.
- **Everything a person can do has a tool** for their AI agent beside its route, and a tool that
  reads never writes.
- **No work outside the tick:** no timers or background loops; due work is a row in `job`,
  done in slices.
- **A table changes in a new numbered migration**, never by editing one that has run.
- **The least code that does it.** No comment where the code says it, no defensive check that
  hides a bug, no new dependency unless the CRM can't do without it.
- **Every language and place:** a sentence a person reads is one catalog message, every date,
  number and amount goes through `base/web/format.ts`, and layout uses logical
  properties. A new message has its English extracted (`I18N_WRITE=1 go test -run
  TestTheCatalog ./app`) and its Polish in the `pl.json` beside it.
- **Screens work at 390 and 1280 pixels wide,** with every waiting, empty, failed and refused state
  designed.
- **Few tests, each for what would hurt:** who may see what, a lost record, money, mail, a move, an
  update. A rule is a row in the table that holds its kind; a screen is a step in the journey that
  walks it, tagged `@both` or `@phone` only where a phone differs. Nothing in the gate is held to a clock.
- **[docs/PARITY.md](docs/PARITY.md) stays true.** A change that removes, narrows or hides anything it
  claims is a fault; a change that adds a capability adds its line, with where it is and the
  test that proves it.
- **A skill names the version it was written for,** so a change to a screen or a flow a skill
  walks changes the skill in the same commit.

Commit messages say, in a sentence, what changed for the person using the CRM.

Security problems go to [SECURITY.md](SECURITY.md), not an issue. What you contribute is
under the project's MIT licence.
