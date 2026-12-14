# Security

## Reporting a problem

Mail **security@llocal.app**, not a public issue. Say what you found, how to reproduce it, and
what it reaches: another person's records, a field hidden from a role, a secret, the server
itself. A problem in llocal's kit or in llocal's hosting goes to the same address.

Fixes go into the latest version only.

## What the CRM holds to

These are what a report most usefully tries to break. Each is in the code, and most have a
test that fails when it no longer holds ([AGENTS.md](AGENTS.md), [docs/PARITY.md](docs/PARITY.md)).

- **One way to read records.** Only the engine's query builder names a record table, and it
  always adds what the reader may see: the object's access, the record's owner and team, and
  the fields hidden from the reader's roles. A test reads the Go source and fails on a query
  that names a record table anywhere else. A hidden field stays hidden in lists, search,
  reports, dashboards, exports, the live stream and agents' tools, and in what is worked out
  from it.
- **No sign-in of its own.** Who is asking, and which of the CRM's roles they hold, is signed
  into each request by the host (llocal, or the kit's `llocal-serve` when run by yourself) and
  checked against the host's keys. The CRM keeps no passwords.
- **Open pages.** Only these answer someone signed out: `/forms`, `/help`, `/book`,
  `/unsubscribe`, `/slack`, `/quotes` and `/skills` (`llocal.json`). A link a customer is sent
  is signed, and opens only what it was sent for.
- **Secrets.** Tokens, client secrets and the addresses flows call are sealed with
  `CRM_SEAL_KEY` before they are stored, each for its own place, and never logged or given in
  an answer, to a screen or to an agent. The key comes from the environment, or from the file
  `CRM_SEAL_KEY_FILE` names, which the CRM makes at its first start and refuses if others can
  read it; never from the data folder, so a backup or an export of the data holds only what
  was sealed. An export carries no secret at all.
- **Addresses a person supplies.** A request the CRM makes to one (a flow's call, a pull from
  another system) goes only to a public address, checked as each connection is made, after the
  name resolves and after each redirect. The CRM checks this itself, since one run by yourself
  has no firewall of llocal's in front of it.
- **Files people send are hostile.** A bundle or spreadsheet is read with limits on its size,
  its entries and its lines, a workbook that carries what the CRM does not read safely is
  refused, and an attachment is kept up to 25 MB.
