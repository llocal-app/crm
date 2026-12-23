# Skills for llocal CRM

A plugin of skills (the open `SKILL.md` format) with which a company's own AI agent sets up
llocal CRM in the company's own browser: connecting mail, calendars, chat and meetings, moving in
from another system, filling in company data, and working a rep's leads as a prospecting agent.

## Install

- **Claude Code**, in a shell:

  ```bash
  claude plugin marketplace add llocal-app/crm
  claude plugin install llocal-crm@llocal-crm
  ```

  This folder is the plugin. Its skills then run as `/llocal-crm:<skill>`, and Claude picks one
  up by itself from what the person asks.
- **Another agent**: give it this folder, or the CRM's own address, `<crm>/skills`. Every CRM
  serves the skills of its own version there, open to anyone, as plain text:
  `/skills/crm-skills.zip` is all of them and `/skills/<name>.zip` one. An agent with the CRM's
  tools can call `read_skill`.
- **From the CRM**: Setup's Bring your agent, each card under Connections and Import, and each
  rep's Prospecting page give a line to paste into any agent.

Start with `crm-agent-setup`: its rules hold for every other skill.

## The skills

| Skill | Use it to |
|---|---|
| `crm-agent-setup` | Learn what the agent can do, the rules every skill keeps, and Setup's checklist |
| `crm-install` | Go from nothing to an open CRM, on llocal or run by yourself |
| `crm-connect-google` | Connect Gmail and Google Calendar |
| `crm-connect-microsoft` | Connect Outlook mail and calendar, and Teams channels |
| `crm-connect-mailbox` | Connect any other mailbox with its address and a password |
| `crm-connect-slack` | Connect Slack |
| `crm-connect-zoom` | Connect Zoom |
| `crm-migrate-salesforce` | Move everything from Salesforce, by its API or its Data Export |
| `crm-migrate-hubspot` | Move everything from HubSpot |
| `crm-migrate-zendesk` | Move a support desk from Zendesk |
| `crm-rebuild-automations` | After a move, rebuild its workflows, sequences, templates, forms, reports and dashboards, switched off |
| `crm-import-spreadsheet` | Import a CSV or Excel file, or a bundle |
| `crm-enrich-companies` | Fill the empty company fields of accounts and leads from public pages |
| `crm-prospecting` | Work a rep's leads and leave a short email each as a draft for the rep to send |
| `crm-connect-anything` | Connect any other system both ways (Zapier, Make, n8n, your own code) |

## How they behave

- Each says the CRM version it was written for, and the agent checks it at `<crm>/skills`.
- Where a key or secret moves, the agent opens the vendor's page that holds it and the CRM page
  it goes into side by side: the person only copies and pastes, and the agent never reads it.
- Each ends by giving the page where its work is seen, and opening it.

The runs that prove each skill, and how a run is judged, are in the CRM's repository at
[`evals/skills/`](https://github.com/llocal-app/crm/tree/main/evals/skills).
