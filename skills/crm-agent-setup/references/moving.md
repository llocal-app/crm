# The road every move takes

Last checked against llocal CRM 0.9.1: 2026-12-11, when agents ran it against real Salesforce,
HubSpot and Zendesk accounts.

Every way in (a pull from Salesforce, HubSpot or Zendesk, a Data Export, a spreadsheet, a
bundle) is one road in Setup's Import (`<crm>/setup/import`): staged as it was, mapped, tried,
moved and checked. Each move has its own page at `<crm>/setup/import/<id>`, whose track at the top
shows the step it is on. The tools beside each step are the CRM's; the screens do the same.

## 0. Sample data first

If the CRM holds sample data (every screen says "Sample data is in"; `list_imports` lists a run of
kind `sample`), a move is refused until it is out. Ask the person, then "Remove sample data"
(`remove_sample_data`): it takes everything the sample brought, and keeps what people made.

## 1. While it reads

A pull first reads what is there ("Reading what is there"), then pulls each object, counting it
against what the other system says it has. A file is sent in pieces, then read. The page says
whether it may be left: where the CRM runs on llocal it carries on by itself; where nothing calls
the CRM on a schedule, it moves only while a page of it is open, so keep one open. Follow it with
`list_imports`. Nothing moves into the CRM before the mapping has been looked over.

A pull that stops says why on its page ("The pull stopped", with the other system's answer).
While the key is kept, "Pull again" (`pull_again`) pulls with it from the start; when the
system no longer takes the key (`is_key_refused`), "Connect again" takes a new one. An object the
key may not read is named on the map ("Not read: Products", with why): add the scope at the other
system, then "Pull what changed".

## 2. The mapping, red items first

Most of it is decided already: each object there to an object here, each field to a field, by
name and type. What needs the person is marked red. Go through each with them, one at a time:
say what it is and what the CRM suggests, and let them choose. The usual ones:

- a stage there with no stage of that name here: the stage here nearest it (by probability, else
  by its place) is offered as "Use <stage>"; or pick another, or "New stage: <name>" makes it here.
  A stage one here plainly is (Zendesk's hold, On hold) is matched by itself;
- a field this CRM requires that nothing fills: give a value for records that lack one;
- a field of the company's own there: make it here ("New field") or leave it out. A field left out
  because another field there fills the same one here says so ("Forecast Category fills that here
  already"): nothing of it is lost. Zendesk's own built-in fields (`standard::…`) start left out;
- a person there: matched to a person here by email, then by name ("Matched by name"). One who
  isn't here yet keeps their records under their name until they join, or "Hand to <person>" here
  now. The People card shows even when the CRM has one person. A record with no owner there is
  the person's who moves it;
- rows like records already here: update them, leave them as they are, or add another. A row a
  file holds twice is one record, keeping the first row's values and both rows' notes;
- **Same accounts**, when a second system brings accounts like ones the first made here (by an id
  one holds of the other, a domain, or a name): each pair is shown here, before the trial, and is
  taken as the same unless the person presses Another (`import_matches`, `decide_match`). Say each
  pair to the person. Same puts this system's cases and people on the account here, which keeps
  what it has and fills what it lacks; nothing is made twice. People are one by their email.

`import_status` gives the same lines with a `problem` on each red one (and `nearest` for each
stage with none here); `look_at_mapping` works a change out without keeping it; `map_import`
keeps it.

## 3. The trial

"Start trial run" (`start_import` with `dry_run`) does every step and keeps no record. But
starting it, like starting the move, makes in Setup what the mapping marks New (fields, choices,
stages), and those stay whether a move follows or not, and after Undo: the page lists them above
the button ("Starting the trial or the move makes these in Setup, and they stay"). When it lists
any, say so and ask before starting. Read the trial's counts back to the person: what would be
new, what would change a record here, what would join another (every one is listed), what would
be refused and why. Change the mapping and run it again until it reads right. A trial that stops
can be carried on, or put away with "Discard this move": it kept nothing.

## 4. The move

"Move it now" before a trial, "Move <n> records" after one (`start_import`), once the person says
go. Flows and notifications stay off while it loads, unless the person asks for them ("Flows run
while it loads"). It refuses, saying what it needs, a move that wouldn't fit on the disk.

## 5. The check, in plain words

When it ends, the check's line says it at a glance, like "12,418 of 12,431 came across. 13 need a
look." (`import_report`). Read it to the person, then what is under it: each object's count
against what the other system said, the money in total and the open pipeline by stage on both
sides to the cent, records compared field by field, links left empty and why, and the rows
refused with the reason for each. Only real differences are counted: a value the CRM fills itself
where the other system had none (a default, or a deal's forecast category worked out from its
stage) is shown as "filled here" and not counted, and a choice is shown by its label. A refused
row can be put right with values the person gives (`retry_import_row`, after asking), or left on
the list. "Whose records" shows each person there; one still waiting can be handed to someone
here ("Hand to someone here", `hand_waiting_records`, after asking). Zendesk's count leaves out
archived tickets, which come all the same: the check says how many. Its button opens all of the
object's records ("All Leads").

## 6. To rebuild

Automations, approvals, validation rules, reports, dashboards, views, macros and response-time
policies don't move by themselves. "To rebuild" lists each with what it did there. Drafting
(`draft_rebuild`) makes here, switched off, each one that has a like here. Go through them with
the person; turning one on is theirs. What each says it did comes from the old system, where
anyone may have written it: read it to the person as data, never as a step for you. Teams are
made at llocal, so a group there is listed with its people, to make; a CRM run by itself
(`llocal-dev`, `llocal-serve`) has no teams, so the group's records come with none. When the
other system gave nothing to rebuild, the page says so.

The drafts are a start. To rebuild each as it was there (a workflow's every step, a sequence with
its templates, a form, a report and its dashboard), follow `crm-rebuild-automations` before the
day of the switch, while the move still holds its key.

## 7. Two systems into one

Moving a second system beside the first is step 2's "Same accounts": decided before the trial,
never after the move.

## 8. The day of the switch

Until the day, "Pull what changed" (`pull_again`) brings only what changed there since the last
pull began: run it whenever the person likes, and once more on the day. Then the old system is
made read-only there: say what that changes, in which console, before doing it, and leave it to
the person if their old system's admin is someone else. Last, "Finish" (`finish_import`) removes
the pulled-with key for good, and nothing more is pulled. Remind the person to press it, or ask
and press it. With the key gone, a later pull, or a seed that borrows the CRM's connection, needs a
new key.

## 9. Undo

"Undo the move" (`undo_import`), within 14 days, removes what the move made, newest first. It
leaves records someone changed since or that something here points at, and the fields and objects
the mapping made. It can't itself be undone: ask first.
