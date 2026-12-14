# Zapier, Make and n8n, as last checked

Written 2026-12-10 from each product's own documents, not yet run against a real account
(`evals/skills/README.md` in the CRM's repository says how a run is judged). Names on their
screens change: look for the words below, and stop at any price or plan.

## Zapier

- **The CRM calls a Zap** (out): Create, Zaps; Trigger: "Webhooks by Zapier", event "Catch
  Hook"; Continue; Test trigger shows "Your webhook URL" with Copy. That address goes into the
  CRM's call address. Webhooks by Zapier needs a paid Zapier plan: say so first.
- **A Zap posts to the CRM** (in): an Action, "Webhooks by Zapier", event "POST"; URL: the
  address in from the CRM, pasted; Payload Type: json; Data: the fields, named as the mapping's
  paths. Test step: the CRM answers `{"outcome": "made", "id": …}`.
- **A Zap uses the API**: "Webhooks by Zapier", event "Custom Request"; Headers:
  `Authorization` = `Bearer ` and the key, pasted.

## Make

- **Out**: a scenario's first module, Webhooks, "Custom webhook"; Add, name it, Save; Copy
  address to clipboard. Run once, then make a change in the CRM to give Make its data structure.
- **In**: module HTTP, "Make a request"; URL the address in; Method POST; Body type Raw,
  Content type JSON (application/json); Request content: the JSON.
- **API**: HTTP, "Make a request", with a header `Authorization`, `Bearer ` and the key.

## n8n

- **Out**: a Webhook node, HTTP Method POST; its Production URL (Copy) once the workflow is
  active; the Test URL only while "Listen for test event" runs.
- **In**: an HTTP Request node, Method POST, URL the address in, Send Body on, Body Content
  Type JSON.
- **API**: HTTP Request with Authentication "Generic Credential Type", "Header Auth": Name
  `Authorization`, Value `Bearer ` and the key, pasted into n8n's credential, which keeps it.

## Checking a call's signature there

Zapier, Make and n8n don't check signatures by themselves. A Code step can (Python or
JavaScript, `<crm>/skills/integrations.md`, "Checking the signature"), with the secret kept in
that system's own store of secrets, never in the step's text.
