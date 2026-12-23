---
name: crm-install
description: Take a company or a person from nothing to an open llocal CRM: installed on llocal through llocal's tools or from llocal.app/run/crm (for a team), or run on the person's own computer with llocal-serve, its commands given to the person to run. Use when asked to install, set up from scratch, deploy, host or run llocal CRM, or when there is no CRM yet to connect anything to.
license: MIT
metadata:
  crm-version: "0.11.0"
  checked: "2026-12-09"
---

# From nothing to an open CRM

Written for llocal CRM 0.11.0. Follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`, or
`../crm-agent-setup/SKILL.md` beside this file) for its rules; here there is no `<crm>` yet, so
its version check comes at the end.

## Which road

- **A team, or anyone who wants it reachable from anywhere**: on llocal. Sign-in, people, roles,
  backups and the secret key are llocal's.
- **One person, on their own computer or server**: run it yourself. `llocal-serve` is llocal's
  sign-in at its smallest: one person, one password. It has no team: a team uses llocal.

Ask which, if they haven't said.

## On llocal

1. With llocal's tools connected (this plugin's `llocal` server): `list_ready_made` names the CRM
   by its slug, `crm`, and `install_app` installs it in the person's space or company (ask which,
   if `whoami` lists more than one). Without them: open `https://llocal.app/run/crm` and press
   **Install**. If llocal doesn't list the CRM, say so, and offer the other road.
2. Signed out, llocal asks them to sign in first: a stop (theirs). A first sign-in also asks them
   to agree to llocal's terms: a stop.
3. llocal builds it (a few minutes the first time; `deployment_status` says when) and opens it at
   its own address, like `https://crm.acme.llocal.app`: that is `<crm>`. llocal makes the CRM's
   secret key itself, so Connections and Import can keep keys from the start.
4. It opens as a preview only its owners see. Going live, so that invitations go out, is a monthly
   plan with a price: a stop, and the person's choice, on the CRM's page at llocal. Nothing else
   waits on it: connecting and moving work in the preview.

Check: `<crm>/skills` answers, and the person sees the CRM's Home.

## Running it yourself

This road runs on the person's own computer, so the person runs its commands: give them these, in
order, and wait for each to finish. It needs git, Go 1.25 or later, and Node 22.22.3 or 24.15 or
later.

```bash
git clone https://github.com/llocal-app/crm && cd crm
mkdir -p ~/.config/llocal-crm
go run llocal.app/kit/cmd/llocal-serve build
CRM_SEAL_KEY_FILE="$HOME/.config/llocal-crm/seal-key" go run llocal.app/kit/cmd/llocal-serve -build=false
```

`CRM_SEAL_KEY_FILE` names the file the CRM keeps its seal key in, which seals every token and
secret it keeps. The CRM makes the key there at its first start, readable only by the person,
and reads it at every start after: nobody makes, opens or moves it. It must start with the same
file every time: with another key, everything sealed must be connected again. Tell the person
where the file is, to keep a copy.

`build` takes minutes, and is run again after each update (`git pull`). The last line starts the
CRM, now and every time after, and says "The app is at" an address
(`http://localhost:8370` unless set): that is `<crm>`. It also prints a one-time sign-in link for
their browser: a secret, theirs to open, never pasted to you. `llocal-serve link`, run in the
`crm` folder, prints another.

**On a server**, rather than their own computer: it needs a password (`llocal-serve passwd`, which
the person types: theirs) and a proxy that does HTTPS in front of it. llocal's kit README, "Run it
yourself", at `https://github.com/llocal-app/kit`, has the proxy's lines.

**The CRM's own tools**, optional (its screens do everything): the person runs
`go run llocal.app/kit/cmd/llocal-serve token crm-agent` in the `crm` folder and adds the line it
prints to their agent. It shows a secret, so it is theirs to paste, not yours to read.

Check: `<crm>/skills` answers, and the browser shows the CRM's Home.

## Then

Read `<crm>/skills`: its first line names the CRM's version, which should be 0.11.0 for these
skills (`crm-agent-setup` says what to do if not). Then go on with `crm-agent-setup`'s checklist:
Setup's Bring your agent, at `<crm>/setup/agent`.

## End with its page

Give the person the CRM's own address, `<crm>`, as a link, and open it in the browser you drive,
if you drive one: its Home, where they start, with Setup's Bring your agent one press away.

## Known failures

- **"Nothing can be connected until this CRM has its key"** on Connections, or "This CRM can't
  keep secrets yet" on Import: the CRM started without its key. On llocal, tell the person
  (llocal sets it); run yourself, the person stops it and starts it again as above, with `CRM_SEAL_KEY_FILE`.
- **The build fails**: the log says why, most often a Node or Go too old. Say which, and what to
  install; installing is the person's yes.
- **`llocal-serve` stops, saying the app answers on another address**: something else opened the
  CRM's port to the network. Tell the person; don't change their firewall without a yes.

## Undo

- On llocal: delete the app from Your apps at llocal (the person's press: it deletes its data).
- Run yourself: the person stops `llocal-serve`; the data is in llocal-serve's folder for this app
  (`llocal-serve/crm` in their config folder). Deleting it, and `~/.config/llocal-crm`, is the
  person's yes.
