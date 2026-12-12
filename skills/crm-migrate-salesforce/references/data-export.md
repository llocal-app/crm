# Without the API: Salesforce's Data Export

From Salesforce's help read on 2026-12-06 (the CRM's `docs/MOVING.md`, "Without the API"). The menu
names below are Salesforce's long-standing ones; not yet run by an agent on an org without the
API.

1. Setup, Quick Find "Data Export", **Export Now** (or Schedule Export). Tick **Include all data**,
   and "Include images, documents, and attachments" if files should come. **Start Export**.
   Salesforce allows it weekly on Enterprise, Performance and Unlimited, monthly on most others:
   if Export Now isn't offered, the last one was too recent, and the page says when the next may
   run.
2. Salesforce mails the admin when it is ready, which can take hours on a large org. The same
   Data Export page then lists the zip, or several for an export over about 512 MB, each with a
   download link: there is no need to open the mail. Download each. The files go 48 hours after
   the mail.
3. In the CRM: Setup's Import, **From a file**, Choose a file: set the zip by its path. Several
   zips: bring each in turn, each a move of its own. The CRM may ask which Salesforce a later
   file is from ("Which Salesforce this file is from"): the earlier move's, so its records are
   found by their ids rather than made twice (`set_import_source`, after asking).
4. Then the one road (`crm-agent-setup`'s `references/moving.md`).

What a Data Export can't do: "Pull what changed". On the day of the switch, run a new export and
bring it the same way, saying it is from the same Salesforce: records are found by their ids and
updated, not duplicated.

The CSV files are read as objects named by their files (`Account.csv`), custom fields known by
their `__c` headers and their types judged from their values, and a lookup's object from the
first three characters of the id it holds.
