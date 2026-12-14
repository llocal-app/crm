---
name: crm-install
description: Take a company or a person from nothing to an open llocal CRM: on llocal in one press from llocal.app/run/crm (for a team), or run by yourself for one person with llocal-serve, its secret key made and its browser signed in without anyone reading either. Use when asked to install, set up from scratch, deploy, host or run llocal CRM, or when there is no CRM yet to connect anything to.
license: MIT
metadata:
  crm-version: "0.9.4"
  checked: "2026-12-09"
---

# From nothing to an open CRM

Written for llocal CRM 0.9.4. Follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`, or
`../crm-agent-setup/SKILL.md` beside this file) for its rules; here there is no `<crm>` yet, so
its version check comes at the end.

## Which road

- **A team, or anyone who wants it reachable from anywhere**: on llocal. Sign-in, people, roles,
  backups and the secret key are llocal's.
- **One person, on their own computer or server**: run it yourself. `llocal-serve` is llocal's
  sign-in at its smallest: one person, one password. It has no team: a team uses llocal.

Ask which, if they haven't said.

## On llocal

1. Open `https://llocal.app/run/crm`. If it says there is no such app, llocal doesn't list the
   CRM yet: say so, and offer the other road.
2. Press **Install**. Signed out, llocal asks them to sign in first: a stop (theirs). A first
   sign-in also asks them to agree to llocal's terms: a stop. If they have more than one space
   or company at llocal, ask which it goes in.
3. llocal builds it (about a minute the first time) and opens it at its own address, like
   `https://crm.acme.llocal.app`: that is `<crm>`. llocal makes the CRM's secret key itself, so
   Connections and Import can keep keys from the start.
4. It opens as a preview only its owners see. Going live, so that invitations go out, is a monthly
   plan with a price: a stop, and the person's choice, on the CRM's page at llocal. Nothing else
   waits on it: connecting and moving work in the preview.

Check: `<crm>/skills` answers, and the person sees the CRM's Home.

## Running it yourself

Needs git, Go 1.25 or later, and Node 22.22.3 or 24.15 or later. In a shell, with the person's
yes to install into a folder of theirs:

```bash
git clone https://github.com/llocal-app/crm && cd crm
mkdir -p ~/.config/llocal-crm
```

Start it, its output into a file:

```bash
CRM_SEAL_KEY_FILE="$HOME/.config/llocal-crm/seal-key" go run llocal.app/kit/cmd/llocal-serve > ~/.config/llocal-crm/serve.log 2>&1 &
```

`CRM_SEAL_KEY_FILE` names the file the CRM keeps its seal key in, which seals every token and
secret it keeps. The CRM makes the key there at its first start, readable only by the person,
and reads it at every start after: you never make, open or move it. Start it with the same file
every time: with another key, everything sealed must be connected again. Tell the person where
the file is, to keep a copy.

Its first start builds the CRM, which takes minutes. The log also holds a one-time sign-in link,
a secret: read the log only as `grep -v '_llocal/login' ~/.config/llocal-crm/serve.log`, until it
says "The app is at" an address. That address (`http://localhost:8370` unless set) is `<crm>`.

Sign the person's browser in without anyone reading the link: in the `crm` folder,

```bash
go run llocal.app/kit/cmd/llocal-serve link | head -n 1 | xargs open      # xdg-open on Linux
```

That opens the link in their default browser. If the browser you drive isn't that one, ask them
to run `go run llocal.app/kit/cmd/llocal-serve link` in the `crm` folder and open what it prints:
a sign-in link is theirs.

**On a server**, rather than their own computer: it needs a password (`llocal-serve passwd`, which
the person types: theirs) and a proxy that does HTTPS in front of it. llocal's kit README, "Run it
yourself", at `https://github.com/llocal-app/kit`, has the proxy's lines; say what you will
install before you do.

**The CRM's own tools**, optional (its screens do everything): in Claude Code,

```bash
go run llocal.app/kit/cmd/llocal-serve token crm-agent | sed -n 's/^  claude mcp add/claude mcp add/p' | sh
```

runs the one line it prints that adds the CRM's tools, with their token, without printing the
token. Claude Code needs a new conversation to see them. In any other agent, the person runs
`llocal-serve token` themselves and adds what it prints: it shows a secret.

Check: `<crm>/skills` answers, and the browser shows the CRM's Home.

## Then

Read `<crm>/skills`: its first line names the CRM's version, which should be 0.9.4 for these
skills (`crm-agent-setup` says what to do if not). Then go on with `crm-agent-setup`'s checklist:
Setup's Bring your agent, at `<crm>/setup/agent`.

## End with its page

Give the person the CRM's own address, `<crm>`, as a link, and open it in the browser you drive,
if you drive one: its Home, where they start, with Setup's Bring your agent one press away.

## Known failures

- **"Nothing can be connected until this CRM has its key"** on Connections, or "This CRM can't
  keep secrets yet" on Import: the CRM started without its key. On llocal, tell the person
  (llocal sets it); run yourself, stop it and start it again as above, with `CRM_SEAL_KEY_FILE`.
- **The build fails**: the log says why, most often a Node or Go too old. Say which, and what to
  install; installing is the person's yes.
- **`llocal-serve` stops, saying the app answers on another address**: something else opened the
  CRM's port to the network. Tell the person; don't change their firewall without a yes.

## Undo

- On llocal: delete the app from Your apps at llocal (the person's press: it deletes its data).
- Run yourself: stop `llocal-serve`; the data is in llocal-serve's folder for this app
  (`llocal-serve/crm` in their config folder). Deleting it, and `~/.config/llocal-crm`, is the
  person's yes.
