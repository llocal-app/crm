# llocal CRM

[![Run on llocal](https://llocal.app/run.svg)](https://llocal.app/run/crm)

**The modern open-source alternative to Salesforce, HubSpot and Zendesk.**

Sales, support and booking in one app: forecasts, quotes, response-time promises and a help center. One Go server, one SQLite file. It moves you in from all three, checked to the cent. MIT, no seats.

![Home: the overdue call first, the day's tasks, meeting and cases, the open pipeline by stage, and what was won this quarter](docs/home.png)

- **Sales and support in one app.** Leads, accounts, deals with a forecast and quotes, a support desk with promised response times, a help center, booking pages and web forms.
- **One Go server and one SQLite file.** Attachments sit in a folder beside it. No database server, no queue, nothing else to keep running.
- **Move in, and leave.** Pull your data from Salesforce, HubSpot or Zendesk through their own APIs. Export writes the same format back out, and an export loads back in, checked.
- **No seats, no tiers.** Every feature is in the box, for everyone, under the MIT license.
- **Your agent can do everything the screens do.** An MCP server at `/_mcp`, and skills that set the CRM up for you.
- **Flows, reports and dashboards** that you change without code.

It is young: v0.9.0 is the first tag, and 1.0.0 will be the first stable release. [docs/PARITY.md](docs/PARITY.md) says, line by line, what it does against Salesforce, HubSpot and Zendesk, what it leaves out on purpose and what is not there yet.

<p>
<img src="docs/desk.png" width="49%" alt="The support desk: cases in bands, with the time left on each promise">
<img src="docs/dashboard.png" width="49%" alt="The sales dashboard: won this quarter, pipeline closing, forecast by month">
</p>

## Try it

**On llocal**, press Run. llocal signs people in, gives them the CRM's roles (Admin, Manager, Sales, Support, Viewer) and runs its schedule.

**By yourself**, with Go and Node 22.22.3 or 24.15 and later, in this folder:

```bash
export CRM_SEAL_KEY_FILE="$HOME/.config/llocal-crm/seal-key"   # the same file every start
go run llocal.app/kit/cmd/llocal-serve build                  # once, and after each update
go run llocal.app/kit/cmd/llocal-serve -build=false
```

The first builds the CRM, which takes minutes. The second runs it and prints a link that signs in a browser on this machine. You hold every role. `llocal-serve passwd` sets a password for reaching it from elsewhere, behind a proxy that does HTTPS; the kit's [`llocal-serve`](https://github.com/llocal-app/kit) folder has a `Dockerfile` and `compose.yaml`.

The CRM's seal key seals the tokens and secrets it keeps and signs the links customers are sent. At its first start the CRM makes it in the file `CRM_SEAL_KEY_FILE` names, which only you may read, and it reads it from there at every start after. Keep the file apart from the data folder, and keep a copy: with another key, every connection must be made again. Setting `CRM_SEAL_KEY` to a key of 32 characters or more works too. Without a key the CRM runs, but connecting a mailbox is refused.

A new CRM offers **Try with sample data**: a made-up kitchen equipment dealer, Alderwood Kitchen Co., with accounts, deals, cases and mail dated around today. One press takes it all out again.

## Move in

Setup's Import pulls from Salesforce, HubSpot or Zendesk with a key you make there. Each move is mapped, tried without keeping anything, moved, and checked against what the source said it had: counts, money totals and the open pipeline, stage by stage. Undo takes a move back within 14 days. A CSV, an Excel workbook or Salesforce's Data Export comes in the same way.

Proven on real accounts: Salesforce (a Developer Edition org), HubSpot (a free account) and Zendesk (a trial account). Read [docs/MOVING.md](docs/MOVING.md) for what each edition allows.

## Bring your agent

Setup's **Bring your agent** gives one line to paste into any AI agent, and a checklist that ticks itself as it works. The agent follows the [skills](skills/README.md) to connect Google Workspace, Microsoft 365, Slack, Teams and Zoom, and to move in from Salesforce, HubSpot, Zendesk or a spreadsheet. It stops for you at sign-ins and consent screens, and never reads a secret.

In Claude Code the skills are a plugin:

```bash
claude plugin marketplace add llocal-app/crm
claude plugin install llocal-crm@llocal-crm
```

Google, Slack and Zoom have run on real accounts. Microsoft 365 is built and has not yet run in a real tenant.

## Docs

- [docs/PARITY.md](docs/PARITY.md): what it does against Salesforce, HubSpot and Zendesk, and what is missing
- [docs/MOVING.md](docs/MOVING.md) and [docs/IMPORT.md](docs/IMPORT.md): moving in, and the bundle format
- [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md): webhooks, addresses in and the API
- [docs/integrations/](docs/integrations): Google, Microsoft, Slack and Zoom
- [docs/SCHEMA.md](docs/SCHEMA.md), [base/formula/FORMULAS.md](base/formula/FORMULAS.md), [docs/DESIGN-CRM.md](docs/DESIGN-CRM.md), [docs/LANGUAGES.md](docs/LANGUAGES.md): the data, the formula language, the screens, the words
- [AGENTS.md](AGENTS.md): how the code is laid out and built. [CONTRIBUTING.md](CONTRIBUTING.md). [SECURITY.md](SECURITY.md)

## License

MIT: [LICENSE](LICENSE). The code that came from [llocal's kit](https://github.com/llocal-app/kit) is MIT as well ([LLOCAL-KIT-LICENSE](LLOCAL-KIT-LICENSE)). The emoji's names and words, and
the flags drawn where a device has none (Twemoji, CC BY 4.0), are others': [whose](base/web/emoji/LICENSES.txt).
