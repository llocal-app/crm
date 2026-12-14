# llocal-serve, as the CRM uses it

Read from llocal's kit v0.5.0 (`cmd/llocal-serve`, and the README's "Run it yourself" at
`https://github.com/llocal-app/kit`) on 2026-12-09. The CRM's `go.mod` names the kit version it
runs on. Where a newer kit's README differs, tell the person: it doesn't change the skill.

- Run in the CRM's folder: `go run llocal.app/kit/cmd/llocal-serve [-addr localhost:8370]`. It
  runs `llocal.json`'s install and build, starts the CRM, and stands in front of it.
- Its own config and the CRM's data live in one folder: `llocal-serve/<the folder's name>` in
  the user's config folder (`~/Library/Application Support` on a Mac, `~/.config` on Linux), or
  `-dir`, with the config in `config/` and the data in `app/data/`.
- With no password it answers this machine only and signs a browser in by a one-time link,
  printed at the first start and by `llocal-serve link`, good once within 15 minutes.
- `llocal-serve passwd` sets a password; from any other machine the password is taken only over
  HTTPS, through a proxy named with `llocal-serve set proxy <its address>` and the public address
  set with `llocal-serve set url <address>`.
- `llocal-serve token [name]` makes a token for the app's tools at `/_mcp`, shown once, and prints
  the line that adds it to Claude Code; `llocal-serve forget <name>` removes it.
- It calls `llocal.json`'s schedules (the CRM's `/_tick` every 15 minutes), opens its public paths
  to anyone (`/help`, `/forms`, `/book`, `/skills` and the rest), and tells the CRM that this one
  person, who holds every role, is everyone who may open it.
- The app's secrets come from the environment it runs in. The CRM's one is its seal key: with
  `CRM_SEAL_KEY_FILE` set to a file's path, the CRM makes the key in that file at its first start
  and reads it at every start after.
