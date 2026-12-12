# Teams channels: the click path

From Microsoft's documents read on 2026-12-06 (the CRM's `docs/integrations/MICROSOFT.md`, "Teams channels", has the
pages): Office 365 Connectors, incoming webhooks among them, were retired in May 2026, and a
channel takes posts through a workflow instead. Not yet run in a real tenant by an agent.

1. In Teams (`https://teams.microsoft.com/`), the channel: More options (…), Workflows.
2. The template **Send webhook alerts to a channel**; pick the team and the channel; save it.
   No premium licence is needed.
3. Teams shows the workflow's address: `https://<env>.environment.api.powerplatform.com/…`, ending
   in `sig=…`. Anyone with the address can post to the channel: it is a secret. Copy it with its
   button.

The CRM keeps the whole address sealed and never shows it again. It posts an Adaptive Card,
version 1.4, with a link back (`Action.OpenUrl`). What Teams answers on success isn't on
Microsoft's pages: the CRM takes any 2xx as posted.
