# CRM: the design language

This page decides how every screen of the CRM looks and behaves, and what each screen needs
from the server. It is written to be built from without anything beside it. The screens every
object shares are built to it; section 13 says which, and where they stand apart from it.

The CRM wears llocal's look: the kit's tokens unchanged, Figtree, light only, soft corners. It
has as many places as Salesforce and Zendesk and puts them where their users expect; what it
does differently is say less on every one of them.

## 1. Principles

1. **Show, and say just enough.** For every value ask what shape, position or colour can
   carry it. Then apply the rule below, because a mark nobody can read is worse than a word.
2. **The rule of a number and a mark.**
   - A number never stands bare. It carries its unit of meaning in the fewest words:
     `in 15 days`, `Replied in 14m`, `3h 20m left`, `2 of 7 done`, `21d quiet`, `2 stalled`,
     `$48,500 open`, `1 open case`, `40 deals`, `+$12,500 ahead`. A column header counts as
     those words for every cell under it.
   - A mark stands alone only when its value reads by itself beside it (`60%` beside the
     disc, `$48,500`, a face, a date) or when it is one of the handful a person meets every
     minute: stage, priority, status, the task circle, the object tiles.
   - A mark that needs its tooltip to be understood is a failed mark, unless what it stands
     for is rare. A tooltip adds detail (the weighted amount, who and when); it never carries
     the meaning.
   - A sentence that explains how something works goes behind an (i).
3. **One mark, one meaning, and marks differ in kind.** Two marks never differ only by fill,
   size or shade. Section 4 lists every mark with the kind of shape it is; no two share one.
4. **Colour is a contract** (section 3). Red is overdue or failed and nothing else. Pending is
   amber on every screen.
5. **At most one filled button a view, and it is the next action that will work.**
   - When a stage is blocked, the filled button is what unblocks it (Send the quote), and
     Mark stage complete is quiet, disabled, with its reason.
   - When something failed because a thing is gone, the filled button fixes that thing
     (Choose a channel, Reconnect); Try again stays plain until it can succeed.
   - When a dialog, popover or form with a confirm is open, its confirm is the only filled
     button on screen; the page's own goes plain.
   - New is never the filled one. A list in good order has none. Setup is the exception, since
     making things is what an Admin comes there to do: while nothing else is open, New is
     filled where it is the likely next act (New field over an object's fields, New object
     over the list of objects, New rule, New pipeline, New form), and Save only once something
     changed. A Setup view with nothing to do (Access, Sections at rest) has none.
   - Which act it is follows one order, the same on a computer and on a phone: an answer
     that is owed (someone wrote last in a thread the person is part of, and waits); then a
     next step that is due (overdue, or today); then the stage's act. An act that cannot
     work yet is never the filled one: while a quote waits for its approver, the filled
     button is not Send the quote but the next rung of this order.
   - On a record that is, state by state: **an answer owed**, Reply and the first name of
     who waits (it opens the reply in their thread); **reading**, the due step's act (Call
     Dana dials, Write the email opens the composer here, any other is named for the task),
     and with nothing due the stage's act (Mark stage complete, Convert); **writing** a note,
     a call, a task, an event, mail or a reply in a thread, that composer's own button (Add
     note, Send), and the page's goes plain; **a blocked stage**, the need that unblocks it,
     filled where it hangs under the path (in a phone's pinned bar), unless an answer is
     owed or a step is due, which still lead; **waiting for an approval**, none of its own.
   - A button that would do nothing is never drawn as one that can be pressed and keeps
     why to itself. Mark stage complete, blocked, stands at rest with its reason in words
     under it (`Needs next step`); Send, with something missing, stays filled and, pressed,
     says what is missing where it is missing and puts the caret there.
6. **Say each fact once on a screen.**
7. **Familiar places.** The app switch top left, tabs under it with More, search in the
   middle, New, the bell, Setup's gear and you on the right. Search answers Salesforce's words
   with where their job went (section 6.13).
8. **A phone is composed for a thumb** (section 8), never a narrowed desktop.
9. **Every screen has four states**: records, loading, empty, failed. Loading draws the shape
   of what is coming. Empty and failed say the next step in a few words and carry the one
   filled button. A raw error is never the whole answer.
10. **Hidden is hidden everywhere** (section 7). A field a role may not see is absent from
    records, lists, search, charts, exports and what agents are given, and where a value would
    stand the Hidden mark stands instead.
11. **People are managed at llocal.** Nothing in the CRM invites, adds or removes a person or
    makes a team. Run by itself the CRM is for one person, and then nothing about access shows
    at all.

## 2. Type and shape

| Size | Token | Used for |
|---|---|---|
| Display | `--d`, 22px on a phone to 28px | what the screen is about: a record's name, a deal's amount, Home's first task, a dashboard's one figure, a page's name |
| Body | `--b`, 14px | everything read and typed; a card's title is body at weight 650 |
| Meta | `--m`, 12px | labels, times, counts, axis ticks, initials, the words that follow a number |

No fourth size. Figures are tabular; money and dates are right-aligned in a table. The one
exception is the kit's: what is typed on a touch screen is 16px, so a phone does not zoom.

Surfaces are the kit's: a tinted ground, white cards with the kit's radius and hairline, pills
for chips and buttons. Rows are 48px on a computer; every target on a phone is 44px or more.

## 3. The colour contract

| Colour | Means | Where |
|---|---|---|
| Blue (the accent) | **In play** | yours to press, or chosen: the one filled button, a link, the current stage, a ticked row, focus, your own face when something waits for you, a case that is New or Open, as a tinted chip (New the stronger tint). A status is never a solid pill: it would read as a second filled button. In a chart blue is the data, not a state |
| Green | **Done** | done, met, joined, won, ahead |
| Amber | **Watch** | waiting or running short: a clock within four hours of running out (what At risk counts), a stalled deal, no next step, Pending, needs approval, behind the pace, something to check, a possible duplicate |
| Red | **Act now** | overdue or failed. Nothing else: not priority, not Delete, not a required field |
| Grey | **At rest** | off, on hold, closed, a draft, not reached, not joined yet, the ground under an Admin's rights (which cannot be changed) |
| Ink | **The thing itself** | values and marks. Priority is a solid shape in ink. Delete is ink, last in its menu after a rule, and asks first. A custom object is ink on grey |
| Six hues | **Which object** | the tile behind lead, contact, account, opportunity, case, campaign. Never a state, and none of them amber, green or red |
| Amber paper, dashed | **Internal** | the one coloured surface: a locked note customers never see |

A healthy deal has no colour anywhere. A screen in good order shows no red; Home shows one, on
the task that is overdue. A picklist value's own swatch is the person's choice and uses three
muted colours outside the contract.

**Light and dark** say the same. A person has the pages as their device says, or as they choose under their own
face: Light, Dark or Device. Dark is a look of its own, not light turned over: a card is lighter than the ground, what floats has a light edge,
and a blue bar or dot is a lighter blue than a button, which keeps its white words. What was made elsewhere keeps its colours: a photo, a letter, a
form or an article as strangers will see it. Paper is always light. `base/AGENTS.md` has how a colour is written.

## 4. The dictionary

Every glyph and mark is an entry in the dictionary in the code, `base/web/marks/marks.ts` (what
it draws, what it means, what kind of shape it is). A screen asks for a glyph by its meaning
(`<app-i m="call" />`) and for a mark by its component (`<app-stage>`, `<app-late>`), never by
a class name. A meaning the dictionary lacks does not compile. The glyph table and the few marks
the shell itself draws are in `marks-shell.ts`, with the shell's drawings in `glyphs-shell.css`:
the first load carries only these, and the CRM's own glyphs (`web/src/app/crm/glyphs.ts` and
`glyphs.css`: a lead, a case, a forecast). Every other drawing is in `glyphs.css` beside them, which a
screen's glyph brings with it. The marks Setup first drew (Run, Connection), which Sequences and My mailbox draw
too, have their components and their drawing in `marks-setup.ts`, so the first screen does not
load them. `marks_test.go` walks the dictionary and fails when a screen writes a mark by hand,
when one drawing has two meanings, when two marks share a kind, when a mark is missing from the
table below, or when the shell names a glyph the first load does not draw.

The Stage mark has a dash for each open stage of the record's own pipeline, so no two stages of one pipeline look alike; the mark keeps its width, and its dashes share it. A
pipeline with no Won (a case's) is not a path: its stage is a Status.

### Marks

| Mark | Kind | Means | Always with |
|---|---|---|---|
| Stage | a dash an open stage (four for most pipelines) | how far along its path; one long green bar is won; all hollow is lost or unqualified | the stage's name, except on a board column and a card |
| Stalled | amber dot with words | nobody has touched it for over 14 days. A deal in good order has no mark | `21d quiet`, or the count `2 stalled` |
| Clock, running | a stopwatch: a thin ring that empties toward its crown at twelve, so a full one is never the task's hollow circle; how full is the counted time left against the promise; amber within four hours of running out by the clock on the wall, as At risk counts | time left on a promised reply or fix | `3h 20m left`, `Solve in 3h 20m` |
| Clock, met | green tick with words | the promise was kept | `Replied in 14m` |
| Clock, stopped | two bars | not running while the customer is asked something | the time left |
| Overdue or failed | alert circle with red words | the one red | what or when: `Yesterday`, `Nov 30`, `Channel missing`, `2 late` |
| How likely | solid disc filled as a pie | a deal's probability; a stage's odds in Setup | its percent |
| Share of a whole | thin bar | how much is done, used or across | `2 of 7 done`, `312 MB of 1 GB` |
| Score | half ring in ink on a grey track | a lead's score out of a hundred | its word and number: `Hot`, `scores 82` |
| Priority | solid triangles in ink: two up, one up, one down hollow | urgent, high, low. Normal has no mark | nothing; met every minute |
| Status | a word in a pill | New blue (the stronger tint), Open pale blue, Pending amber, On hold grey, Solved green with a tick, Closed pale grey. Also `Needs approval` and `13 to check` in Pending's amber | the word is the mark |
| Connection | two dots and a line | green solid joined; blue dashed being joined or waiting for you; red broken; grey dotted with a small solid end not joined yet | the service's name, or what it joins |
| Run | a row of dots | green done; blue with a halo here now; red diamond failed here; green square stopped here; grey dash passed over; small grey dot not reached | how it ended, in words |
| Against the pace | a figure, green or amber; ahead has its plus | ahead or better; behind or worse (never a minus beside `behind`: that says it twice) | `ahead`, `behind`, `faster`, `to find` |
| Pace | dashed line | on a chart, the straight line a target needs | the word `pace` or `target` at its end |
| Access | four rising steps, each solid where a role may do its verb and an outline where not | see, create, change, delete. Nothing is all four outlined | the legend, drawn with the same four marks, once |
| A stage needs | a checklist line: tick; the blocks glyph in bold; a small grey dot | done; must be done before the move; worth doing | the need, written as a task: `Send the quote` |
| Rating | a face with a count | how many of the last ratings were good | `4 of 5 good` |
| Person | grey circle with initials | a person. Never coloured for state | a name, unless space forbids |
| Your turn | blue circle with your initials | something waits for you | the words `Your turn`, or what waits |
| Team | outlined square with letters | a team | its name on first use on a screen |
| Nobody yet | dashed circle | not assigned | |
| Agent | dark tile with a spark; a small grey spark beside a value | an agent did this, or changed this value | whose agent and from what, in a timeline |
| Object tile | tinted tile | one of the six with a hue | |
| Other object | bare glyph in ink | every other object, custom ones included | |
| Task | hollow circle; ticked when done | to do, done. The only hollow circle | the task |
| Empty | plus with a word | nothing here yet: add one | |
| Required | asterisk | a required field | `from Proposal` when only from a stage on |
| Count | number in a pill | how many; amber when soon | sits on the tab or title it counts |
| (i) | i in a circle | opens the sentence that would otherwise sit on the page | |
| Changed | struck value, arrow, value | what it was, what it is | |
| Key | key cap | the key that does it | sits on its button |
| File | letters in a box | a file, by its kind | its name |
| Swatch | small square | a picklist value's colour | the value |
| Hidden | struck eye | a field your role may not see | `Amounts are hidden from Support` on a tile; alone in a row |
| Skill | a rosette in a pill | what a case needs of whoever takes it, and what a person holds | the skill's name |

Glyphs each carry one meaning. The ones easy to confuse: the triangle is a warning somebody wrote and the ticked diamond a decision, both only in a document; the bolt is a flow and its first
step; the fork is a flow's If and only that; the hourglass is a flow waiting, a gauge a report too large to draw quickly; the speech mark
with a question is a flow asking for approval; the bookmark is a saved reply or email
template; the paper plane is Send (and a flow telling someone); a chevron only opens or folds;
the circle with a bar is a rule that blocks (and what stops a sequence: an unsubscribe); the closed loop with one arrow is a task that
repeats (and a connection that must be made again each week), and the two open arrows are a flow's In turn; the shield is a promise (a plan, what an agent
will not do); the lock is internal: on a note, customers never see it, and on a mail thread, with `Only you`, colleagues never do; the key is Access; the external arrow leaves the CRM; the
pointer is "by hand"; the rosette is a skill; two lines joining into one are a merge, and one line parting in two is
not the same; the scissors split a case off; a field with a line under it warns as a person types; the frowning face is a rating that
was Bad. Other companies appear by name in words, never by logo.

### One way to write it

| What | How | Never |
|---|---|---|
| How long | `12m`, `1h`, `3h 20m`, `21d` | "1:30", "90 min", "1.5h" |
| Money | in full on a record and in a table; shortened on a chart and a board column (`$214K`, one place past the point from a million: `$2.0M`); a quote's money is exact: an amount with cents shows them on its record, its lines and its list, and its customer's page and its print always show two places, since a customer pays against them | cents anywhere else |
| When | today with its time, this week by its day, then the date | a year, unless it is not this one |
| Until | `in 15 days`, `3h 20m left` | a bare count |
| A need | as the act: `Send the quote`, `Name who decides` | as a state: "Quote sent" |
| An amount among others | a block as long as the amount against the largest shown, beside its figure: blue in play, amber stalled, grey once closed (Home's pipeline, a board's card, a list's Amount, the forecast's deals, an account's Open) | a second kind of bar, or a length with no figure |
| The time now | a blue line across what runs through the day, with a dot at its start (the calendar's hours, Home's Today) | a word |

### In every language

The CRM's words are English, but nothing on a screen assumes it (`LANGUAGES.md`).

| What | How | Never |
|---|---|---|
| A sentence | one message: `t('list.none_yet', 'No {plural, lower} yet', { plural })` | joined fragments, an added "s" |
| A count | `{n, plural, one {# deal} other {# deals}}` | `n === 1 ? 'deal' : 'deals'` |
| A name inside words | `parts(…, { actor: slot('actor') })`, the language placing it | the name first because English puts it there |
| When, money, a number | `format.ts`, in the person's language: `5 sty 2027`, `48 500 USD` | `Intl`, `'en-US'`, a date built from its parts |
| A list of things | `list(['A', 'B', 'C'])`: "A, B and C" | `.join(', ')` before an "and" |
| A side | `margin-inline-start`, `inset-inline-end`, `text-align: start` | left and right |
| Room | a label a third longer than English fits | a width sized to the English |

A language is offered when the company turns it on (its settings' `languages`, which Setup's
Company page will show when the sweep reaches it); then the person's menu lists each by its
own name ("Polski"), and a choice changes the page where it stands, all at once.

## 5. The shell

- **A computer.** Row one, 56px: the app switch (the asterisk, the app's name, a chevron),
  "Search or go to" with its key, then New, the bell with its count, Setup's gear, you. Row
  two: the app's tabs as words, then Reports and Dashboards in every app, then the company's
  own objects' tabs (so a new one moves no tab people know), the chosen one a
  raised white pill, then More (a plain list;
  Forecasts, Calendar, Campaigns, Products, Price Books, Quotes; the Recycle Bin after a
  rule). More keeps one order whatever app is open: after the tabs that do not fit, the places
  every app shares in the order above, then mail's own places, then another app's objects, each
  saying the app it opens in (`Cases` · `In Service`). A page that lives under More, or is reached by search, lights More. In Setup the gear is tinted, and
  the tabs are Home, Object Manager, Flows, Pipelines, Access, Connections and Import; More holds Company,
  Storage, Audit trail, Lead scoring, Duplicate rules, Forms, Response times, Support mail, Skills, Export and About, then
  the Recycle Bin after a rule (in Setup it holds removed fields and objects beside the records).
  No tab or tile leads to a place that is not built;
  saved replies are made where they are used, in a case's reply dock, and kept on a page of their
  own, Saved replies, which the dock's menu and search ("macros") lead to. Where removed things wait
  is called the Recycle Bin everywhere, never Removed. The person's own menu (their face) holds My mailbox, the
  theme, the languages when there is more than one, and Sign out.
- **Which app.** A person opens in the app their role works in (Service for support, Sales for
  the rest), or their own `home_app` once they set it; after that in the one they last used.
- **A phone.** One row: the app switch, search, New, the bell, you. Four tabs and More at the
  bottom, glyph over name. More's sheet has the shared places first, so each stands in the same
  row in every app; then the app's other tabs; then another app's objects, saying which. In Setup the bar is Setup, Objects, Flows, Access, More.
- **Needs from the server, on every screen:** who is signed in (id, name, initials, role,
  teams, and the teams they manage), which apps and tabs their role shows, the bell's count,
  and for each object what they may do (see, create, change, delete) and which fields are
  hidden from them. Times arrive as instants and money as whole units with a currency; the
  client writes them as section 4 says. A clock arrives as when it started, when it is due and
  whether it is stopped; the client draws the ring and the words and updates them each minute.
  Changes made by others arrive over the app's live stream: a case's status, owner and clock,
  who is writing, the queue, a flow's runs, an approval's answer, the move's progress.

## 6. The screens

Each screen below gives its layout, its states and what it needs.

### 6.1 Home

The first thing is the one task that is overdue or due next: the late mark above it if it is
overdue, the task at display size, the record it is about, a plain Done and the filled button
named for the act (Call and the person's first name). Then two columns.

- **Today**: tasks, events and cases in one list by time, with the share bar and `2 of 5 tasks done`
  beside the title: the day's tasks as the server counts them and the Tasks tab shows them,
  what is still open today and what was ticked today, so the two never differ; the
  overdue it leaves out are one last row, `41 more overdue`, which opens them. A task ticked here
  keeps its row, drawn done, until the person leaves or reads the page again, and the toast says
  `Done:` with Undo: nothing moves under the finger that pressed it. Each row: one mark (the task circle, the calendar, the case
  tile), the title, a quiet line under it (a case's priority sits before its number), and at the right when: an event's time, a case's status and its clock with `left` in two fixed slots (the time stands in the clock's slot, so they share an edge); an Open
  case shows no status, since its running clock says it is live. A task has no time and nothing stands empty for it. On a day with events the time now is the calendar's blue line across the list: before the first still to come, or after the last once all of them have passed. What waits on a
  customer is grouped last under "Waiting", with its status. A running case's clock is a time like
  an event's: the line stands after the last thing that has begun, an event started or a promise
  already late, and before the first still to come. With nothing due and nothing in the day, the
  head says `Nothing due` and the day's card does not say it again: it carries Add a task.
- **My open opportunities**: a row a stage (stage mark, name, and how many deals stand in it,
  quiet), a block a deal as long as its amount, the stage's total at the right (where the many small
  deals stand as one block, how many it holds is counted beside it, `+24`, outside it). A block is a
  length and nothing is written inside one. Blocks are one blue; a stalled deal's block is
  amber. Beside the title, `2 stalled` in amber is a link to exactly those, then the total.
  Hovering a block names the deal, its amount and how long it has been quiet.
- **Won this quarter**: the figure, `of your $40K target` and `+$12,500 ahead`, and one line chart against the pace.
  A Manager sees under their own the team's, said as theirs: `Your team: $96K of your team's $110K target`
  with its own ahead or behind, and under it who on the team has won the least of their quota
  (`Furthest behind their quota: Sam Idowu, 74% of it`); both lines open the team's forecast.
  Whose a figure is is never left to be guessed.

Where the first thing is a case, a few quiet words beside its clock say why it is first: `First: the
soonest promise of yours`, `First: late on its promise`, or with no promise running `First: the
oldest of yours waiting`. A list's open-or-closed filter on cases reads `Not closed`, since Open is
one of their statuses. A case's priority in Today is its mark and its word (`High · #523`):
Home has no key to read a mark by.

States: `More` open; nothing due (the first block becomes "Nothing due. Next:" with tomorrow's
first task); first run (6.23); failed to load a card (the card keeps its title and offers Try
again, plain).

On a phone: the first task, Today, then two cards side by side (open pipeline with `2 stalled`;
won with its line and `ahead`), and Done and Call pinned above the bar. An agent's cases by status
stand under Today as they stand beside it on a computer.

Needs: the next task with its record, account, amount and the contact's phone; today's items
(kind, time, title, record, and for a case its number, priority, status, clock); counts done
and total; my open opportunities (name, stage, amount, days since last activity); the quarter's
won by week, the quota, and the gap to pace.

### 6.2 A list

- **Views**: All, Mine, Recently viewed, Waiting for reply (deals, leads and contacts: where a
  customer wrote last on a linked mail thread in the last 14 days, the person's own first and
  the longest wait next, each row saying how long they have waited, `Waits 2d`, in the accent with the envelope; a
  deal's lists the open ones), the
  pinned ones, then "6 more". When the filters differ from the saved view, **Save** and **Save
  as new** appear beside the chips, as Salesforce names them: Save keeps the change in a view of
  the person's own (a standard view has only Save as new); Save as new opens a small form that
  hangs from it: the name, whom it is shared with, Save (filled there). After either, the list is
  the view saved, its tab lit. Columns changed alone may be kept for oneself instead, the view left as it is.
- **Shared with** is one control for a view, a report and a dashboard: a chip for each person, team or everyone,
  its pencil lit where they may change it too, and a plus that finds more. Alone it is a button wearing who that is: a
  lock, a face, everyone. A star keeps a thing first in one's own lists.
- **Groups**: rows under a stage, a choice, a person or another lookup, each a head with its mark, its count, its
  sum and a plus that adds to it; or under their parent, a parent opened in place to its children. A line at a
  list's end makes a record by its name, or opens the form where more is asked for.
- **Filters** are chips of one style; `+ Filter` adds one, its word saying it adds a filter, never a record. A chip's body opens its filter filled in,
  to be changed (`Change filter`); its cross takes it off. Open or closed opens as the stage's
  picklist, and `Open only`, drawn as a switch that is off, is not offered while the stages chosen are all open: one thing is said
  once. Whose records a view holds is on its face, as the first chip, in Salesforce's own words:
  `Mine`, `My team's`, `Everyone's`; pressed, it offers the others. A standard view whose tab
  already says it (All, Mine) shows the chip only once it was changed; on a phone, with it, the
  chips take a row of their own under New and the view switch, so none hides under New. Columns and Export are
  buttons with their words; Export says what it writes before it starts (`Export 264 as CSV`), is not offered while there is nothing to write,
  and its toast names the file.
  The list and board switch is two glyphs at the right of the views.
- **Columns** are arranged in the table's own head: pressed, its glyph stays lit, the head is
  tinted, every column but the name has a cross that takes it off, and a plus at the head's
  end adds one of the fields that are not columns. What the head shows is what the table
  has; nothing opens beside the table or over it, and the table keeps its width. A table wider than
  its room scrolls by whole columns: one goes under the ticks and names whole, its head with it,
  and its end is where a column starts, so no column ever stands half hidden. A column just added
  comes into view by the fewest columns.
- **The table**: 48px rows; the name first and heavier; stage as its mark with its name in
  grey; money right-aligned, a deal's amount with its block before the figure (as long as the amount against the largest shown: blue open, amber stalled, grey closed); a late date as the late mark; the next step with its day in
  grey; a missing next step is the words `No next step` in amber; last activity as an age,
  with the stalled dot when over 14 days. A table wider than its room scrolls sideways
  under its ticks and names, which stay, and fades at the edge where more of it waits; scrolled
  along, the names cast a soft edge over the columns gone under them. The foot gives the count and the sum. Hover shows a
  pencil in the cell; a double-click, Enter or the pencil edits in place, with the value
  chosen so typing replaces it. Nothing is sent while typing: Enter, a pick or leaving the
  cell saves it, and Escape puts it back. Ticked rows are washed blue and the
  dark bar rises with how many, their sum, Owner, Edit, Campaign, Delete.
- **Read again under a press**: while another view's rows are read, the rows on screen stay,
  faded, so they are not taken for its own; and a press opens the record that was under the
  finger when it began, whatever the rows do meanwhile (a phone hit-tests a tap when the finger
  lifts, so rows replaced under it would otherwise open another).
- **On a phone** a row is the name, its account, the stage mark and the amount. The foot's sum
  is of what is still open (`$412,300 open`) where records close; a stalled deal says `21d quiet`
  beside its close date. Rows are
  chosen with square checkboxes; the hollow circle is a task and nothing else.

States: saving a view; editing a cell; rows ticked; empty ("No opportunities match. Clear
filters", plain, with New still in its place in the head; or for a new object the filled New
in the list's own place, and none in the head); loading (grey rows of the same height).

On a phone: two-line rows with a tick circle; line one the name and the amount, line two the stage mark and one thing (where it belongs, or else its next step), then the close date (red and marked when late, or
`18d quiet` when stalled). Filters fold into one chip with their count.

Needs: the view's definition (filters, columns, sort, who sees it) and the saved views; rows
with only the columns shown; the count and the sum over the whole filter, not the page; per
row whether the viewer may change it.

### 6.3 The board

A column a stage, headed by its stage mark, name, count and total (shortened). Where an object has more than one pipeline, which one is a picker before the filters,
written as every filter chip is (`Pipeline` and its name), its menu ticking the one shown;
the open count and total stand at the right. A card: the
whole name (two lines if it needs them), the account, what is next (or `No next step` in
amber, with `18d quiet` at its right when stalled), then the amount and the close date (the
late mark when past; a card whose date has gone by says that trouble alone, in red, and not
its quiet days beside it). The amount stands in the foot as every list draws one, with its block
before the figure, as long as the amount against the largest on the board: blue in play,
amber when stalled, grey once closed; never a rule across the card, which would read as progress.
What is next is the deal's next step, which follows its open tasks: a task made or opened again
on a deal with none becomes it, so `No next step` stands only where nothing is open.
Won is a column under one green bar; Lost is a narrow strip: its mark, its name written
across, and its count. The columns share the board's width and none is narrower than a card
reads at (200px): where Won as a column would not leave that, Won is a strip too, and past
that the board scrolls sideways inside itself, edge to edge, its ends fading where columns go
on; the page never does. A strip pressed, or dropped on, opens into its column and comes into
view, and Won keeps the card just moved there among the few it shows.

- **Dragging**: the card lifts and follows the pointer; the place it left closes up; the
  column under it tints and a dashed slot opens. While it is held over another column, the
  two heads count what each would hold: one fewer where it was lifted, one more under it.
  Held near either end of a board that scrolls, it scrolls the board that way.
- **Dropped past a stage that blocks**: the card goes back where it was, and a ghost of it (a
  dashed outline, its words dimmed: it is not there yet) rests in the new column with a popover: the need as a task, one line
  of why, "Put it back" and the filled button that supplies it (Send the quote). Nothing is
  saved until the need is met, so both heads count and sum as they did before the drop. The
  button opens a form of the fields the need names and the stage it was dropped on; its Save
  saves both in one go, and the card stands where it was dropped.

On a phone: one column and the edge of the next, under a strip of stage chips with name, total
and count. A card moves by "Move to" in its sheet, not by dragging.

Needs: the pipeline's stages with count and total each; cards (name, account, next step and
its day, amount, close date, days quiet, owner when the view holds more than one); for a move,
the server answers either moved or the list of needs that block it.

### 6.4 Forecast

Reached from More. Pickers: the period and whose (me, a person, a team).

- One bar against the quota: won (green), commit (blue), best case (pale blue), on a grey
  track; the quota is a dashed tick across it. Under it the same four as figures with their
  names, and `Commit leaves $8,100 to find` in amber (green when the quota is covered).
- **The deals behind it**, grouped Commit, Best case, then Pipeline as one row that opens the
  list. A deal: name, stage, close date, amount, and its category as a chip that changes it.
  On a wide window each deal is also a piece of the bar over it: between its name and its
  stage, a block as long as its amount in its category's own colour.
- **Team** (a manager's view): a card under the bar, headed by the team's square and name
  and its figure, which is its rows added up. Each person is a row: a small bar of the same
  three parts with their own quota as its tick, every bar on one scale so their lengths
  compare, then their own won and commit. A person's figure is their own deals and nobody
  else's: a manager's never holds their reports'. Where the manager has set their own call,
  it shows as the manager's figure with a small pencil and the words `Adjusted by you`, as
  a Salesforce user knows an adjustment, the person's own figure behind its tooltip; the team's figure then carries the pencil too. On
  a phone a person is one line (face, name, amount) with the bar under it, and a deal keeps its
  stage's name beside its mark.

Needs: quota per person and period; sums by category; the deals in commit and best case; for a
manager, each person on their teams with quota, sums and any call the manager set.

### 6.5 A record, in general

**The head** is one card: the object's tile, the name at display size, one quiet line under
it (where it belongs, then whose it is: the owner's face with the name written and a chevron, on a
soft outline so it reads as a control, which hands the record over when pressed, as Change owner
in "…" does, with Undo on its toast: the change is held for the toast's moment, so nothing is handed until it
has gone; the dialog says the new owner is told in their notifications, and hands the
record's open tasks over with it unless unticked); on the same line at the right the few values that matter, each
written by the rule in section 1, the Stalled mark first among them (pressed, or under the pointer, it says what it
means: `No call, mail, note or change for 21d`, and after how many days its stage stalls) when nobody has touched
it for longer than its stage allows (`21d quiet`); then the filled button if the head owns it, Edit as its
glyph, and "…" (Change owner, Clone, Follow, a rule, Delete). A head too narrow for its name
on one line gives it two before it cuts it.

**The path** is a soft track of steps. Where it has been: a green tick, quiet words and the
days spent there. Where it is: tinted, ringed, bold, with the stage's own mark before its
name, as every screen writes a stage; that step has half as much room again for it. What is
to come: plain. The tint is one thing: when the stage moves it slides to its new step. The
pipeline's name sits before the track and switches pipeline. The filled button stands at the
track's right end: the act of a next step that is due (then Mark stage complete stands beside
it, plain), Mark stage complete, or, while a need blocks, that need's act. Never more than
two buttons stand there. Where the head is too narrow for the track and its buttons on one
line, the track keeps the line and the buttons take the next; the days of past stages step
back first. Under the current step hangs
what the next stage needs, known before the move is tried (a stage's own needs and the
company's rules about it alike), each as the "needs" mark; one the person can see to is
pressed where it hangs and done there (a tick takes one press, a value a small form), ticks
as it is met, and when the move was asked for and refused, meeting the need makes the move.
The need that blocks is the view's filled button there, where it hangs, while nothing
else is owed. The current stage's guidance,
as Setup wrote it, hangs in the same place first: its first line with the note glyph, cut with
an ellipsis rather than wrapped, the rest behind an (i) that opens below it, never over the path. While one blocks, Mark stage
complete stands at the path's end, at rest but still read, the blocks glyph where its tick was and the blocking need as its
reason in words under it (`Needs next step`); on a phone it stands so in the stage's card. A need met by a value
says the value, `Next step: Send the revised quote`, and a press changes it there; the next step is
also a row among the deal's fields, as Salesforce's Next Step is. The small form that meets a need is confirmed by the words its opener had (`Add the next step`), and when the move was asked for,
the move that follows is drawn over them as two stage marks with their names. The
step being acted on (the last, while closing) takes the ring, and the current one lets it go.

**The body**: what happened and what is next is the wide column; the quiet rest is beside it.

- **The composer** is one line, "Write a note", with the other kinds as glyphs at its end:
  a file, email, call, task, event, each but the clip with its word beside it on a computer
  (`Email`, `Call`, `Task`, `Event`), and in a phone's sheet each kind's word under its glyph. It opens in place, and while it is open its button is the
  filled one. `@` names a colleague from a list under the caret; a file is dropped on it or
  picked; ⌘↵ saves and Escape puts it away, the draft kept. It is written as 6.5a says.
  - Log a call: who, how it went (Reached, No answer, Left a message), how long, what was
    said, and the follow-up task with its date behind a switch labelled "Add this task". An open
    call task with the person called stands ticked under it (`Done: Call Dana Reyes about the
    delivery date`), the task circle a press unticks. One button, Log call, saves all of it.
    It opens by itself when a number on the page is pressed, for whoever has that number, unless
    something is being written already. A phone dials the number itself. A computer opens it in
    the app the person calls with (Google Voice, Microsoft Teams, Dialpad, or the computer's
    own), asked at the first call on each computer and changed from their own menu, Call with.
  - Email (the envelope): written where the record is, in the same card. **To** already holds
    who it is obviously for (the lead or contact itself; a deal's first person), as a chip with
    the face and the name; the record's other people stand beside it as dashed chips, one press
    each; anyone who asked for no automatic mail is an amber chip that says what that means for
    this mail, `only mail you write`: what a person writes by hand still goes. A colleague written
    to is their face and name, as everyone on the record is. **Cc** and **Bcc** are two quiet words at the row's end until
    pressed (on a phone one chevron that opens both, so the row keeps its width for who it is for). Then the subject, bold on its own rule, and the words, with the person's signature
    already under them. The bookmark drops in a **template** with its merge fields filled from
    the record; a field the record has nothing for is an amber chip in the words, named again
    under them (`Nothing on this record for` and the chips), and Send waits until each is written
    over. On a computer the bookmark says `Template` beside it. The clip attaches **files**, from
    the record or from the computer (which puts them on the record first); the first file brings
    the limit with it as a share bar, its words (`9 of 10 · 21 MB of 25 MB`) only near it. Whoever's mailbox writes as several addresses has a row over To, **From**: an answer starts at the one
    that was written to, a new mail at the mailbox's own choice. The foot: Cancel, the two tools, `Remind me` (with no answer in 1,
    3, 7 or 14 days, a task to follow up; picked, it says when, in the accent), where it goes from when there is one address, and **Send** with its key,
    the one filled button, never washed out: pressed with nobody to send to, no subject, no
    words or an empty merge field, it sends nothing, says what is missing on that line
    (`Add a subject`) and puts the caret there. While only the signature stands in the
    words, the caret's line says `Write your message` over it; the templates and the record's files open in place over the foot at
    every width, never a menu hung over the timeline; joined to Send, `Later` with its chevron opens **later**, a row of chips over the foot
    (never a menu over the words; on a phone a short list of rows): This afternoon, Tomorrow morning, Tomorrow afternoon, Monday
    morning, each with its time, and Another time, a chip that opens the device's own date and time picker
    and then reads as the time picked, with `Send at 3:00 PM` beside it. Picking one
    sends it for then (two presses), says `Goes tomorrow · 8:00 AM` with Undo, and the message
    waits under Next with Take back. Taken back, it is in the composer again as it was written
    (to whom, the subject, the words, its files), with no time, over it `Was to go tomorrow · 8:00 AM`
    and `Send at 8:00 AM`, which puts it back to go then; the toast says `Taken back` with Undo, which does the same; a reply opens again in its thread. What is written is kept on the device from the first
    key until it goes, so it survives a reload; it goes once, however often Send is pressed.
    On a phone the templates, the record's files and the later times open in place over the
    foot, the words folding to a few lines meanwhile: never a second sheet over the sheet.
    While something is being written the page keeps the composer it has: a window that narrows
    or a tablet that turns does not swap it for the other width's.
    Under 820px two columns have no room: the page is one, with a phone's Activity and Details
    over it, and what is being written stands under Activity.
    With **no mailbox connected** the foot says `No mailbox connected` in place of Send, with an
    (i) that says what is written is kept on the device until one is, and holds
    the one press that fixes it: Connect my mailbox (filled), which leaves for Google or Microsoft
    and comes back to this record; where the company's app is not set up, an Admin gets Set up
    mail and anyone else `Ask an Admin to set up mail`. A practice mailbox says `Practice` and `goes to nobody` beside
    its address, with why behind an (i).
  - Event: the free times of everyone asked, as a strip: over it the faces whose calendars are
    read, with `When all 3 of you are free`; the days that have one, each written one way, its
    weekday over its date; the title a field that looks like one; and under the
    chosen day its times as chips, the soonest picked already (on a computer every one stands,
    in as many rows as it takes; on a phone the strip slides). Its length, where, and `Ask
    someone` (the record's people and colleagues: a colleague asked narrows the times to when
    they are free too). Where the company's Zoom is connected, `Zoom link`, a chip pressed on and
    off, gives the event a Zoom meeting hosted by whoever writes it. Pressed, a line in amber under
    it says what Zoom will do otherwise: that it can't host them (and then the event stands, its
    toast saying why), or, on Zoom's Basic plan, that a meeting longer than 40 minutes ends then;
    nothing is refused over it. Another time opens a field for one typed by hand.
- **The timeline**: "Next" (due and overdue, and whatever has not happened yet), then
  "Earlier". An open record with nothing coming says `No next step` there in amber, unless
  its path already asks for one under its step: a thing missing is said once. Nothing still to come stands under Earlier: mail written to go later waits under
  Next at its time among the events, the paper plane as its node, its subject, to whom,
  `Goes tomorrow · 8:00 AM` in Pending's amber, `Only you` when it is its owner's alone, its
  first lines, and Take back. A rail joins round nodes, one
  glyph a kind. Who did a thing is said one way on every line: the person reading is `You`,
  whether they wrote a note, logged a call, changed a field or made the record. On a timeline that gathers several records (an account's), the record a line
  belongs to is named on the first of a run and again only when it changes; on an account's, a
  line of its own after another record's run names the account. A task is done with one press of its circle, and the tick draws. A change is
  old struck through, an arrow, new; a stage change is two stage marks with their names. What
  an agent did has the dark tile as its node, whose agent and from what under it, and Undo.
  The kinds stand as glyphs with their words at the end of Earlier's rule (on a phone a strip under
  it that slides): one pressed shows only that kind. On an account the strip starts with `This
  account only`, which leaves out what came through its people and its deals. A task's line says
  its kind in words (`Call`, `Email`, `Meeting`) beside the glyph its node draws.
  More of the past arrives as its end is reached; what someone else does slides in, tinted.
  The arrow after the strip turns the order: oldest first, the composer stands at the end, and it stays so.
  A note carries its reactions under it, each an emoji and how many, yours on the accent's wash; the face
  at its head adds one. One changed since says `edited`. One kept to a group is on the internal paper with
  the lock and `Only Sales`. A long one is cut with `Show all`.
  - **A mail thread** is one line of the timeline, at its newest message: the envelope, the
    subject, how many messages, on an account the person or deal it came through (its tile and name),
    `Only you read it` with the lock when it is its owner's alone, an (i)
    that says why it is on this record (`Here because it was written from this record`, `Here
    because Grace Holloway is one of this account's people`): on a hover as its title, and
    pressed, as a line under the subject rather than a popover over the messages; and its time. Under it the
    conversation, drawn as a case's is: theirs at the start side on white, ours at the end side
    on the accent's wash, so who wrote is where it stands; the newest message whole, the ones
    before it a line each on their own side (face, name, first words, time),
    opened by a press, or all at once by pressing the subject. A message is who wrote it, to
    whom, when, and only what it added: what it quotes is left out, and the person's own
    signature is not said again under each of theirs. When they wrote last, not long ago, in a
    conversation the person is part of, and no answer of theirs waits to go, answering them
    is what is owed: the thread stands first under Next, not under Earlier, its node is the
    Your turn mark with the words `Your turn` beside the subject, and the view's filled
    button is Reply and their first name, which opens the reply in the thread. Answered, it
    is back among what happened. Files it carried from the record are chips that open; the files a
    mail arrived with are chips too, each by its kind, name and size, opening the original where
    the files are kept (at Google or Microsoft), with Save to record, which keeps the whole message as a file. Under
    a mail of ours, whether it went: a green tick and `Sent`; three dots and `Sending`; the late mark with `Not sent` and why, or
    `Bounced`. One that goes later is not in its thread yet: it waits under Next. Each message has Reply, which opens the composer inside the thread, to whoever
    wrote it, and its Send is then the view's one filled button; and a menu: Open in Gmail or
    Open in Outlook for the formatted original, Save to record, Stop keeping mail from this
    address, and `Only I read this thread` or `Share with the team`. A private thread's `Only you
    read it` chip is itself the press that shares it, and says so (`Share` at its end); a thread that is shared carries no lock at all.
  - **A sender nobody knows** at an account's domain stands over Earlier on that account: the
    dashed circle, the name, `Wrote 10:00 AM · nora.keane@…` (the circle and Add contact already say they are no contact yet), and Add contact, which
    makes the contact there (`Contact made`, a link); the × waves the offer away.
  - **An event** says who is asked as faces, ticked for a yes and struck for a no, with `2 of 3
    coming` (afterwards `2 of 3 said yes`), and Join where it has a meeting link. A meeting
    read from a meeting system says who came, each face with how long they stayed.
  - **A sequence** a lead or contact is in stands first under Next: its name, `next step Tue`,
    `Stops when they reply`, and Stop.
- **Beside it**: what it is, in one quiet card. A field is drawn one way: a row, its name
  quiet and then its value, the values of a card on one edge; the description is prose. Each
  is changed where it stands, and what is empty is a plus and its name. The card's foot holds
  its tags, who follows it and "All fields", which opens the rest in the same rows under their
  sections' names. Then who and what belong
  to it, each a title, a count and a plus: never the tasks and events the timeline shows.
  Beside a long timeline the column stays in reach: it sticks under the shell's bar, or by its
  own foot where it is taller than the window.

On a phone: the head is the tile, the name (over two lines if it needs them, its first line full and no word left alone on the second), "…"; then the strip of
values; then one card with the stage mark, the stage, its days, and the next action as a plain
button. Two tabs: Activity, and Details (what it is first, then who and what belong to it).
The main action is pinned above the bar beside a one-line note field, which opens the
composer as a sheet with its kinds across the top.

Needs: the record with only the fields the viewer may see and the names of those hidden; its
pipeline, the stages with days spent, and the next stage's needs with which are met; the
timeline in pages, newest first, with "next" items apart; related lists with counts; what the
viewer may do.

### 6.5a Writing

A note, an article and any field of rich text are written and read the same way (`base/web/editor`).

- **At rest it is only text**, in the place it will be read, at the size it will be read. The one thing
  under it is a `+`. A selection brings a small bar over it: bold, italic, underline, strike, code, link,
  colour, and Turn into. Nothing else shows until it is asked for.
- **The hands know it.** `/` lists what can be put in, `@` people, `:` emoji; `#`, `-`, `1.`, `[]`, `>`,
  three backticks and `---` start what they do in Markdown, and Markdown pasted becomes what it says. A
  picture is pasted, dropped or picked. ⌘K links, ⌘↵ saves, Escape leaves and keeps the draft.
- **A table, a code block, a panel and a picture** have one small button at their corner while the caret
  is in them, with what changes them. A date and a status mark open under themselves.
- **Not saved yet** is said in place, once: `A draft is not saved yet`, Go on, Throw it away.
- **Headings** in a document are 20, 17 and 15px, its own scale: they are the writer's, not the screen's.
- **The writer's colours** (a status mark, a coloured word, a panel) are not the contract's. They are washes
  behind words or words themselves, never a mark of the app's.
- **A record's key** in the words is a link, struck when the record is over. A mention is a name on a wash,
  and yours is solid.
- **A field at rest** is its words with a pencil on a hover; pressed, it is written where it stands.
  Whoever may change it ticks its checklist without opening it.

### 6.6 An opportunity

A deal won wears the colour of done on its path: its last step is tinted and ringed green, its
words green. One that has products says `from products` beside its amount, at both widths.

Head strip: the disc and its percent (tooltip: the weighted amount); the close date with
`in 15 days` and a spark if an agent moved it; the owner's face; the amount at display size.
The filled button is at the path's end: the blocking need's act while one blocks (Send the
quote, which opens the email composer with the quote attached), otherwise Mark stage complete.

Beside the timeline: details (Forecast category, Type, Source, Created, the description, a plus
for Campaign); People, each with what they do in the deal (Decides, Evaluates, Pays). A
contact the deal's mail is with and its people do not name yet is offered there, never added
by itself: the dashed circle, the name, `In 4 mails here`, and Add, which opens in their own row what
they may do in the deal as chips; a press on one adds them with that part, their row lit
where it lands;
Products with prices; Quotes; Files. A deal that has products has one amount, and it is
their total: the head's figure follows every line, and is not typed while a line stands (the
server refuses one that is). A deal marked won on the quote its customer accepted takes that
quote's lines as its products, in the same act, so what was won is what was accepted.
Products are typed where they stand: a line its name and
total, under them the quantity and the discount as small boxes with the price between (at
rest on a computer a line reads as a receipt does, `1 × $39,800`, its boxes showing under the
pointer or the caret, and `% off` in a dashed outline always, where its discount goes; a
percent field's label says `(%)`); the
line's total and the card's Total follow every key, the undiscounted total struck above the
line's own; a box left saves it. The plus picks from the deal's price book (the standard one
until it has one) by name with its price, and last, a line typed by hand. A quote's Lines are
the same card. A quote's head has `Print or save as PDF`, plain, which opens its page; its "…"
copies the customer's link and says the day it stops working.

**A quote's page** is the customer's: the company's mark and name over one card that is the
document (its number, name, prepared and good-until days; whom it is for; the lines as a table,
on a phone each a row of name and total with `2 × $18,900 · −10%` under it; the totals, the
grand one ruled off; the terms), and one filled `Print or save as PDF` under it. Printed, the
button and the card's frame go, the lines' head repeats on each sheet and no row, the totals or
the head is cut between two. An expired link is the page's clock state with Contact us. A quote waiting for approval reads
`Q-0193 · 12% off`, "Waiting for (name) to approve", the approver's face and `Needs approval`
in Pending's amber; it cannot be sent until answered.

States: closing (the last step opens a popover: Won or Lost as two radios; Lost asks Reason,
Lost to (a lookup of competitors) and a note; either sets the Close date to today, said under it
with the day it said before, and changed there; the confirm is `Close as lost` or `Close as
won`); logging a call; writing an email with saved replies open; blocked (as above).

On a phone the pinned button is the call when a call is overdue (one tap dials), otherwise the
path's action. Beside the note field the first way to reach someone says whom it reaches
(`Call Dana`; on an account `Call`, as its head says, or beside its main contact's call `Main
line`, both read aloud as `Call Brightwater Hotel Group`, with the note field then saying only
`Note` so all three fit whole);
the envelope beside it needs no second name. The
stage card's stage, pressed to move it, wears a soft outline as the owner's chip does.

### 6.7 A lead

Head: tile, name, title and company; call and mail as two round buttons; the score in words
(`Hot`, then `scores 82`; Hot from 70, Warm from 40, Cold under) with what earned it in the
tooltip; the owner's face. The path is New, Working, Nurturing, Unqualified (Converted once it is). Its
filled button follows section 1's order: the overdue call if there is one, otherwise Convert. A possible match (an account on the same domain) is a card
beside the composer, above the fields on a phone. Fields: Company, Industry, City, Source,
Phone, Email, each with its word.

- **Convert** is a dialog in three parts down a rail: Account (the match, a new one, or
  another by search), Contact (new, or an existing match), Opportunity (a switch; Name, Amount
  and Close, each labelled). Convert is filled; nothing else is.
- **Ending it**: the last step's popover asks only the Reason (Junk, No budget, Wrong person,
  Went elsewhere) and has `Mark unqualified`. One option is never drawn as a choice. Converted is not offered there; it is
  the Convert button.

On a phone the pinned bar is the note field, mail, and the same filled act as on a computer;
while a mail is being written in the page (a reply in its thread), the bar is gone: Send is the
filled button, and nothing lies over it.

Converted, the dialog is the records the lead went to, as tall as they are and no taller, each landing in turn: one that was
made carries the green tick; one that was already here (the account its domain named) was
joined, not made, and says so: `Existing account`, with the link in grey where the tick
would be.

Needs: the lead, its score with reasons, possible matching accounts and contacts with why
they match, and for Convert the server's answer with the three records it made.

### 6.8 An account

The hub. Head: tile, name, a quiet line (industry, city, customer since); then
`$48,500 open` behind the opportunity tile and `1 open case` behind the case tile (each a link
to those), the plan behind the shield, the owner's face, and Call with its word where it has a
number, `Main line` while a call to one of its people stands beside it. The head's filled button is the act
of the most pressing task across the account (Call and the first name), absent when nothing is
due. Body: the composer; one timeline across all of the account's records, each item with the
record it belongs to (a case shows its status and owner; a won deal its stage mark and
amount): the mail, calls, notes and meetings of its people and its opportunities with its own,
as Salesforce's Activity History rolls them up, and `This account only` among the kinds shows its
own alone. Beside it: People (name, title, mail and call buttons, in the order of their names so each stays where it was; with nobody, `No contacts yet` and Add contact), Opportunities (stage mark and
name, amount), Cases (status). An account has no path.

Needs: the account; sums of open opportunities and count of open cases; its plan; contacts;
opportunities; cases; the merged timeline; the most pressing open task.

Its domains stand as chips in its details card, a globe each, with a plus and an (i) for what
reads them. Its **family** is a card after its cases: the tree from the top account, each a
row with the account tile, indented under its parent with an elbow of rule, the one shown
bold in the accent and the rest one press away; its head has the count and the family's open
pipeline. People from other accounts (a person tied to it in a role) is its own card, each
with their roles; on the contact, the same ties are Other accounts.

### 6.9 A contact

The same frame as an account without the sums: head with tile, name, title and the account as
a link; mail as a round button and Call (the first name) filled, whenever the person has a phone and
nothing is more pressing; the owner's face. Timeline of everything with this
person. Beside it: fields (Phone, Email, Address), the opportunities they have a part in with
that part, and their cases. On a phone Call is pinned.

### 6.10 A case

One screen; only the conversation scrolls, and it opens at the newest whole message. It starts
under the head and the dock follows its last message, so a short one leaves no empty band; a
long one fills the column with the dock in view. Nothing stands cut at the top edge and nothing
is left empty under the head: the last messages that fit whole start under a pill that says how
many are above them (`2 earlier`) and brings them into view, and the room they do not fill is
under the last of them, where the dock closes up over it (on a phone, whose dock stays on its
bar, it is between them and the dock, as in a short conversation). Read back from the newest,
everything shows, and what runs on above or below fades at the edge. What the server
has not sent yet comes a page at a time under an "Earlier" pill. A case is New only while nobody
has it and nobody has answered: taken, given to someone, made by its owner or answered, it is
Open, and letting it go does not make it New again. (What a move brings across keeps the status
its own system gave it until someone here touches it.)

- **Head**: back to the view the agent came from (Mine, Unassigned), and at the right Previous
  and Next around the case's place (`3 of 12`) and one quiet "?" that lists the keys. Then the
  case tile, the subject at display size, and "…" at its right. Under the subject, **one line,
  each mark beside its word**: the number; the status (a pill that opens the others), with
  `Reopened` beside it, never inside it, while a solved case the customer wrote to again waits
  for its answer; the priority's mark and its word (`Urgent`, `High`, `Low`, and `Normal` with no mark where it
  may be changed), which pressed opens the others as the status does, each level saying under its
  name what it would do to the promises (`Reply in 2h 10m`, or in red `Reply due 30m after it came
  in, so late now`), asked of the server and written nowhere, and a level that promises just what the
  one before it does says `Same as Normal`, never the same time twice; whose it is, the face, the name and
  the team in words (`Luis Ortega · Tier 1`, or the team's square and name while nobody has it),
  with the chevron the status and priority have, pressed to hand over, with **Take** beside
  it on any case that is not the agent's own (taken from its team's queue it is theirs at once,
  with Undo in the toast; taken a moment sooner by someone else, the toast names them); then
  **the skills it needs**, each a rosette chip, which pressed open the skills as ticks, saved as
  they are pressed (`+ Skills` while it needs none and skills exist), and while nobody has it and
  routing found nobody who could take it, what it waits for in amber words (`Waits for Spanish`,
  `Everyone is full`); and **its promises, each once**: the reply's and
  the solution's while both run, the one that presses most first, `Reply in 25m` with the ring,
  `Solve: 8h of open hours left` where the promise counts open hours only, the same words with `· paused` and two bars while they are stopped (said once then), the late mark with `Solve
  late by 20m`, or once nothing presses `Replied in 14m`. The promises are one press: they open the response time that set them, its name, the
  business hours it counts by their name, their time zone and the time there now (`Europe · Central European Time · 4:05 PM there`), a pick of
  the others where they are the case's own and the person may change it (`Its team’s` gives it its team's again), each promise's
  length and the moment it counts from, what each has left and when it runs out by the wall (`6h left, due tomorrow · 1:40 PM`), in the zone
  every screen keeps, said once where the hours' zone is another, and the marks' key. A priority picked that makes the case late at once says why in a toast. A promise stands here and nowhere
  else, at every width, where it is seen before anything is read. What is left, and what is
  late, is the time the promise counts, running or stopped: the figure never jumps as the case
  waits on the customer or is opened again, and a night or a weekend never makes it later. Only a
  promise that counts every hour says `Reply in 25m`, since only there is the wall's clock the same. Late is late by whichever clock says so first, the server's
  counted time (which the bell is told by) or the wall's since it was read: the head never says
  there is time left on a promise the bell says was missed, and the bell dates a breach the
  moment the promise ran out (a warning, the moment it came that close), however late the tick
  noticed. Nothing in the head is told only by a
  mark or a hover: a phone has neither.
- **The conversation**, oldest first, under a line for each day; where the first message shown
  under `2 earlier` has its day's line out of sight above it, that line stands at the top with the
  pill beside its name, so no message wears a time without its day. Three kinds, told apart by
  shape, ground and place, never by a word: the customer left in a white bubble; us right in
  the accent's wash; an internal note the full width on amber paper with a dashed edge and a
  lock. Each stands beside **the face of who wrote it, at the outer edge**: theirs at the left,
  ours at the right, so who spoke last reads from the edges. A message is at most 70% wide.
  Over each: who and when, how it came, its mark with its words (`by mail`, `on their page`,
  `by phone`), and the status the act
  set, only where it changed there (`→ Pending`; on the customer's, what their writing did:
  `Solved → Open`), said by one message even when two share the moment. A picture is shown
  where it arrived, inside the words it came with; any other file is its mark, name and size
  under them. What a mail quotes is folded behind "…". A hand-over, a change of priority, a
  merge and a rating (`Rated Good`, with the customer's words) are each one centred quiet
  line (a case given to a team, nobody on it yet, is one line, the team's); so is what routing
  did, by the rosette: `Needs Spanish: Written in Spanish` (the rule that gave it), `Luis added
  Ice machines`, `No longer needs Spanish`, `Waits in Tier 1 for Spanish`, `Stopped waiting for
  French`, and `Given to Kai Wen once they could take it`. A case taken by phone starts with what the customer said (its description), on their
  side. Each of the customer's messages has a quiet "…" at the end of its line (none while the
  case holds only one of theirs), whose menu stands beside the message, never over it:
  `Split into a new case`. Where a split took one, a centred line with the scissors stands in
  its place, `Moved to #532`, a link; the split itself is a line when it happened, `Split into
  #532 by you`; and the case it made begins with `Split from #529 by Luis`, its time beside it.
- **How a reply reaches the customer** is said once, in the dock, before it is sent, on one line
  under Send that names it for this case: `Mailed to rosa@tidewater.example, from
  support@alderwoodkitchen.example`; or `Not mailed:` and why (`a practice mailbox mails nobody`,
  `no mailbox is connected`, `they have no address`), then `Rosa reads it on their page`, a link to
  that page, with an (i) for what a practice mailbox is or what makes mail go: that no mail goes
  out is a consequence, so it is said in the words, not behind them.
  A reply goes back the way its case came, so a case is answered one way. Under a reply it is
  said only when it is news: three pulsing dots and `Sending`; the late mark with `Not
  delivered` or `Bounced`, each with its next step in words on the reply itself, `Try again`
  and `Check the address`; the way it went, where that is not how replies go now; and, under
  the last reply only, `Mailed` once its mail went, the answer to "did it go out?". A practice
  mailbox's mail reaches nobody, so a reply through one is never `Mailed`, `Not delivered` or
  `Bounced`, whatever became of it.
- **The dock's top edge** says who waits and who else is here. When the customer's words are
  the last (by whose they are, never by their times), their face and `waiting 2h 14m` stand at
  its start on a hairline that runs to the far corner; when we spoke last there is nothing.
  From an earlier day it says since when, `waiting since Dec 4`: a night or a weekend is not
  time the promise counts, and `2d 18h` beside `Reply late by 30m` would read as a quarrel.
  On a case nobody has, its end says `Answering takes it`: what Send will do beyond sending,
  where the answer is written. Otherwise, at its end, faces and "Kai is looking too"; while someone writes, three pulsing dots and "Kai
  is writing a note". When it is a reply, since two replies may cross, the line becomes an
  amber strip across the dock's top, never a modal: their face, "Kai is replying to this
  customer too" and `Leave it to Kai`, which gives them the case and keeps this draft on the
  device. What someone else sends arrives as it happens, tinted for a moment, and never touches
  what is being typed; scrolled away from the end, a "New message" pill says so.
- **The reply dock**, at the foot: Reply or Note (Reply first); To with the customer's chip,
  and Cc, typed as chips; the text; a saved reply in use as a chip that shows what it will set
  beside what the case has now (`Priority Normal → High`, `Tag Field service`), applied only on
  Send and taken off with its ×; files to send; then a row Send never leaves: the tools at its
  start, in words on a computer (`Saved replies`, `Articles`, and the clip, which attaches; in
  a column a phone's width wide, and on a phone, their marks alone), and
  at its end **the status it submits as and the act**. The statuses stand in words, each one
  press away (Open, Pending, On hold, Solved), the chosen one as its pill, with what the case
  is now before them, `New →`, when the send will move it; why this one is offered is their
  title (the case stays as it is, answering a new case takes it and opens it, or the saved
  reply sets it). The act is **Send and go to #531** with its key, naming the next case of the
  view it goes on to, and quietly beside it `Send and stay`; with no view to go on to, **Send**; a note stays on its case, `Add note`, with `Add note and go to #531` the quiet one. It is the view's filled
  button, and stays so with nothing written: pressed then, it says what is missing where the
  words go and puts the caret there. As the dock narrows Send gives up its key, and narrower
  still the statuses take the row above, whole: they are never folded behind a press where
  there is room for them. Only a phone folds them: there the status is the second half of
  Send, its pill drawn as the Changed mark, and a tap opens the others over the line that says
  why this one is offered. A note turns the whole dock to the amber dashed paper. What is typed is kept on the
  device until it is sent; sending is one act and cannot go twice; answering a case nobody has
  takes it. R and N put the caret in the box at once, so nothing typed after them is lost.
- Menus hang over the dock, never on it. **Saved replies**: a search field, then each with
  whose it is (a face, a team's square, everyone) and what it sets; a pencil on those the
  person may change; and "New saved reply" (with words in the box, "Save what is written as a
  reply"). One is written in a dialog: its name, its words with the case's own (First name,
  Case number) as chips put in from a row under them, what it sets (Priority, Type, Reason, a
  tag, a team) and, for an Admin, whose it is. Words typed in braces (`{first name}`) are no
  chip: in amber under the words, `“{first name}” reaches the customer as typed`, with the one
  it most likely meant a press away (`Use First name instead`); Save, once, holds and says the next
  press keeps them as typed. **Articles**: suggested from the case's subject
  before anything is typed; a press on a public one puts in its title and link, and `As text`
  beside it its words; an internal one goes in as its words only.
- **Beside it**, first and in amber while there are any, `Possible duplicates`: the customer's
  other open cases with a word of the subject in common, each with Merge, which opens the merge
  with that case picked (none of them is listed again under their other cases; on a phone the
  Customer tab counts them in amber). Then, quietly:
  the customer (face, name, title or address, mail and call), their
  account with its industry and town, this case's rating with what they wrote, and `4 of 5
  good` over their last ratings; their other cases with status, each a press away and dated
  with its word, the same date the ratings give it (`Solved Nov 3`, else `Opened Dec 7`); then what
  the case is, a row a field that holds something and, under them, what is empty and may be
  filled as `+ Type`, `+ Reason`, `+ Parent case`, each one press, with Tag, File and All
  fields in one line under those; open opportunities (the amount only if the viewer's role may
  see it, otherwise the Hidden mark) and files. What there is none of is not said: no "not
  rated yet", no "first case" (a reader may simply not see the others).

States: hand over (titled `Hand over to`: a team, then a person or nobody yet, each under its
label, and a note for them on the amber paper notes are on, dashed with the caret in it too,
`Note for Kai · only your team sees this`; `Hand over` filled, Send plain; it hangs under the
head's "…" whichever asked for it, the owner's name or the menu, so it lies over the customer
beside and never over the conversation; handed over, it is held for a toast's moment that says
who has it now (`Kai Wen · Tier 2 has #529 now`) with Undo, while the conversation already shows
its line (`You gave it to Tier 2`) and its note, and the queue's Mine no longer counts or lists it, and from a view the agent goes on to
its next case as Send does, the next one's bar leading back while the case is still theirs to
read; given to a team the agent is not in, it is no longer theirs to read, and coming back to it
says who has it, once, and `It’s no longer yours to see`; Enter on a team or a person goes on to the
note, and only Hand over sends; with a team picked, nobody yet reads `Anyone in Tier 2`, and picking a team hands it to the team:
the person goes back to nobody yet, and the note is `Note for Tier 2`; Escape in the person's list
leaves only that list; over Hand over, one quiet line says whether the agent will still see the
case, `You’ll still see it, and find it by its number` where every case in support is readable,
or `Once it’s theirs, you won’t see it`); the "…" menu (Hand over,
Follow, Merge, Link to a parent case, Their page, Edit, then Delete after a rule; on a phone
Take too, for a case someone else has); merge (the other case found by its number or words of its subject, the customer's
other cases offered first; then the picture: the case folded in, dashed, `Open → Closed`; an
arrow; the case that stays; each with a small bubble a message, what the customer said as a
case was taken by phone among them, those that move ringed, and the count under it the count
of what is drawn; "Keep the other one instead" and "Pick another case"; what the customer
writes to either lands on the one that stays; the one that stays keeps the higher priority,
said before (`#523 becomes Urgent, the higher of the two`) and after; two customers' cases are
said in amber where the agent looks, and the act is `Merge anyway`; it can't be undone); split
(a sheet, titled `Split into a new case` with the scissors: the subject, filled from the message's
own subject or its first words; `Messages it takes`, the customer's from that one on, each a
bubble of theirs with its first words and time, that one ticked, the case's first message saying
`Copied: it opened this case, so it stays here too`, and an (i) for what moving does; Team (the
case's) and Person (`Anyone in Tier 1` until one is picked), as the new case form gives them;
Priority as four chips, the case's chosen; Cancel, and **Split** filled, which with nothing ticked
says what is missing; Enter in the subject saves nothing. Split, the agent stays on the case,
which already shows its lines, and a toast says `Split into #532` with Undo, which puts every
message back and removes the new case while nobody has written on it, and otherwise says why it
stays); breached (the late mark in
the head, the one red on the screen); solved (the dock closes to one line: since when, and
Reopen; its status is the head's to say); read, not answered (handed to a team the agent is not
in, where they may still read it: one line where the dock was, `Tier 2 has it now: you can read it
and find it, not answer it`); merged (the line says into which case, as a link);
loading (the tile, a bar for the title and its line of marks, the tabs on a phone, bubbles, the
dock and the customer's card, each at its size, so nothing moves as the case comes); failed (the
alert, `The case didn’t load`, what to do if it keeps happening, and Try again, said once); gone
(not found, with the list).

What Send and next did is said on the case it was done to, as the next one opens: `Reply sent on
#524 · Pending`, `Note added to #530`, in a toast and, while the next case is open, in a quiet pill
in its bar that leads back to the case it was done to. A picture that draws after the case opened keeps the
newest message where it was, whole above the dock. A case with no customer says `Add a contact`
in the customer's card, which turns into a lookup in place: matches as they are typed, and last
`New contact “Rhea Lindqvist”`, which makes one from the name and the address the case came
from; the one picked or made is the customer, and brings their account. Edit, in "…", still
changes every field. The customer's last
ratings stand as `Their ratings` with `4 of 5 good`, which opens to each rated case, how it was
rated and what they wrote. The dock's way says what it means in words: `Practice mailbox · mails
nobody`, `Not mailed · they read it on their page`. A solved case's one line is `Solved 1:53 PM`,
then `Follow-up case` (a new case for the same customer, with this one as its parent) and
Reopen. Each saved reply in the menu says whom it is shared with in words (Everyone, `Tier 1
team`, Only you) before what it sets, `· sets Priority High`; one is written to set the status and a person as well as a
priority, type, reason, tag and team.

Keys, listed behind "? Shortcuts", over the page: R reply, N note, ⌘↵ send and on to the next, ⇧⌘↵ send
and stay, ⌃⌥ with O, P, H or S submit as Open, Pending, On hold or Solved, J and K next and
previous, T take, U back to the queue. A key used with nothing focused says, the first time in a
session, what it did and that Shortcuts lists the rest.

On a phone: back; then the tile, the subject and "…"; the same marks and words, wrapped: the
number, status and priority, then whose it is, then its promises; two tabs, Conversation and Customer, with the case's place at
their right. The dock is pinned above the bar: one line, the box and the one button, its halves
the status and the paper plane. Touched, it stays on the bar and grows upward into rows: Reply
or Note and the tools; who it is to and how it reaches them; the words; the saved reply's chip;
the button, in words. The head folds to the subject and the promise that presses most while it
is open, and the conversation keeps all the room above. On the Customer tab the dock is the note field and
Reply. Its tools stand glyph over name (`Saved replies`, `Articles`), as the bar's tabs do.

Needs: the case with its clocks (each: promised, due, stopped or not, how long it took, how
much counted time is left or over, met or breached); the conversation in pages, each reply
with how it was mailed and through which system; the status and owner changes between
messages; the customer's answers to "How did we do?"; who else is viewing or writing, live;
saved replies with what each sets on this case; articles; the customer's page and where a
reply would be mailed from; the customer, account, last ratings, other cases, open
opportunities (hidden fields left out); its place in the viewer's queue, the case before and
the next not yet worked on.

### 6.11 The case queue

The Cases tab. At its head, before the views, **whose queue**: a pill with the team's square and
name, or the people glyph and `All teams`, which opens a menu (a sheet on a phone): All teams,
then the person's own teams, then the rest that hold cases, each with its open cases as a count;
the choice narrows every view, its counts and Next case to that team's cases, and is remembered
for the person. Views with counts (Mine, Unassigned, My skills for someone who holds skills: the
cases nobody has yet whose every skill they hold; All open, At risk in amber: late on a promise,
or within four hours of it; Recently solved), then Held mail with its count while any waits; before the counts come the
views stand with a grey bar for each, Held mail among them where any waited the last time, and
the filled button's own shape holds its place. The cases stand **in bands by their clocks**, each
band one line with its name and count: `Late` (its count red), `Next 4 hours` (amber), `Later`,
and last the cases whose clocks are stopped, named by the statuses that stop them as the reply box names them (`Pending and On hold`), waiting longest first; a case
under no promise stands in `No time promised` before those. So the order explains itself. Over the
bands one line heads the columns in words, Subject, Customer, Status, Owner and Time left, with
the box that ticks every case shown in one press. Recently solved is one run, newest first, and
holds no case that was folded into another.

A case is a row of two lines. Line one: tick box; priority as a small tile so it reads at a
glance and names itself on hover (urgent ink with the mark in white, high on grey, low the
hollow mark alone), and **an urgent case has an ink edge down its row**, seen from the corner of
the eye; a blue dot and heavy words while the customer waits on us (told by whose the last words
are), lighter words once we answered; the subject with its number; the customer; the status;
whose it is, **the face and the name**, pressed to assign (Me, a team, a person), or a team's
square and name with **Take**: a face alone would ask a new agent to learn initials, and a
phone has no hover to tell them. Take makes it the person's at once with Undo in the toast, and
one someone took a moment sooner says so (`Kai Wen took it a moment ago.`); under the owner, in
amber, what a case routing could give nobody waits for (`Waits for Spanish`); and at the row's end the clock, saying which promise it is, in the time it counts as the case
says it: `Reply in 3h 20m` with the stopwatch, or `Solve: 13h left` where it counts open hours
only, amber within four hours by the wall, as its band and At risk are, so At risk counts exactly what
is drawn red or amber; the late mark with `Solve late by 35m`, counted in the
promise's own hours; two bars and `Solve: 8h left · paused` while it waits on the customer (on a phone,
the bars and the band say paused). While a promise that counts open hours runs on the screen, the
queue reads its clocks again each minute: those hours are the server's to know. Line two:
after its number, its skills, briefly: the first as a rosette chip and `+1` for the rest, all
of them in its title; **the last words said**, the face of who said them (the customer's, or the colleague's who
answered), the first of their words, never a note's, and when they were said, so a case is
weighed without opening it; and the account under the customer. Mine has no owner: every row
would be the same name. Recently solved shows when each was solved and, under it, how it was
rated. The row the keys act on is ringed whole and keeps its chips' fills. The filled button is
**Next case** with its key; beside it, plain, **New** makes a case in one press, since a call
that comes in while the queue is open should not cost two. Ticked rows raise the
dark bar: Take, Assign, Status, Priority, Saved reply (one saved reply sent on each, its words
filled in for each customer, after a line that says to how many and what it will set), and Merge
when two are ticked. The views end with `List views`, its glyph and words, which opens the list
every object has, over cases:
filters, columns, sort, Save and Save as new; each view saved stands as a tab after the queue's
own, opening that list. A view ends with one
quiet line that says what it held: `All caught up after these`, `Every other case has someone`,
`No other case is open`, `Nothing else is late, or within four hours of it`, `Solved in the last
7 days`.

The priority column is headed by its glyph. Under the view's last line, one quiet line says what
the marks mean, in plain words: the three priorities (urgent a dark tile with its row's dark edge
drawn beside it, high a grey one, low an outlined one, told apart at a phone's size), the dot
(`The customer wrote last`), the stopwatch (`Time left on the promise, in the hours it counts`) and an amber one (`Due
within 4 hours`), and the two bars (`Paused: Pending and On hold`). With nothing unassigned, Unassigned says that a case with another team waits for that team, with All open beside it; a case taken from a view other than Mine leaves a line over the view, `#530 is yours now, in Mine`, with Open it. A queue that did not load
says what to do if it keeps happening beside Try again, and says Try again once. A change
to many at once is undone from its toast.

Keys, listed behind one quiet "? Shortcuts" and printed nowhere else: J and K (or the arrows) walk the
rows, ↵ opens, ⇧↵ opens the first, R and N open it to reply or to write a note, T takes, X
ticks, ⌃⌥ with O, P, H or S sets the status, and a number for each tab changes view.

Held mail is each a card: who sent it, to which address and when; its subject, and beside it in
quiet words why it waits (Automatic reply, Blocked sender, Our own mail come back, Too many at
once); its first lines; and in one row at every width Make it a case, Delete, and apart at the
end, Block the sender (which deletes it too).

On a phone: the bands as lines; three-line rows (priority, the dot, the subject and the clock;
the last words by their face, and when; then customer and account, the status, the owner's face
and first name, or Take), an urgent one with its ink edge; **Next case** in words, a filled bar
across the foot on a strip of the page's own ground, so rows pass under an edge and no row's
Take is ever under a button; a new case is the bar's +. The tabs scroll under a fade at each
edge and rest with a tab at the strip's start, so no count stands at the edge without its name.

Needs: the view's cases with clock (when it runs out, the counted time left or over, the
promise's length), owner, status, and the last thing the customer and the company said to each
other (its first words, who of the company wrote it, when); counts for every view; held mail;
live changes.

### 6.12 A new record

A dialog (a sheet on a phone) with the object's tile and "New contact". A person being made
(a lead, a contact) is drawn in the head as they will be: their face, the dashed circle until
they have a name, and under the title who they are so far. A person needs a name or an email,
either: the head says so once, with the Required mark (`* A name or an email`), where the name
will stand; no field carries an asterisk for it, and saved with neither the form says `Add a
name or an email.` under the first name. Fields are labelled
above, two columns on a computer. Errors are counted in the header (`1 to fix`, the late mark)
and each is said under its field in red with the fix ("Add the ending, like .com"). A possible
duplicate is said under the field that revealed it, in amber, with Open ("A (name) is already at (account). Open"); it warns and does not block. A lookup shows
matches with a quiet line each, and last "New account" with what was typed. "Address, notes
and more" folds the rest. Cancel, Save and new, Save, filled once something is written: before that nothing on the form would work, and nothing is filled. A new case is often written
while its customer is on the phone: there Enter goes on to the next field, or picks in a list,
and only Save saves (so on every form of the desk: a saved reply's too, where Escape in one of its
lists leaves only the list). A new case asks how it came in, Origin, among its first fields,
`Phone` chosen, since one made by hand is mostly a customer on the phone. A new case asks whom it goes to, Team and Owner last among its
fields: the person making it until a team is picked, which gives it to the team with nobody on it
yet; a contact picked brings their account. Nothing a person can press moves as a field fills: a
dialog keeps its top and never gets shorter while it is open, moving up only as far as the window
makes it.

Needs: the object's layout (fields, which are required, picklist values); validation answers
per field; possible duplicates as the name and account are typed; lookup results.

### 6.13 Search, and going anywhere

Typing opens a panel under the field over a 30% scrim: **Go to** (objects, tabs, Setup's
pages, people at llocal), **Records**, then **Recent**, then "All results". On the desk (in
Service) cases lead the records, on the panel and the results page, so Enter opens the case.
What arrives is chosen from its top row, whatever was chosen before it came. The first row is
chosen and shows its one-line explanation and the Enter key. At a row's right are the other
names it answers to, with "+2" for the rest. On a phone the panel is the whole screen with
Cancel.

The results page lights More. A rail counts results by object. The top hit is a card with
its tile, name, a quiet line, and its sums by the rule (`$48,500 open`, `1 open case`). Groups
follow (Contacts, Opportunities, Cases, Email), each with "All 3". A result is drawn as its
own list draws it, its marks on shared edges across the row: a person leads with a face; a
deal has its stage mark, its amount as the block beside its figure and its close date, late
as the late mark; a case its priority as the mark before its number and its status, cases open
before closed and the most pressing first, so no open case waits behind "All". A match
is marked once a row, in the field that matched, with a soft tint. On a phone the words
searched for stand in a field at the top of the page, changed there, with the kinds as
chips under it. A field hidden from the viewer is neither
searched nor shown.

| Typed | Goes to |
|---|---|
| Users, Invite, Roles, Queues, Public Groups | **People at llocal**: add people and give them roles. It opens llocal, outside the CRM |
| Profiles, Permission Sets, User permissions, Sharing Rules, Role Hierarchy | Setup, **Access** |
| Record Types, Sales Processes, Support Processes, Path | Setup, **Pipelines** |
| Business Hours, Schedules, Multiple schedules, Holidays, Time zone | Setup, **Business hours** |
| Page Layouts | Object Manager, **Sections** |
| Compact Layouts, Search Layouts | Object Manager, **Columns** |
| Fields & Relationships, Custom Fields | Object Manager, **Fields** |
| Validation Rules | Object Manager, **Rules** |
| Assignment, Escalation and Workflow Rules, Process Builder, Flow Builder, Approval Processes | Setup, **Flows** |
| Macros, Quick Text, Canned responses | **Saved replies** |
| Email Templates | **Templates** |
| Tickets, Views, SLA, Follow-up, Side conversations, Suspended tickets | **Cases**, with one line saying what does it here |
| Satisfaction, CSAT | **Reports**, with its line |
| Triggers, Automations | Setup, **Flows** |
| Keyboard shortcuts | the queue, with Shortcuts open |
| Data Import Wizard, Data Loader | Setup, **Import** |
| Connected Apps, Email-to-Case | Setup, **Connections** |
| Master-Detail, Roll-Up Summary, Global Value Sets | Object Manager, **Fields** |
| Approval Processes | Flows, **Approvals** (each flow with an Ask step) |
| Queues, Login As, Territories | Setup, **Access** |
| Login History, Session Settings, Password Policies, Login IP Ranges, Single Sign-On | Setup, **People** (sign-in is llocal's) |
| Chatter | **Home** |
| Sandboxes, Change Sets | Setup, **Export** |

Where the thing a Salesforce word names is called or done differently here, or is not here,
the row says so in one line under it, in the person's language (`Record types: a pipeline,
with the fields a record on it shows, does this here`; `Chatter is not here as a feed: …`).
The words and their lines are one list in the server, `elsewhere` in `launcher.go`.

Needs: one search answering both lists as the person types (places and synonyms can be held in
the client); results grouped by object with counts and the matched field; recents.

### 6.14 A dashboard

Its name is a picker at body size, with its star and whom it is shared with; then the period, whose, refresh, a menu
(full screen, a copy, "Start everyone here" for an Admin) and Edit. Under them a grid of
tiles, each a gadget: a report drawn, a list, one's own records, what one watches, the activity, starred views or a
note; a third of the row, a half, two thirds or all of it, and one to four high. A tile is a
title, one figure, one picture and one line at its foot (a second figure with its words:
`Weighted $3,458,665`, `Converted 8%`, or how many records the first is of). A figure never
stands bare: money says itself, a count says of what (`425 leads`, `3 late`, `241 cases`).

- **The first tile**, when it is a line across the whole row, is the hero: the figure at
  display size with its target under it in words (`74% of a $8,250,000 quota`, whose quotas it
  adds up behind its (i)) and `+$203,862 ahead of pace` in green, `behind pace` in amber, or
  `On pace` in ink within a hundredth of the pace; beside it the line so far, the period's days
  to come left empty, and the pace dashed from nothing to the target, the word `pace` at its end.
  An average says so (`13d on average`): the average of every record, which its bars, each a
  group's, add up to only when weighted by their counts.
- **The period and whose** are the viewer's, kept in the address and never saved. The period
  is put on each tile's own date (a deal's close date, a case's day made) in place of the
  report's own; a tile whose report takes no period (the backlog, what is late now) ignores
  it. Whose is Everyone, Me, or a team; it narrows what the viewer may read and never widens
  it; for someone who sees only their own and their teams' records Everyone reads "All I can
  see". Each tile is asked for by itself, as the viewer: there is no "run as". Under each
  tile's title, in a quiet word, is what it counts over: `now`, `made this quarter`,
  `solved this quarter`, so two tiles that count differently never seem to disagree. It names
  the day the period is put on as the server chooses it: the report's own, else the first day
  the report is filtered by (`close date this quarter`), else the day its records were made.
- **A tile opens**: its title is its report; a bar, a part of a bar, a point or a ring's arc
  opens the records behind it as a list (a dialog, a sheet on a phone), headed by the group
  and its figure, with "Open the report".
- **Several figures over time** (first reply and time to solve) are plots side by side, each
  with its own scale and its own `2m slower than the week before`, amber, or `faster`, green.
  A length of time counted in business hours says `business hours` beside its name.
- **A stretch not over** (this week, this month) is drawn apart: a line's last step dashed
  and a column faded, each marked `so far`. Only two whole stretches side by side are
  compared; a stretch with nothing to work from (no case solved yet) has no point and reads
  `–`, never `0m`.
- **On a phone** each tile is shown once, in its order; the hero keeps its pace.
- **Edit**: the name is typed in place beside the period it opens with; each tile shows a grip, its
  title typed in place (empty: its report's name), Quota where its report sums deals' amounts
  (drawn against the quota of whose it is), its width as a word that a press changes, and a
  cross; a dashed tile opens the gallery, a picture of each gadget, chart and saved report. What a gadget asks for is
  asked on it. A tile is dragged by its grip onto the place it is to have, or moved there with the arrow keys, and
  sized by its corner the same two ways. Done is the filled button; Cancel leaves
  it as it was. A ready-made dashboard is an Admin's to arrange.
- **It keeps itself fresh**: a change made anywhere asks its tiles again, a few seconds later. **Full screen** is for a
  wall: dark in either look, the shell gone, the arrow keys going from one dashboard to the next, or each shown in turn.

States: **loading** keeps every title and draws the shape of what is coming (stub bars, a
faint line, a grey block where the number will be), never real text under a block; **a tile
over a hidden field** keeps its place: where the field only adds up (Amount on Pipeline by
stage), the records are still counted and drawn and the Hidden mark names the field left out;
where it decides which records or how they group, the tile shows only the mark; **a tile that failed** says "Didn't load" with Try again, plain,
and one **too slow** (the gauge) says so and leads; one that **reads a removed field** says
"A field it reads is gone" and leads to its report to narrow it, each alone; **nothing in
the period** is the words `Nothing this quarter` (`None late`, with the green tick, where the
tile counts what is overdue); empty ("Nothing on it yet", with the filled
Add a tile for someone who may change it).

On a phone: every tile in one column, each once, in its order (no row of figures over them: it
said the first tiles' figures twice). Refresh is left out. Edit folds
each tile to its title with up, down and remove: tiles are put in order, not dragged.

Needs: the dashboard's tiles in order, each with its report; per tile, asked alone, its
figures and groups for the period and whose, or `hidden` with the fields' names; for the
hero, the quota of the people it is of over the period.

### 6.15 A report

A report reads top to bottom as a sentence, a picture and a table.

- **The sentence**: `Opportunities of [Everyone] where [Stage Open] and [Close date this
  quarter] +`. Each filter is a chip whose body opens it to be changed and whose cross takes it
  off, as a list's do; whose is a chip that opens Everyone, Me, My teams, and the plus adds a
  filter the way a list does. A number compares in words: more than, less than, at least, at
  most, between or equals. Any field of the object is a filter, column or not: the picker lists
  the columns first, then every other field from A to Z, and Enter takes the first that matches
  the words typed, which stands lit.
- **The picture** is the chart its shape chose: one number where nothing is grouped; bars for
  one grouping; stacked bars where there is a field across (columns where the rows are days);
  a line over days; a ring for two to five parts of a whole, its shares adding to a hundred;
  a table where it has no figures. A funnel is offered only for a flow, a path's records
  counted by stage: each stage is drawn by how many got at least that far, with the share that
  went on from the stage before. The kinds stand under it as glyphs, the one drawn lit, the
  one its shape chose named so in its tooltip: another is one press away and is kept with the
  report. Offered where the shape has them: pairs for two like figures side by side, bands for days with a field across,
  a heat map for a table of counts, a calendar for a count by day, a road map for a date each. The name of the kind under the pointer or in focus, else of the one drawn, stands
  beside the glyphs. A running total says `so far` on the chart and in the table; no total is drawn over
  open stages beside won and lost ones. With several figures a switch above the chart says which is drawn.
- **The table**: a row a group, its count as the Count mark and each figure under its name;
  with a field across, a matrix, a column a value and the totals both ways. A group unfolds
  onto the groups inside it and then onto its records, with the report's own columns; a
  matrix's cell, like a bar, opens the records behind it. The foot says `582 opportunities`
  and the totals.
- **The builder** stands at the left on a computer. Records: the object as its tile, and one
  related object beside it (the record a lookup points at, the records that point here, or
  the time in each stage). Then four wells: **Rows** (two at most), **Across** (one),
  **Values** and **Show** (the table's columns). A field is dragged from the list under them
  into a well, which tints and takes it, or pressed for the same choices as words; a well's
  plus offers the fields it takes. A chip is dragged between wells or out; a day's chip says
  how it is cut (`by month`) and a figure's how it is added (`sum`), each a press to change.
  A number is summed, a tick becomes its share, a day its latest; a figure's menu also renames
  it. An empty well shows a dashed example of what goes in it (Stage, Owner). Under the wells,
  **Filters** (the sentence's chips, with the related object's fields offered after the
  object's own) and **Order** (by the group, either way, or by the figure, largest or smallest
  first). Business fields come before the system ones in the list. Every change redraws the
  picture at once from the newest 2,000 records, and the head then says so with "Count them
  all".
- **Its head**: the name, where it is kept (`Sales`, `Only you`, `Not saved`) and how many
  records. Save is plain until something changed, then filled; a report that is someone
  else's, or ready-made, is saved as a copy. Save asks its name, whom it is shared with and its folder. Beside it "Add to dashboard" and a menu: Export the figures, Export the
  records (CSV, the same rows), Send on a schedule, Save a copy, Delete.
- **Send on a schedule**: every day, week or month, at an hour, to people shown as faces. It
  says where it lands: "in each person's bell, with a link to the report. Mail follows once a
  mailbox is connected."

A new report starts with "What is it about?" and the objects as tiles; a press makes the
table of that object's records, ready to be grouped. Under them, **Ready drawn**: the reports the CRM works out itself
(pipeline over time as bands, left to close as a burndown against a dotted line with its steps, time to solve as dots
with their usual band and the unusual in amber). Each asks for what it needs in place of the wells, and is filtered,
saved, shared, sent and put on a dashboard as any other.

Where a record has several values of the field it is grouped by, it counts under each, the total once, and a line says so.

States: loading (the chart's bones and grey rows); failed (Try again, plain); too slow ("Too
much to draw quickly", with the filled Add a filter); nothing matches (said in the chart's
place, the filter there to take away); **a field is gone** (which one, and the filled "Remove
it from the report", which takes it out everywhere the report names it); **not yours to see**
(the refusal, and that an Admin can give the role access) and **decided by a hidden field**,
both without the builder, the sentence or Save. A hidden field that only adds up leaves the
figure out, names it with the Hidden mark, and draws the rest.

On a phone the report comes first: the sentence as a strip of chips, the chart, the table with
the count and one figure. The builder is behind Edit, a sheet of the same wells, filled by
their pluses; nothing is dragged.

Needs: the report's definition; its groups, figures and totals as the viewer may see them, of
the newest records while it is built; a page of the records behind any group; the same as CSV.

**Charts**, wherever one is drawn:

- They are the CRM's own, drawn at the width they have, so their words stay their size at 390
  pixels and at 1280.
- Blue is the data. A group with a meaning takes its colour: won and solved green, pending
  amber, lost and on hold grey, New the full blue beside Open's pale one. Parts with no
  meaning of their own are one blue from light to full, in their order. Red is only what is
  overdue. A report's small picture in the list is drawn in its object's own hue.
- Labels stand on the marks: a bar's name before it and its figure after, a column's total
  over it, a line's last point as a dot. A legend is kept for parts of a bar, as words with a
  swatch, under the chart.
- Hovering shows the figure beside the pointer; a press opens the records. Every mark is
  reached by the keyboard, and each chart has its figures as a table for a screen reader.

### 6.16 Setup home

An Admin's cockpit. First, what needs them now: a red-washed strip, a line a thing (a flow
that failed in the last day, work that gave up, a field whose index could not be made, a rule
that can no longer be read, storage nine tenths full, cases coming in with no real mailbox to answer them, whose button
connects one, possible duplicates waiting, whose button names the app it opens them in,
`Open Duplicates in Sales`), each with its sentence and the button
that goes to fix it; the first is the filled one. With nothing wrong it is one quiet line and
a green tick, `Nothing needs you`. Then tiles, each showing the real state of its section in
a shape. A tile's name is its link, and covers the tile.

| Tile | Shows |
|---|---|
| Object Manager | every object Object Manager lists as its mark (the six tiles, each named beside it; the others bare, custom ones in ink on grey), each a press to that object, a bare one under the pointer or in focus named where the count stands; then a dashed plus that makes one; `19 objects`, and `2 yours` when there are any |
| Flows | up to three flows, those on first, each its object's tile, its name (grey while it is off) and its last run's dot; `3 on`, then `1 failed in the last day` or how many are off; the last run as its row of dots, with its flow and when |
| Pipelines | each pipeline as its own shape: a column an open stage, as tall as what is in it now, its count on it; its name and `582 open` |
| Access | the five roles, each with the faces of who holds it |
| Storage | what is used at display size; `of 1 GB` and the bar only when the limit is one the company could come near (a hundredth of it used), amber from four fifths, red only once writes are refused; otherwise a bar of records against files |
| Lead scoring | the leads by score, a column every ten points, each in its band's blue, on a baseline with where Warm and Hot begin marked under it; `12 hot`, `48 warm`, `240 cold` |
| Forms | each form by name with its object's tile; `2 on your site` |
| Company | the week it works, a column a day with its hours filled; its name, currency and time zone |
| Business hours | each set by its name, under it its time zone (`Default · Mountain Time`) |
| Audit trail | the last three changes: who, by face and name, and what. The tile opens the trail; Erase a person is its own press |
| Recycle Bin | how many records, fields and objects wait to be restored |
| Duplicate rules | each rule a square with what it does as its glyph, and under them the same squares, small, with their words (`Asks a person`, `Merges by itself`); a square under the pointer names its rule where the count stands, and in its tooltip |
| Support mail | its link mark, joined once a real mailbox is, and `A mailbox is connected` or `No mailbox is connected yet`, `1 message held for you to look at` |

Home has no search box of its own: "Search or go to" finds every page of Setup by its name
and by the one Salesforce gives it (6.13). Under the tiles the CRM's mark, name and version
lead to About. A tile still being read draws the shape of what is coming; one that failed
says so and offers Try again. On a phone the tiles are two to a row, and those whose picture
is wide (Pipelines, Access, the audit trail, Flows with a run) take the row.

Needs: the objects; the flows with how many runs failed in the last day, and the last run;
whether work gave up; each pipeline's open count by stage; holders of each role; storage; the
spread of the leads' scores and where Warm and Hot begin; the forms; the company's hours; the
last changes; the counts of what is removed; the version.

### 6.17 Object Manager

Objects down the left under Core, Other and Yours, then "New object". An object's tabs are
Fields, Sections, Columns, Rules. A field is one row, read like a sentence: its type as its
tile, its label, then quietly its type and detail ("Picklist · 6 values", "Lookup · Account",
`custom` for one the company made, `leads only`); then its marks, each under its column's name,
which is how they need no legend: Required (the asterisk, with `from Proposal` when only from
a stage on), Unique (a tick), History (the history glyph), Hidden from (the struck eye and the
roles). Its API name shows on the row in hand, and pressed it copies it: `Copied` where it was
pressed, for two seconds, or `Not copied` where the browser refuses, the name beside it then selected to
copy by hand (in the field's drawer, beside `Copy`). The fields stand in the order of the record's
page, and a field is moved there by dragging its row, or with the arrow keys on its grip,
saved at once with Undo. A field being made shows as a tinted, dashed row with "not saved".

**Sections** are drawn as the page they will become: a section a card under its name, its
fields two to a row, each its label over where its value will stand. A field moves by drag,
by the arrow keys on its grip, or by "Move to"; a section's menu removes it, saying how many
fields leave the page; fields on no section wait in a dashed tray.

A formula or a rule's condition is written in one box. The server reads it as it is typed and
its sentence stands under the exact character it is about, which is underlined where it was
typed; a refusal after a value says what may come there. AND, OR and NOT are taken as words as
well as `&&`, `||` and `!`. Under a condition's box, while it has focus, is empty or is refused,
are the joins and the functions, a press each, and while it is empty one whole condition of the
object's own, `Like Amount > 1000 AND ISCHANGED(Stage)`; a value's box offers its functions
the same way. Once the box has been pressed, its help stays until the form it stands in closes:
leaving the box moves nothing under it, so a press aimed at the next thing lands there. A small cross clears the box. A rule's Beside says in words where its message
will show (`Shows beside Amount`, drawn small), and offers the fields its condition asks about
as chips. Help is there when wanted: from the box's first press, the fields that could go where
the caret is, narrowed by what is being typed, each a press to put it in.
A validation rule's condition, and a lead-scoring rule's, is first a sentence of chips: a
field, a test that suits its type (is, is not, is over, is empty, changed), a value, and more
lines joined by "and" or "or"; "Write a formula" opens the box for what words can't say, and
a formula too tangled for words opens there. Every chip of a line is the same pill with the
same chevron, and the line wraps as words do; never a stack of full-width controls. A list of
rules (validation or lead scoring) shows each as its sentence, and only the one being changed
opens into its chips. People see fields by their labels; an API name
or a path is only in a tooltip, and a formula comes back as its writer typed it: the box puts
a field in, and shows a saved one, as its label without spaces (`Budget * 0.8`, never
`budget__c * 0.8`). What a formula gives is said one way everywhere, by its type: `Gives
Money` under the box, `Formula · Money` on its row. A formula field's row says what it gives (`Formula · Money`), its
formula in the tooltip, and its preview is its value on a real record, or nothing. While a
condition can't be read, Save is plain and disabled, the bar says which rule, and the
sentence about it scrolls clear of the bar.

**New field** is a panel beside the table: the type (a picker; on a phone the eight common
ones as tiles, the other eleven behind "11 more", Master-detail among them), Label, Values with a swatch each (Enter goes to the
next value, making it), On the page (the record's sections drawn small, the new field a dashed
chip at the end of the first until another is picked), Required as
three segments (No, Always, From a stage, then the stage as a chip), "Who may see and change
it" as one row a role with three segments (Hidden, See, Change), each starting at what the
role may already do with the object and offering no more: a segment past it is absent, and the
row says why (`can’t change leads`); a role that cannot open the object is one grey line
(`Support can’t open leads`); a formula or roll-up is See at most, said once over the rows.
Admin's row is fixed and says `always`. Keep history, and how it will
look. A lookup being made asks what happens when the record it points at is deleted: `Keep
this, empty the link`, `Delete this too` (master-detail: it goes to the Recycle Bin with its
parent and comes back with it), `Don’t allow it`; the type Master-detail is a lookup with
Delete this too and Required set. A master-detail is named so on its panel, before it is saved
and after, and in the fields list (`Master-detail · Account`): a lookup always filled in that goes
with what it points at. Its delete rule is said, not offered, and Required stays Always, saying
why. A field that is there says its delete rule in words, and a lead's field says which field
Convert copies it to (`Convert copies it to the new opportunity’s Lead source`). After a Save the panel stays, and follows the field as the
server gives it back, so closing it says nothing was lost. Beside Add field, while it waits, the one thing still to give (`Give it a label`). A
picklist value that differs from another only in capitals or spaces says `Like Partner
Referral` beside it, and the save still keeps both. A key under the values says a square
colours one. Escape inside the panel closes the innermost thing; with typing in it, it asks
`Close without saving?` with Keep editing, and a second Escape keeps editing. Closing a panel
with typing in it by its cross, Cancel or the page behind keeps what was typed: the toast's
Undo opens it again as it was. The panel is not started again when the catalog is read again
(another tab, a flow), only for another field. A field its maker just made is offered on a
record at once (`+ Renewal date`), wherever on the page it landed, for a day, in that browser. A field worked out from one hidden from a role is hidden with it: its role reads
Hidden, `with Amount`, and Object Manager and Access say `Sales with Amount` too. Hiding a
formula or roll-up names, in amber under the role, the fields it is worked out from that the
role still sees (`Sales still sees Opportunity Products’ Total price and Unit price`), with
Hide them too, in the same save. See it as stands at the top of a field's panel: a role's chip
draws a real record as that role is given it, the field, what is worked out from it and what
it is worked out from, marking what a save would hide. Add field is filled. On a phone each field is one full-width row, New field is a round
button above the bar, and the sheet is two steps: type, then the form.

Needs: objects; an object's fields with type, detail, required rule, history and each role's
right; the layout sections and list columns; the pipelines' stages for "From a stage".

### 6.18 Access

A picture. A row an object, a column a role, and every cell the same four rising steps: solid
ink where the role may do the verb, an outline where it may not, and under them what they draw in
the legend's words (`see and create`, `everything`, `nothing`). The legend in the corner is
those four marks drawn at each fill with its word: see, create, change, delete. Beside a
cell's steps is **whose records** the role reaches: one person, its own (a record is reached
by its owner); two people, its teams' (a Manager reaches the records of everyone they share a
team with); no mark, every record. The mark carries its words, `their own` or `their teams’`. Where a role does less with a colleague's records than with its own, the cell says that half too under its mark (`others’: see`, a Manager's `outside their teams: nothing`), as the engine answers it, and its menu opens on both halves in a sentence; Whose offers Their own, See everyone’s and change only their own, and Everyone’s to change and delete too. Under the steps are the fields kept from the role where it
meets them: the struck eye and the field's name, or the name and `read-only`. A field hidden because what it is worked out from is hidden says so: `Expected revenue (with Amount)`. A record that
follows another (a contact, its account) says so beside its name. What belongs to a record (a
deal's quotes, products and contact roles; a campaign's members) has a row of its own, indented
under that record's, saying whose way it follows (`as their opportunity`): its cells draw what
the role may do with it, seen where the record is seen and changed where it is changed, and are
not buttons, since they change with the record's. Admin is one tinted column
headed "everything, always", every cell full, none a button, since it cannot be changed.
Every other cell is a button that opens the five levels, then whose records, then the fields
kept, each of which leads to its field.

Five roles, fixed: Admin, Manager, Sales, Support, Viewer. There is no hierarchy. **A Manager
manages the teams they are in**, so a sales manager and a support lead hold the same role over
different people; the Manager column is headed "of their teams" and shows each manager's face
followed by the squares of the teams they manage. Over every other role are the faces of who
holds it, each with their name, and each opens that person's page in People (6.18a). People,
at the top right, opens that page; it says, and links to, llocal, where people are added,
given roles and put in teams. Nothing here adds, invites or removes anyone or makes a team.
A line under the title says what a cell is and that a press changes it for the whole role.
A cell's tooltip says it in words (`see, create and change, their own records`); a manager's
team squares carry their team's name.

**See it as**, beside the title, reads the CRM as the server gives it to one role, through one of
the people who hold it (named with their face in the frame's head, so "their own" is theirs and
never the Admin's), or as someone given the role tomorrow when nobody holds it. It is
unmistakably a preview: the other columns step back, the role's keeps its width and is washed
blue, and under the picture a dashed, blue-washed frame headed `Preview` shows a real record's
page as that role is given it, laid out as that page is (its sections, two fields to a row, one
on a phone): a field kept from the role is the Hidden mark, one it may not change says
`read-only`, and only the acts the server allows on that very record (Edit, Delete) stand in
the head. A chip for each object
the role meets picks whose page, two more pick one of their own or a colleague’s (or say in words that a
colleague’s can’t be opened), and Leave ends it. A field kept from the role says the role sees nothing
of it, not even its name. Pressing See it as brings the preview into view and the button stays pressed
while it is open; the table's head, with the legend, stays at the top while the table is read. It is never a second copy of the picture.

Below: **teams that can own** records (a record can wait with a team until someone takes it),
each with its square, name and members, and a switch for Leads, for Cases and for Tasks.

On a phone it is one role at a time behind a strip of role chips, Admin among them, with
"See it as" under the list.

Needs: for each object and role the right (0 to 4) and whether it reaches every record; each
object's default (all or own) and what it follows; the fields kept from each role; who holds
each role; each manager's teams; teams with members and what they can own. Roles, people and
teams are read from llocal; only the rights are the CRM's own.

### 6.18a People

Everyone who may open the CRM, as llocal (or, run by oneself, the people file) gives them: a
row a person, their face, name and email, their roles as chips, their teams as squares, and
`Last here` with when, or `Not here yet` (the page's own minute call for due work notes a
visit). A box finds a person by a word of their name or their email. A line under the title
says where people, roles and teams come from and are changed, and the button at the right
leaves for llocal with the leaving arrow. A second line, with the lock, says sign-in is not
the CRM's: passwords, sessions, single sign-on, IP limits, login history and logging in as
someone are llocal's, with `Sign-in at llocal`; run by itself, the CRM has one person and one
password, set where it runs. "Search or go to" finds a colleague by name for an
Admin, and opens their page.

A person's page: their roles, teams and visit, then a sentence that says how to let them do
more (a second role at llocal: roles combine) and how to change a role for everyone (Access),
each with its button. Then what routing weighs of them: their skills as rosette chips, with
`Give skills` or `Change`, which opens the skills as ticks; and `Most open cases at once`, a
number box (`No limit` while blank) with how many they have open now, what it means behind its
(i), and `Away` where they are; on a phone each label stands over its value. Under it, what they may do with every object: the four steps, whose
records, the fields kept from every role they hold, and in words `see, every record · from
Viewer`, naming the role that gives it. On a phone a row is two lines.

### 6.19 Pipelines

Pipelines stand where record types would. An object switch (Opportunities, Cases); an (i)
beside the title holds the legend; New pipeline is filled. Each pipeline is a card: its name,
an On switch with its word, `Default` on the one new records start on, and a chip that says
which fields a record on it shows. Then the path itself, edited where it stands. A stage is a
shape on the track: its name, typed in place; how likely a deal there is, as the disc, which
opens a slider; and how many records are in it now (`159 open`, `537 won`). What a stage
counts as is its colour and its place, never a dropdown: open stages wear the accent's wash (in play),
the stages that end a record stand apart at the end, won green with its tick and lost hollow;
a case's statuses wear their own tones. Its forecast category is the band over it, named once
where it starts and running unbroken over the stages it covers, by the words sellers use:
Pipeline, Best case, Commit, Closed, Not forecast. What a stage needs before a record moves in hangs under it as on a record
(the blocks glyph stops the move; a dot only reminds; a press switches them), with a line of
guidance when there is one. Nothing stands under a stage that needs nothing. A small plus,
always shown, in the gap before every open stage and before the ends adds a stage there, and
covers nothing: the gaps between stages are wide enough to hold it, and a stage's "…" rests over
the end of its own shape, shown on hover, so its whole name keeps the room; stages move by drag or by the arrow keys
on a stage's grip; a stage's menu has what it counts as, its forecast category, Require a
field, guidance (a box that grows: its first line is what a record shows), Stalls after
`14 days quiet` for an open stage (a small box of days, opened where the menu was), Switch off
and Remove. A stage switched off is an outline tagged `Off`. A stage less likely than an open stage before it is allowed, and wears a quiet amber
down-arrow beside its disc whose tooltip says why. One
Save saves the object's pipelines. The stages share the row and wrap to a second before any
is clipped. On a phone the path runs down the page, a stage a row.

A case pipeline's clocks (the promised first reply and fix by priority and plan, and the
hours they run in) are not drawn yet.

Needs: an object's pipelines with stages (name, order, category, forecast category,
probability, how many records are in it), each stage's needs with kind, and the fields the
pipeline shows.

### 6.20 A flow, its runs, and an approval

**Flows, listed.** Under Flows are three pages, Flows, Log and Work, and a tab, Addresses, that
opens API and webhooks' Calls out (6.21b). A flow is a line:
its object's tile (grey while it is off), its name, what it does in one sentence, its last run
as its row of dots with how it ended and when, and a switch with its word, which shows what
the server answered and never a hope. The only red on the page is `2 failed in the last day`.
New flow is filled. Each line also draws the flow's shape, a tiny rail of its glyphs. Under
them the **ready-made** flows are things to switch on: each a card with its shape as a small
rail (the bolt, the fork, each step's glyph), what it will do in one sentence with its values
in chips (never a formula or a merge field: those are in the opened flow), what it still needs
(a team to hand records round, chosen there: the blue dashed chip in the sentence is itself the
picker), and Switch on. A card's sentence keeps to two lines: what its condition asks of the
change (`it is new or Amount changed`) only repeats when it starts, so it waits in the flow. A flow the company made can be
removed; a ready-made one is only switched off.

**A flow** is a picture of its tree on a rail, each step a sentence: When (the bolt, a dark
node), If (the fork; at its right `else stop`), Stop when (the block, added with `Stop when`
beside `Only if`), then its steps, each with its kind's glyph in the node and its number in
the corner: the number a run's dots, its trace and a failure's `Step 2` use. An **If** has
its steps indented under it, then `Else if` and `Else` on smaller nodes, each with its own; a
**For each** has the steps it does for every record. Each list ends in its own Add (`Add to If`,
`Add for each`). Values stand in chips, a `{{…}}` as the chip of what it is (`Who set it off`,
`What changed`, a field's label), people as faces, a team as its square; what is still to be
chosen is a blue dashed chip. A plain condition is said in words, any other as written.

One step is open at a time, ringed: its form stands in a panel beside the picture, which stays
in sight as the page moves; at 390 it opens in place. The form asks for what its kind needs, then
Only if. A condition is a field's by default; `Another kind of condition` adds Related records
(some, all or none of them, with filters), Whoever set it off, Files, and Two values.
`{ }` beside a text puts a value in. Steps move by drag and by the arrow keys on a grip.
Add a step opens the kinds in four groups: Records, People, Values, Ways and waits.

The head has the flow's name, typed in place, the On switch, the version that runs, when it
last ran, **how it acts** (`As an Admin`, `As Sales`, `As whoever set it off`: a press opens it, with
whether what it changes may start other flows), Try it and Save. A saved flow has two tabs, Flow and Log.

**The log**, a flow's own and every flow's (a page under Flows): newest first, each run
with its record, its row of dots and how it ended (Done, Nothing to do, Some errors, Failed, A loop,
Held back), opened into why it started, each step's sentence, a For each's records under it,
and how long it worked; between them, each change someone made to a flow. One picker narrows it.

- **Assign** to a team's members, on a case, asks how: **In turn** or **Fewest open**, a
  two-part switch, with an (i) that says only those who are here, hold every skill the case
  needs and are under their most open cases at once take part, and that with nobody the case
  waits in the team's queue. The To picker names the team with the way chosen (`Tier 1, fewest
  open`). Its sentence: `Assign it to Tier 1 in turn`, `Assign it to whoever
  in Tier 1 has fewest open`; a dry run says whom, or `Would leave it waiting in Tier 1 for Spanish`.
- **Tell** names whom (the owner, the owner's manager, a role, a team, a person, or nobody when
  it only posts to a channel), what to say, and, once they are joined in Connections, a Slack
  channel, a Teams channel and `Tell them in Slack too`; until then a link says where to join
  them. A private Slack channel is listed with the lock once the app is in it, and the picker
  says, where the person looks, that one shows there once the app is invited. The step keeps the
  channel's name and whether it is private as it was picked, so its sentence and the alert log
  name it even once Slack hides it from the app. Posting to Slack
  offers `Once per record` (Every time, an hour, a day, a week), and the sentence ends `at most
  once a day`. A ready-made Slack alert's card names its channel as the blue dashed chip, the
  picker itself, and says `Choose its channel first` until it has one. **Ask** may ask the owner's manager, and says under it that with none the run stops
  there and says so. **Enrol** picks a sequence switched on, on leads and contacts.
- **Wait** is For, Until (a date) or Until it holds (a condition, `at most` the time beside
  it), with `Count only open hours`: the case's business hours, or the company's.
- **Create a task** asks its subject (merge fields allowed), for whom (the record's owner,
  the owner's manager, which is a Manager sharing a team with them, a person, or a team's
  members in turn) and how many days on it is due, and says on the step that the task is tied
  to the record that started the flow (`tied to this opportunity`), where it shows.
- **If** opens on the formula box, as before, with `In words` under it: a line of chips (a
  field, a test that suits it, a value, and more lines joined by and or or) builds the same
  formula, and `Write a formula` goes back. Either way saves the same flow.
- A step ringed amber says beside it what it still needs (`Step 1 still needs …`); the
  ring's tooltip says the same.
- **Approvals**: when any flow asks for approval, the list has two chips, All and Approvals:
  every flow with an Ask step, which is what Salesforce calls an approval process.
- **How it starts** is a row of choices in sight, a press each: is made, changes, is made or
  changes, changes a field to a value, has a date coming or gone, comes in by a form, has an
  activity logged (its kinds as chips, Mail in, Mail out, Call, Meeting, Note, none being any;
  the words it says as chips typed in, whole words in any case; and `At least` so many `in
  days` on the account), on a case has a promise warn or break (which promise, and It breaks or
  It warns), is assigned, linked or unlinked, comes on a timetable (each hour, day, week or month, or a
  cron line), has its address called, and is run by hand, asking for what the flow needs first. Under them, `Runs for a record` (Each time, Once, Once a day,
  Once a week) and `Run by hand by` (Admins, always, then a chip for each other role); the When
  sentence ends `once a week per record` when it is not each time. A condition
  that only asks whether a picklist or a stage holds a value, on a flow that starts at every
  change, says in amber that it runs at every save while the value holds, with `Only when it
  changes to Negotiation`, which moves the test into how the flow starts.
- **Saved, then switched.** Save makes a new version, switched off: the version that runs goes
  on running. A band says `Version 3 is saved and not running`, lists what stops it running (a
  team that is gone, a step with nobody to ask) before the switch is tried, and holds the
  button that switches to it. While something stops it the switch is disabled with the reason.
  A step still waiting to be told something (a value, whom) is ringed amber and the band names
  it (`Step 4 still needs a value`, a press opens it); while one is, or while the server has
  marked anything, Save is not the filled button and Switch it on is not offered.
- **What the server says** stands where it is about: a step is outlined in red and opened, a
  condition's sentence is under the exact character, a value's beside its field.
- **Try it on** a record of the Admin's choice: under each step, what it would do (`Would give
  it to Sam Idowu, whose turn it was`), a step passed over in grey, one that would fail in
  red; under If, that nothing would run. Nothing is written, sent or asked.
- **Runs** are in the log: the record, when, the run's dots, and how it ended in words
  (Done; Failed; Stopped; the hourglass and the time left; the Ask glyph and `An answer`).
  Opened, a run says first why it started (`Mail came in, saying “cancel”.`, `Run by hand by Sam
  Idowu`, `The first reply’s promise broke.`, `Amount changed, by Ana Ortiz.`) and after its
  steps why it ended (`It ran to its last step.`, or `Stopped: its record met` and the Stop
  when in words, its step saying `Stopped here`). A failed run
  shows its step and sentence and the one button that fixes it: `Fix step 3`, which opens
  that step, when the flow itself is what is wrong. A rule that refuses a Set or Make step for a
  field the step leaves alone is the flow's fault, said in an Admin's words (`Step 2 needs
  Unqualified reason too`) with what the save was told under it; Try again stays plain, since a
  record put right lets it through. A version that can no longer run disables Try again with the
  reason. Otherwise the way to the record, with Try again plain. Setup home's strip says the
  same sentence and offers `Fix step 2`. A run that waits says for what and
  since when. A run opens to its steps: one line for each of the flow's steps, numbered as the
rail is, with what it did (an Ask and its answer on one line), a step passed over in grey
(`Skipped: only if declined`), one never reached saying so. No millisecond times.

**Work**, titled Work, says whether the CRM runs by itself yet (llocal's schedule on one side,
the CRM on the other, each end named in a word under it, the Connection mark between them:
green joined, grey dotted not yet), when it last ran and, while it runs by itself, when it runs
next; how many pieces of work are due now, later and gave up, each a link to its list; what gave
up with its error in plain words and Retry; and what waits, a line a kind of work with how many,
when it last ran and when it runs next (or `Due now`). A field that can't be made unique says so with the value the
records share and the records as chips (`Couldn't make Tax ID unique: 2 accounts share 77`).
How the schedule works, and what happens before the app is live, is behind the (i). Run now
is filled while something is due.

**Addresses** (now Calls out, 6.21b) are what a flow's Call step may call: a name and a web address, with its last
call as the Connection mark (green worked, broken failed, dotted not called yet) and `Used by 2
flows`. An address's secret is shown once, when it is made, with Copy as the filled button, and
never again; while it is shown the list stands aside. A long web address keeps its line, cut
with an ellipsis, whole in its tooltip. Removing one asks first, and says how many flows' steps will fail. An address the
server refuses is ringed with its sentence under it, and Save address stands back until it
changes.

**An Ask holds the change that set its flow off.** When a change would start a flow whose
first act is an Ask (only its conditions come before it, tested on the record as the change
would leave it), the change is not made: the person who made it is told `Sent to Tom
Lindqvist to approve`, the record keeps its values and shows the change waiting (old struck,
new beside it), and the rail says `Holds the change until answered`. Approve makes the change
as its asker, every rule checked again then (a change no longer allowed is not made, and both
are told why); decline leaves the record as it was. The approver's own change is made, and the
timeline says it was theirs. A flow a new record starts keeps the record, which waits.

**Run a flow** is a line of a record's menu (a case's too) and a button on a list's bulk bar
(in More on a phone; held back past 250): a menu of the flows switched on that the person may
run by hand there, each a press, said in a toast after (`Warm them up started on it`, or why
not: its If unmet, run as often as it may, waiting for an approval, not theirs to change; on a
list how many started and how many were left out). With none, the menu says so, and an Admin
has the way to Flows.

**An approval is a flow with an Ask step.** What the approver sees on Home and on the record:
who asks, the record, what is asked in the asker's flow's words, a note, Decline and Approve
(filled; Home's own button stands back). At the top of the bell it is one line, never the card
again: the asker's face, `Sam asks: Bar refrigeration → Closed Won`, Decline and Approve. On the record, everyone who may
read it sees amber: your-turn's blue circle on the approver, `Waiting for (name) to approve
since 9:12 AM`, `Needs approval`, and that it can't be changed until they answer; the server
refuses a change with that sentence. The approver sees the card there instead. While a record
waits, its own filled button stands back. The answer is a line on the timeline: Approved or
Declined, the note, and who.

On a phone: Steps and Runs are two tabs; a step's chevron is pinned at its top right; `else`
drops to its own line.

Needs: the flows with how each last ended; a flow's versions with what stops each running; a
dry run of an unsaved flow on a record; its runs with each step's outcome, the failure's
sentence, whether it can be tried again and why not; what is due and what gave up; the
addresses; people, teams, roles, email templates and forms to pick from; the approvals asked
of the viewer, and the one a record waits for.

### 6.21 Connections, and Bring your agent

Connections lists what the CRM is joined to: email and calendar (Google or Microsoft 365), the
support inbox (the address whose mail becomes cases), chat (Slack or Teams), meetings (Zoom),
each with its link mark and what it is joined to. Bring your agent is the way to join them and
to move in, by the person's own AI agent or by hand (a two-part switch at the title).

- **Before**: first the line to paste into the agent, with Copy (filled), and three promises
  with the shield: Stops at every sign-in, Never reads a secret, Says what it will change
  first. Then two pictures side by side: **a password never passes through the agent** (row
  one: your face, a field of dots, a solid line into the CRM, "You type the password here";
  row two: the agent, a pointer, a dashed line into the CRM, "Your agent presses the buttons",
  and the Hidden mark with "and never sees it"), and the small picture of the move. Then
  **what comes across**: each object as its tile with its name (and its count once known),
  what rides with each record (owners, history, files, your own fields), the way (Trial run,
  Move, Check) and a link to what maps to what.
- **Working**: the picture with the pile faded and ticked, the joined services green, the one
  waiting blue and dashed, and your face on the agent. "Your turn" and where the agent waits.
  Then every step as a row with its state: done (a green tick), yours (your blue circle and
  the filled button that takes you there, Open Slack), not yet (a small grey dot). Your data
  links to the move with `13 to check`. Then what came across, a bar an object with its count.

Needs: the skill's address for this space; each step's state and what it waits on; the move's
counts by object; the agent's stream of progress, live.

**Connections as built** (`/setup/connections`, a tab of Setup). Each system is a card: the
Connection mark, its name and what it is (`Mail and calendar`), its state at the right in the
contract's colours (`Working` green with a tick; your blue circle and `Test it` while it waits
for the Admin; the late mark and `Failing`; `Not set up` at rest), then what it is joined to
(`Tested as maya@… Dec 5`, `3 mailboxes`) and its acts: Test (put away while its own path is open,
where the path's Test is the one), and Set up (filled on the first card while nothing is set up)
or How it is set up. A failure always says why, in the provider's words, under what could not be
read (`Couldn’t read mail Nov 8 to Nov 15`, then `Google had a problem on its side: Backend
Error.`), beside the one act that puts it right: Try again, Connect again, or for Slack and Zoom
Paste them again (filled). A plan that lacks something is not a failure: it is an amber line on
a card that is Working. Google, Microsoft 365 and the Support inbox
come first, then Slack (`Messages and /crm`), Zoom (`Meetings`) and Microsoft Teams (`Cards in
channels`), each the same card. Setting up the company's own app is a
path of steps down the page, each with its state (a green tick, your circle on the one that is
yours now, a grey dot). Google's says first whom the app is for, `Me alone, on gmail.com` or `A
company`, and its first step follows: one person with a gmail.com address is offered Google's
Personal type, which never ends. With one person in the CRM there is no Test: connecting their
mailbox is it, so they sign in once. Step one shows exactly what to enter at
the provider, each value one press to copy: the app's name, the return address, every
permission (and Copy all). Then Google's client file is dropped or chosen (a file that is not
one is refused in the server's words); Microsoft's two IDs are typed and the certificate
downloaded to upload there, so no secret crosses. Then Test, which leaves for the provider and
comes back; then Connect my mailbox. The Support inbox lists each support address with the team its cases go to, each leading to
Support mail; its one act is Connect a support mailbox, which asks the team first, then where
it signs in. Under the cards: every connected mailbox with its mark,
whose it is, how many threads it keeps, when it was last checked, a first sync's share bar, what was
granted as plain words, each stretch that failed with Try again, and Disconnect; then how mail
is kept, four choices changed in place. **With no key** (the CRM cannot seal a secret) the page
is not an error: one card with the lock says nothing can be connected until the CRM has its
key, what to run when running it oneself (one press to copy), and every Set up waits, disabled,
with that reason.

Slack and Zoom take the same path, but nothing leaves for the provider: Slack's first step is
its manifest, shown short with Copy (filled) and the request address; Zoom's is the app's name
and every permission. Then what the app gave back is pasted: Slack's Bot User OAuth Token and
Signing Secret, Zoom's Account ID, Client ID and Client Secret. A secret's field is masked,
empties once saved and says `Kept, sealed` from then on: it is never shown again. Test asks the
app who it is there; the card then says `Tested as`, what was granted as plain words (`Post
messages`, `Who came`), a failed stretch of meetings with Try again, and the path's last step
has Disconnect. Said first, as Google's gmail.com is: that a CRM asleep can miss Slack's three
seconds (the (i) says what keeps it awake), and that who came needs Zoom Pro. Every field a
provider's console asks for is named in its order (Google's Get started: app information,
audience, contact information, agreeing to its policy; Zoom's Information page), and Zoom's
permissions stand beside Zoom's own name for each, which its Add Scopes searches by. Teams is no
app: its path, with Open Teams, is the workflow to make in the channel and its link pasted with
a name (the link masked), then each channel as a row with how many flows post there, Test (a
card posted there) and Remove.

**Slack's conversations** (on Slack's card, once it is tested). An app made before the CRM read
conversations is Working with an amber line, `Update the app to read conversations`, and the
three steps in sight: copy the manifest (filled), paste it at Slack's App Manifest and Save,
Reinstall and Allow; then Test. Once it lacks nothing, each conversation the app is in is a row:
its kind's glyph (shared with another company, a group message, the company's own), its name
with the lock when private, who is outside in it, the account it lands on as its tile and name
with why in a word (`by domain`, `by hand`) or `Not read` at rest, and how its reading stands
(`Read 4m ago`, reading back, or the red reason Slack gave). Tie to an account (the account
picker, its search in focus, offering the accounts opened lately before anything is typed),
Never read, and Let its domains decide (for a conversation with people outside, whose domains
can decide) are each a press. A company's own channel is listed at rest until it is tied; its
(i) says that everything said there will be kept. Only the conversations the app is in are
listed, and a channel it was just invited to shows within seconds. With no conversation, the
line to invite the app (`/invite @Acme CRM`) with Copy, filled; under a list, the same line,
quiet: `Another channel to read: send this line in it`.

**Connections stays put.** Save and test, Test, or any act on a card keeps the card the person
was working on where it was on the screen while the cards around it grow and reflow (Slack's
spans its row once it reads), and what came of it takes the focus: the field refused, the
sentence why (said in a system's card when the act came from it, not at the page's top), or its
Working. Back from a test at Google or Microsoft, or from connecting a support mailbox, its card
is brought into sight with how it stands in focus.

**The alert log** (`/setup/alerts`, from Slack's card and search): what the CRM posted to Slack,
newest first, a line each: the state's mark (sent, a green tick; failed, the red late mark with
Slack's reason in words under it; held back within a flow's period, grey with why), the record
as its tile and name, the flow or the person (and the agent) it came from, where it went, when,
and Open in Slack for one that went. All, Failed and Held as chips; More. The head says `2
failed in the last day` when any did.

**A message from Slack on a timeline** is who wrote it, `in #channel`, its words, each file as
a link that leaves the CRM, and Open in Slack; one that arrived offers Not sales, as a Zoom
meeting does. A Slack thread on From outside wears the chat glyph.

**My mailbox** (`/connections`, in the person's own menu and one press from the composer). A
person's own mailbox as one card with the same mark and states; `Needs you` with Connect again
(filled) when the provider no longer honours it. Not connected: your face, a dotted link and
the envelope, one line, and Connect my mailbox (filled); from the menu, with one system to
connect to, the press goes straight to the provider. **By password**, first where no system is set up and else one
quiet press away: the address and Next; its servers found, then one plain line, This password opens the whole
mailbox, the provider's page that makes one, the box and Connect. A provider with a road of its own is said, with the
press that takes it. Servers are guessed, and shown only when asked for or not found, by the names a mail company gives them: incoming and
outgoing. Connected before, only its password is asked. A refusal is said at the box, in the mail server's
words. Then the person's signature, a few lines
kept when the field is left, which stand under every mail they write here. On the card, **Writes as**: each address
the mailbox may write as, the first what a new mail goes from, and at Google the way to add one there; by password it is added here, with a
server of its own if it has one, and a press makes it the first. What stops one is said under them. Where
anyone can have an address at its domain, **Strangers’ mail**: `Keep it all`, or `Only to…` with the addresses and
domains as chips, begun with the person's own domain, or with its field open where none is known: nothing changes until there is one; what that leaves out goes from From outside at once and is read
back when they change their mind. Beside it three promises with the shield:
only mail with people in the CRM is kept, a thread from your mailbox is yours to keep to
yourself, nothing is added to what you send. With one person here nothing says who sees a thread, there or on it.

**Company data** (on Bring your agent, under the checklist and not a step of it). One card: the
company mark, `Fill in company data` with its (i) (what the agent does and never does), one line
(`Blank fields of accounts and leads, from public pages`), Copy for your agent and `What it
filled`, which opens the page below. For one record, an account's or an open lead's "…" has `Fill
in company data with your agent`, which copies the line naming that record (a lead by its
company). What the agent fills arrives as any change does: each value a line of the record's
history through the agent, with Undo, and one note, Company data, listing the values and the
pages they came from, its last line `See the run`, a link to the run's page.

**Answering cases** (on Bring your agent, after company data and prospecting). One card: the
case mark, one line (`Your agent reads your open cases and drafts replies you approve`) and Copy for
your agent, whose line starts at `crm-agent-setup`, for an agent that isn't connected yet.

**Company data, the page** (`/company-data`, found by search as Company data and by every other
product's name for enrichment; any address in a note is a link, a page of the CRM opening in
place). Every run the agent made that the person may see, newest first, a row each: the agent's
dark tile (its ring breathing while it works), what the person asked for (`Fill in our accounts in
Colorado`), who asked, through which agent and when, `Working` in blue while it is, and one bar:
filled green, waiting amber, skipped grey, what is left of what was agreed empty, with each
figure in a chip (`12 filled`, `2 to choose`). Empty, one line and Copy for your agent, filled.
A run's page: the head card with the same tile, the ask at display size, who, the bar and its
chips, `3 of 40 looked at`, and Undo the run (quiet, asking first what it does and what it
leaves). Then three sections, each only when it has something: **To choose** (amber count, its
(i) saying nothing is filled until the person chooses): each record with the agent's reason on
amber paper and the companies it could be side by side, each with what it would fill, its pages
as chips that leave the CRM, and `This one`; under them `None of these`. **Filled**: each record
with its values as rows, each with Undo (its word on a computer, the glyph on a phone), struck
with `Undone` once taken back, `Changed since` when someone changed it after (no Undo), `Replaced
what was there` when the person asked for that; the email domains added, struck when gone; its
pages as chips; what was left because it was filled already; `Undo all` at its head. **Skipped**:
a row each with why, in the agent's words, or that the person said it is none of those found. New
records arrive lit, as a timeline's do, without a reload. Nothing has the filled button: which
company a record is, is the person's judgement, and no choice is pressed on them. A record of the
run the person may not read is not there, and what was asked is said only to who asked or may
read all of it.

**On a record**, a value an agent filled that the record still holds has the small spark after
it; a press opens, by it, `Filled by Claude`, for whom and when, who chose the company if the
agent wasn't sure, each page it came from (leaving the CRM), and See the run.

### 6.21b API and webhooks

How a company wires the CRM to anything outside, both ways, without a built-in connector:
`/setup/api`, under Setup's More, found by search as Webhooks, API, API keys, Zapier, Make, n8n
or any other product's word for them. One head (`API and webhooks`, its (i), and Guide, which
opens `INTEGRATIONS.md` as this version serves it) and three tabs, each with its glyph: **Calls
out**, **Addresses in**, **Keys**. Each page's empty state is its picture first: the CRM's mark
and the outside joined by a dashed wire, an arrow on it the way data goes (the key's glyph in
place of the outside, for Keys), then one line and the page's one filled button.

- **Calls out**: each address a line (the Connection mark, its name, where it goes cut with an
  ellipsis, its last call or `Paused 9:12 AM: it failed for a day` in red, `2 calls wait` in amber,
  `Used by 2 flows`), and under it the objects every change of whose records it is sent, each a
  chip with its tile leading to Flows, with Send changes (its (i) says it is a flow like any
  other). Send changes opens, in place, the other objects as chips to tick and Send their
  changes. A paused address has Start again, the filled button: what needs the Admin. The name
  is a press: under the line, its calls, newest first, each a line with its mark in the colour
  contract (sent the tick in green, waiting and held amber, failed red), the flow that sent it
  and its record, `Answered 204 · 3 tries` or `Next try 3:45 PM · 2 tries`, a refusal's sentence
  in red, and Resend on any call not already waiting or held. Older under the last.
- **Addresses in**: each an object's tile, its name, what it does in a line (`Makes or changes
  leads by Email as Sales`, the lock and `signed` when it checks a signature), the last post and
  the day's counts (`12 made today` green, `3 changed today` blue, `1 refused today` red).
  Replace address (a new token: the old stops; asked first), change, and remove (asked first). The name
  opens its log: each record made or changed with a link, or refused with its sentence, and
  What arrived folded under it. **New address** is a form: name, what it writes, What it does
  as three choices (Make, Change, Make or change), what finds the record (emails, unique fields,
  the CRM's id, the sender's own id) and Writes as (a role), then What it sends: one post pasted
  as the sender sends it. Each field whose name a leaf of the sample has is mapped by itself;
  each row is a field, an arrow, and where in the sample it is (each path with its sample value)
  or Always the value…, with a cross to drop it, and Field to add one. Check the sender's
  signature is folded: a header and a secret. Try shows what the sample would write, field by
  field as a person reads it, and `It would make a lead`, `It would change Dana Reyes` or the
  refusal in red; Save address is filled once a try came out well.
- **Keys**: each the key glyph, the machine's name, its role as a chip, `…a1b2`, when it was last
  used or `Never used`, who made it and when; Revoke asks first and says the machine stops at
  once. New key asks the machine's name and its access (a role).
- **Shown once**: a new secret (a call's signing secret, an address in, a key) is a card with
  the tick and `Website orders is ready.`, the secret in a field that selects itself, and Copy,
  the filled button; under it what to do with it (where to paste an address; for a key the
  address to call with its own Copy, the header, and the OpenAPI). Done puts it away for good.
  One the company's agent made opens here from its answer's link, the same card; a link used
  already says so, in red, and to make a new one.

Needs: the addresses with how their last call went, whether paused, how many wait and what they
are sent; an address's calls; the addresses in with the day's counts and their logs; a trial of
a sample; the keys with their last use; the roles; a secret, once.

### 6.22 The move (Import)

Made so an admin can audit it, and so someone anxious sees, at each step, that everything was
counted. A move is one journey on one screen, and every screen of it has the same three parts
in the same order: the track, the card that says where things stand, the detail.

- **The track.** One rail across the top of every screen of a move, the same whatever the
  source: Connect, Pull, Map, Trial run, Move, Check, Finish for a pull; Upload, Read, Map,
  Trial run, Move, Check for a file. Each step is a node drawn with the Run mark's vocabulary
  (a green tick done, a blue node now, an amber node waiting, red failed, a grey dash passed
  over, a small grey dot not reached) with its name and its figure under it: `11 records`,
  `21 fields`, `1 to fix`, `No record kept`, `0 of 11`, `11 of 11`, `All there`, `1 to look
  at`, `Key removed`. The fields it counts are the lines the Fields card lists. Amber is a
  step that waits on someone or something: an upload paused, a pull waiting on the other
  system's limit, work that stopped part-way, a CRM that can't keep a key yet, and, once a
  pull is finished, a check that still has something to look at. A trial that was skipped
  says `Skipped`, never done. Finished, Finish is green with `Key removed`. Undone, the whole rail is grey again and Move says `Undone Dec 7`. On
  a phone the nodes stand alone and the step the person is at is said under the rail with
  `Step 3 of 6`. The connect page (with or without a key to paste), the upload while it
  sends, the move and To rebuild all draw it.
- **Where things stand.** One card under the track, with the screen's one filled button. It
  is never silent: pulling shows each object as the CRM's noun with the source's behind it
  (`Accounts · from Organizations`), a bar each and `2 of 4`; waiting says why and that it
  goes on, and what has not begun says `to come`, never a bare 0; reading, trying and moving
  say what the work is doing now (`Moving the records ·
  0 of 11 records`, then Links between them, Files, Setup, The check, as chips ticked in
  turn) with a bar that agrees with the count; each says whether the page may be left (`Keep
  this page open` where no schedule runs the CRM, `You can leave` where one does). A pull
  that stopped offers Connect again; work that gave up part-way offers Carry on; a file that
  could not be read says what to do and offers Send another file.
- **Mapped, before anything moves.** The card reads `11 records to move` with `2 activities`
  beside it: the count the check will give. What starting will make in Setup is said by name
  (`the object Visit with its fields and the field Region on Accounts`), the room it takes against what is
  free, and the switch for flows. Start trial run is filled, Move it now beside it; while a
  line is red neither works, the card says `Fix the 1 in red first`, and the filled button is
  Show the 1 to fix, which brings that line to hand.
- **What goes where.** Objects, then Fields, every line one grid: what is there, an arrow, a
  fixed slot for our mark (an object's tile, a plus for what will be made), then the choice,
  so every choice shares one left edge. Column heads name the two sides (`Salesforce`, `This
  CRM`). What is new carries `New` and a sentence saying what is made and when; a picklist
  that grows says by which choices; a field left out because nothing here is like it says
  so; a file's column of ids says it is kept as each record's id there, never that it is
  left out; a stage there with no stage here is the one red line, with its own choice. Fields show
  only the lines worth a look (`To look at 5`), with `All 21` a press away, and say `All 5
  fields match fields here` when none is. People: who was matched by email (a tick, their
  faces and names), a choice for each who was not, and a team there against the team of its
  name here. On a phone each line stacks, the arrow kept before the choice. What the source
  itself calls a thing is behind its (i), with what becomes of it (fills a field, matched by
  email, kept as the id, kept as the day made, left out). Objects that hold nothing are one
  line at the end. An object with records here already says how many there are, all told
  (`Accounts here now, all told: 423`, not those a row is like), and asks what they
  keep: `Kept: only empty fields filled` by default, or `Replaced with the file’s`. A
  field this CRM asks for that nothing fills (one every record needs, or one a stage asks
  for, `Closed Reason · Asked for at Closed Lost · 1 record lacks it`) is a red line of its
  own under its object, answered with a value for those that lack one or the column it is
  in. A red line put right keeps its line, quiet and ticked (`No stage of that name here: it
  becomes the one picked`), and the card's `Fix the 4 in red first` becomes `Nothing left in
  red`, so nothing under the picker moves as its red goes. Every count on the map (the card's records, `Fix the 4 in red first`, the track's `4 to
  fix`) is the server's, worked out for the mapping as the page holds it, a red line each. A
  line once shown to look at stays where it is while the person works down the list. A whole
  name column is offered as `Full name, split into first and last`. Under People, a person's
  count of records opens the list of them.
- **One count of records.** Rows there against the records here they landed on: a row in
  the file twice, or joined to a record another row landed on, is no record more, and the
  line says so (`All 5 rows came across, as 4 records.`). The track, the card, the button
  (`Move 4 records`, the trial's figure) and the ledger say the same.
- **Tried.** The check's own line as what would be (`All 11 records would come across.`),
  the same ledger in the words of what would be (`3 would be new`, `1 would be refused`, a
  file that `won't come`), and Move 11 records filled. It says no record was kept, and what was
  made in Setup when the trial began, which stays. A trial is of the mapping it ran with:
  change a line and the card says so and offers the trial again; put it back and the trial
  stands.
- **Moved: the check.** The line (`All 11 records came across.`; a run that made and changed
  nothing, `All 18 records came across, each matching one already here: nothing changed.`, which
  the list of moves says too), then both sides at a
  glance: the source's count, the Connection mark, ours, with how they landed (`10 new · 1
  in the file twice`). A row that is one earlier in the same file again is `in the file
  twice`, never `updated` or `joined`, whichever way it landed: updated and joined are only
  of what was here before, or of another system's record. The filled button is the next thing to
  do: Look at the 1 while anything needs a look, else See the 2 to rebuild, else Open
  Accounts. It says when it was counted,
  with Count again, which works every figure out from what is here now. Then the ledger, **Counted**:
  a row an object, the source's column and ours, a tick or the red mark, with how each row
  landed and, where one is short, why in a sentence under it; a Records total. **Open
  pipeline** stage by stage and **Money, in total**, to the cent on both sides, each line's
  name above what it is of (on a phone the name stands above its two figures). **A record,
  side by side**: one record read back and held to its line, a link shown by the name of
  what it points at, its id there behind an (i), with Open it and Another of 9 samples
  beside its name. **Whose records**:
  each person there, matched or waiting. **Needs a look**: each row by its own name with
  why, and all of them as CSV; a refused row opens, pressed, to the fields its refusal names,
  filled with what it has, and `Try it again` (in a trial) or `Bring it across` (after the
  move) tries it by itself; and every value that differs, by its record and field, so the
  count in the line is the count listed. **Already here, changed**: each record that was here
  before and that the move changed (or would), each field with what it had and what it has.
  Each row of **Counted** opens `List them, one by one`: each record by name, a link, with how
  it landed; what came with the records (activities, files) lists the same way, by name. The
  links left empty (`2 links would be left empty`) are named a press away, `Which ones`: each
  row, the field here and what it pointed at there (`Account: 001Z, which doesn’t come`). A sample's value kept because the record was here and kept it says `kept, as it
  was here`, never red. The side by side holds the owner too. **Joined to another record**, a card of its own, its
  reasons standing where the mapping's This CRM column does: a row joined is nothing to
  look at, and a row in the file twice is named here with the row it is one with. The mapping below is now a record of what was done, in the
  past tense, with `Made for this move` on what it made: no choice is left.
- **Until the switch**, for a pull, straight under the verdict: Pull what changed, and
  Finish, which removes the key and asks first in ink. Finished says nothing more is pulled.
- **Undo**, with its last day, in the head; once that day is past the head says `Undo ended
  Dec 20`. It asks first in ink, says how many records it removes and which of them it
  will not (one changed here since, one that something made here points at), how many
  records that were here it puts back as they were, and lists what else it leaves. Before
  the move, the card says records already here keep what they have and Undo puts back what
  it changes in them. Undone, the card says what went,
  what stayed and why (each kept record a chip), and what Undo never takes back: records
  that were here before and were changed again here since, the fields and objects it made in Setup (with
  the way to remove them), and the rows of Setup a bundle put back.
- **To rebuild**: what the source did that is not a record, by kind (a group there is a team
  to make at llocal, never an automation), each in words. Draft the 3 that can be, switched
  off: the button counts only what it can do, so a draft of something about an object the
  mapping left out is never offered, and says why before anything is pressed. A draft opens
  where it now is; one that could not be drafted says why under what it did, with where to
  make it by hand alone on its right. A view whose list is not here says so, and has no link. After a Data
  Export, which carries records only, To rebuild says so and lists what its Setup held, the
  list the connect page gives.
- **Before a key is asked for**, for each system: where its key is made and what to turn on,
  numbered, on the page; the boxes; and What comes across, the system's own names on the
  left and where each lands on the right, then what is listed to rebuild and what stays
  behind.
- **Import**, where a move begins: the three systems, each a step away; a card to drop a
  file on that names the three kinds it takes; then the moves so far, each with where it
  stands (an undone one by how many records it removed). **Export** says what each download carries and what neither does.

Needs: the mapping (objects and fields) and its edits; what the mapping moves by kind, and
what it has made; the trial run's result; while it works, what it is doing and how far by
kind; counts moved and not, with the reasons for those to check; totals on both sides;
sampled pairs with the names of what they point at; the old id on every moved record; the
list of what is not moved; whether a schedule runs the CRM; undo, its last day and what it
left.

### 6.23 First run

Home with nothing in it is one picture, a line and three buttons. The picture, left to right:
a loose pile of old records in their objects' hues; a soft stream that carries them, growing
bluer, through the person's own agent (the dark tile); they come out in order and land in the
CRM, the blue tile with its glow. Mail, calendar, chat and meetings hang from the CRM, each a
round node on a dotted connection. Under the three: "Your data" with the names of where it may
be, "Your agent" with the names of agents, "This CRM" with "Google or Microsoft 365, Slack or
Teams, Zoom". Then "Your agent moves you in", Bring your agent (filled), Move it myself, New
lead. Under a hairline, for an Admin, the other road, quieter: Try with sample data, and beside
it what that is ("A made-up company to look round. One press takes it out again."). Pressed,
it says `Loading sample data…` and can't be pressed again; refused, the reason stands under it
in the late red. Nothing else is on the screen.

While sample data is in, a band under the shell's head says so on every screen, in the
accent's wash: `Sample data is in`, what stays when it goes, and Remove sample data (quiet),
for an Admin. Removed, the toast says so and Home is the first run again. Each of its records
carries the tag Sample among its tags; Import and each system's page say, above the ways in,
that a move waits until it is out.

### 6.24 Tasks

A tab of Sales. The views are the server's: Today (with the share bar and `2 of 5 done`, the same count Home shows),
Overdue (its count in a red pill on the tab), Upcoming (grouped under each day in words) and
Done (newest first); Mine or My team's as two segments, drawn only for someone in a team. My
team's has the tasks the person's teams hold with nobody on them yet too, each with its team's
square and Take, which makes it theirs with Undo.
Above the list, one line: "Add a task", with N as its key, and a chip for when it is due
(Today, Tomorrow, In a week, No date); Enter adds it.

A task is a row read across the page, its parts on shared edges: the hollow circle; the
subject, its kind (call, email, meeting) as the glyph before it; what it is about as a link
(its tile and name) and, for a deal, what the deal is worth as the block every list draws an
amount with, beside its figure; whom it is with as a face and name; at the right the repeat
glyph when it repeats with how often in quiet words (`Repeats weekly`), and its day with the late mark when it is overdue (the only red).
Upcoming and Done read down the days: a day is said once, in words, at the start of its run
(`Tomorrow`, `Wed`, `Dec 15`; on Done the day it was ticked), where a rail would stand.
Today is what is still open today and what was ticked today, whatever day that was due, so
Done never says another day for it; what was done sinks under what is not, and a task ticked here keeps its row,
drawn done, until the person leaves or reads the page again. Pressing the circle
draws the tick at once and holds the change for the toast's moment, with Undo; a task already
done is opened again by the same press. What is overdue is counted once, in the late pill on
its tab, which a press opens. N starts a new task from anywhere on the screen; the key is not printed.

States: loading (grey rows with a grey circle); empty (the view's own words, "Nothing due
today.", with the next task coming up as its one filled button where there is one; the line
to add is the next step; for a role that adds none and has nothing coming, Open the calendar,
plain); failed (the server's sentence and Try again). A role
that may not make tasks has no line to add; one that may not change a task has no circle to press.

On a phone a row is the subject with what it is about and whom under it, the share bar
stands beside the title, and the circle takes a 44px press.

### 6.25 The calendar

Reached from More (where Events were) and from search. The head is the period itself
(`December`, `Nov 29 – Dec 5`, `Sat, Dec 5`; a year only when it is not this one), then back,
Today (quiet while today is shown) and next, then Day, Week and Month, and Mine or Team's.

- **Month**: a grid of whole weeks that fills the screen's height whatever the month, so moving
  on never moves the page. A day: its number (today on the accent's tint), up to three events
  as chips (the time in blue, then the subject; an all-day one is the stronger tint, a past one
  grey, a colleague's outlined), then `2 more`, which opens the day. Pressing a day's free space,
  or its plus, makes an event there at nine; its number opens the day.
- **Week and day**: hours down the left, a column a day, today's washed and the time now a blue
  line. An event is a block as long as it lasts, with its subject, time and place; events at
  once stand side by side. Pressing a free slot makes an event at that half hour. All-day
  events sit in a row above the hours. The grid opens at the company's working day (eight, without
  its hours), or earlier for an earlier event, and with today shown in working hours the time now
  is in view; at night it opens at the working day, never at the hour it is.
  A week's days carry the person's own open tasks in their heads, as the hollow circles tasks
  are: as many as three, then their count, read by a one-line key over the week (`Your open tasks`). A day on a computer has, beside its hours, the
  event in hand whole (the one pressed, whose block is ringed, or else the next still to
  come) and under it the day's open tasks, each ticked where it stands; with nothing planned,
  "Nothing planned. Add one" stands there and the hours stay bare.
- **An event, opened**, is a popover beside its block, on whichever side has room (in a day on a
  computer it is the card beside the hours instead): the subject, the day and time, the place,
  the record it is about, who is coming (a face and name each, whoever made it first as
  `Organizer`; `Not coming` struck), and Open.
- Moving between periods keeps the old events, faded, until the new ones come.

On a phone the month is a compact grid: a number a day and under it up to three small dots for
its events; pressing a day chooses it (ringed) and lists its events under the grid, and pressing
it again makes an event. The week is a strip of seven days with the same dots over the chosen
day's list, its two marks named once under it (`Your open tasks`, `Events`); more than three tasks
say how many more (`+2`). The day is that list, and under it the day's open tasks, each ticked
where it stands. The list's plus makes an event on the chosen day.

States: loading (the grid and its days, without events, under a pale veil with the three dots
of something working at its middle, so it is never taken for an empty month, nor the dots for
one day's own mark); a month with nothing (`Nothing
this month` beside its name, with Add one, on a computer; on a phone the chosen day's list under
the grid says it once; the day asked for is ringed at both widths); a day with nothing ("Nothing planned. Add one"); failed (the server's sentence, Try
again, and Show mine from the team's).

Needs: the events of a day, week or month's whole weeks, mine or my team's, with time, place,
the record and the owner; who is asked to one, with their answers.

### 6.26 The bell

Pressed, its head says what the number on it counts: `2 unread`.

Its count is the ink pill on the bell: unread notices are not late, so it is never red. A meeting
booked on a page tells its host as a booking (`Kim Park booked Intro call`, then moved or
cancelled, with the time quietly under it), never as something handed over. Possible
duplicates that wait for the person stand first, said with what to do (`6 possible duplicates wait:
merge them or keep both`) beside the merge glyph. Pressing
it opens a panel under it, over the page, which stays as it is (a sheet on a phone, as tall as
what it holds): "Notifications", and "Mark all read" once they are here and any are unread. Each notice is one line: the colleague's face, their first
name and what they did (`mentioned you on`, `gave you`, `updated`), the record with its tile, and
when at the right; a notice with no colleague (a task come due) has the date glyph instead of a
face. Mail from a lead or a contact is told to whose mailbox it came to (`Carol Reed wrote to you`, its subject
under it): once a thread until it is opened or answered, never during a first sync, and never a stranger's. A mailbox its provider
no longer opens says so too, and leads to My mailbox. A task still open after its day is said to be late, not due, with the late mark and its
day, and what it is about quietly under it, so two tasks of one name never read as one notice
twice; a case is named by its subject, never by its number alone. An unread notice is washed in the accent and its record is bolder. Pressing a notice reads
it and opens its record. A colleague doing the same on the same record again is one notice
(`Tom mentioned you 3 times on`), and an unread one has a blue dot at its left. New notices arrive over the live stream: the count changes without a
reload, and the open panel with it. What came before today and has been read stands under a rule, "Older": nothing unread ever waits
under it, whatever the hour, so the count on the bell is the unread lines above it. Possible
duplicates are said to someone who makes records, never to a role that only reads.

States: loading (three grey lines, and no Mark all read); empty ("Nothing new" under the bell glyph, and not said while possible duplicates wait above it); failed (the alert glyph, the server's sentence and Try again, and no Mark all read).

### 6.27 Knowledge

The Knowledge tab: the articles agents answer with and customers read in the help center.
Views with counts (All, Published, Drafts, Internal); a search field and the help center's
categories as chips; then a card a category, a row an article: the book glyph, or the lock
with `Internal` for one only colleagues read; its title; how readers answered "Was this
helpful?" as the share mark with `31 of 35 helpful`; `Draft` in grey, or `Edited since` in
amber when what is typed differs from what readers see (told by its words against the published
version's, never by when each was written); and when it last changed. A published
article in good order has no mark. New is plain, as on every list.

**An article** is written at the left and shown at the right as the help center will show it,
in a frame with its address (`help › articles › its-slug`, never the server's own host; the
company's initial and name, Help › its category, the article,
"Was this helpful?"), following every keystroke. The head is the title, typed in place at
display size; where it stands (Draft, Published, Edited since); its category; Public or
Internal; and how readers answered. What is typed is the draft, kept a moment after the typing
stops, with no Save. **Publish** is the filled button while there is something readers do not
see yet (`Publish changes` on a published one); at rest there is none. Beside the preview,
Versions: the draft first (`Unpublished changes` once one is published), with what publishing would change (new words on green, words that
went struck), then each version with who published it and when, the one readers see marked,
each opening to what it changed from the one before. "…" holds Read it in the help center,
Unpublish and Delete. Someone who may not change the article reads it as readers will, with
its versions. An internal article's frame says it is found from a reply, never the help center.

On a phone: the list's New floats above the bar, as on every list; an article is three tabs,
Write, Preview and Versions, with Publish pinned above the bar beside a small "…".

Needs: the articles with category, visibility, when published and changed, and the two
counts; one article's draft and its versions; publish and unpublish.

### 6.28 Response times, and support mail

**Response times** (Setup) draws each promise as what it means, never as a table of minutes.
A card a promise, in the order a case is fitted to them: its name, which cases it is for
(every case, urgent cases, cases of a type, or a formula), In business hours, On. Then the
picture: a week across, where open hours are white at their full width and each night or
weekend is a hatched sliver, since no clock runs in it; a case arriving at a moment (Friday at
4 PM to start with), which is dragged or moved with the arrow keys; and from it one bar a
clock (first reply, each later reply, solved; the picture is the stretch they run in, from a
little before the arrival to a little after the last ring, so the bars fill it, held still
while the arrival is dragged), solid where the clock runs and a thread where
it waits, ending in a ring at the hour the promise runs out. At its left each clock's length,
typed the way lengths are written (`30m`, `2h`), over `by Mon 10 AM`. A change shows in the
picture at once, with what the length was struck beside it (the Changed mark), and waits for
Save, the filled button once something changed; before that it is New promise. Under the promises, Holidays: the next twelve months as a strip with a mark
for each, the list, and a line to add one. On a phone the lengths stand over the picture, and
each bar says which clock it is. In business hours, with more than one set, a pick beside it
says which: `each case’s own` (the picture draws the default's) or a set by name. Under the
promises, Holidays is one line to Business hours, where they are kept, with how many there are.

**Business hours** (Setup; found too by Schedules, Holidays and Time zone) is every set of
hours a company keeps, a card each, the default first: its name typed in place, `Default` as a
tinted chip or `Make default`, its time zone picked by its city and name with the time there
now, and its week painted as Company's is, with the week's total under it. Then who uses it:
its teams as chips (a team's face and name, a cross to take it off), a pick that gives it
another team (one already on other hours says which), `and every team with none of its own`
on the default, and how many open cases count in it; the response times that name it, under
`Named by`. A name, zone or week waits for Save, the filled button once something changed
(New hours before that); the default, a team and removing are kept as pressed. Removing says
first how many open cases count in it and that they, and its teams, go to the default, whose
clocks are worked out again; the default has no remove. Holidays follow as on Response times,
a year strip and the list, each holiday with the sets that keep it as chips to press when there
is more than one, and a new one kept by every set, which the line under the form says.

**Support mail** (Setup) says plainly where mail stands: `No mailbox is connected yet`, beside
the not-joined mark, with `Connect a mailbox` its filled button (to Connections, as Setup Home's
banner), and what happens to a reply until one is, as a picture: a reply, kept on
the case, on the customer's page (their link, with a reply box), and by mail grey and
dashed, `not yet`, never struck. With a real one joined it says `A mailbox is connected`, or how
many are, beside the joined mark; by mail is drawn as the other two are, and the button is quiet.
One whose sign-in ended `must be connected again`, and one turned off `is switched off`: both keep
the first picture. A practice mailbox counts as none. Under it the addresses there are, each with the team its cases go to and a
switch; one that only stands in for a real mailbox says `Practice mailbox`, with the very words a
reply's mark has behind its (i) (6.10): its mail stays inside this CRM, and what makes it real. An
address with a team has a second line: `Give out automatically`, a switch, off until an Admin
turns it on; on, a two-part choice beside it says which way, **In turn** or **Fewest open**, and its
(i) says each case its mail makes goes at once to someone in the team who is here, holds every
skill it needs and is under their most open cases at once, else waits in the team's queue saying
what for (6.11), and that off, the team holds it until someone takes it. Nothing names a part of the product that is not built yet. Then Held mail with how
many wait, which leads to the queue's list.

Needs: the promises, the business hours and holidays, each set with its week, zone, teams,
holidays, the response times naming it and its open cases; the teams; the mailboxes with their
system, team and state; how many mails are held.

**Skills** (Setup, beside Response times and Support mail): Zendesk's skills-based routing
and Salesforce Omni-Channel's skills. The kinds of skill as cards (Language, Equipment), each
named in place with Retire (or `Retired` and Bring back); in each, its skills as rows, a rosette
chip, the faces of who holds it and how many; a row opens a popover with its name, who holds it
as ticks (`Away` beside those who are), Retire or Bring back, and Save; under them `Add a skill`.
`New kind of skill` is filled while there is none. Then **Routing rules**, each a sentence: its
name, its condition in words, `needs` and the skills as chips (`for 30 minutes` beside one wanted
only so long), and its switch; a press opens it in place: Name, the condition built as a flow's
If is (`When a case`), and `It needs`: a row a skill with Required or For a while (then its
minutes, `then dropped while nobody has the case`) and a cross, and `Add a skill it needs`; Save
filled, Cancel, and Remove for one that exists. New rule is filled while nothing is open. How it
works (when rules are read, what is dropped) is behind each heading's (i).

### 6.29 The same record twice

Most companies never open the rules: the eight the CRM comes with find the same lead,
contact or account by address, number, website, name and where it belongs, and an exact
address merges by itself. What a person sees is the result.

**As they type** (New, Edit): a record the rules say this one is stands under the field that
revealed it, in amber with the warns glyph, its name and Open, for every rule and not only a
name; one a rule merges by itself says that saving merges this into it. A rule that blocks
says so in ink with the blocks glyph (`Golden Wok has this phone. Accounts can’t share one.`)
and names the rule, and Save stands disabled with its reason. A contact's
address at a known account's domain offers the account, `Works at Brightwater? Use it`.
Nothing is said of a record the person may not read.

**Duplicates** (`/duplicates`, from the bell's amber line, "Search or go to" and Setup's
tile) is cleared like an inbox. On a computer the waiting pairs run down the left (a group of
three or more joined by an amber rule), and the pair in hand fills the rest: the rule's name
and the values that matched as amber chips; then the two records as a merge would leave them,
side by side, a column a record: its tile, name, owner and when it was added; `This one stays`
on the one that stays, `Keep this one instead` on the other, and over the result one sentence,
`Record 1, Wren Café, stays. Record 2 is merged into it and goes; what hangs on it moves across.`
Under each value that differs, the other's value is struck, `Empty` when it is blank, with
`Take this one`: a choice is visible even where one side is empty. The toast names the
record by the name it will have. Compare all fields opens folded for each pair. The fields they matched on are washed amber,
the fields that differ are lit with the winning value ringed in the accent and the other
struck (a press takes it instead), the fields they agree on are quiet. Under each, what hangs
on it as counted chips; the other's move across, tinted. The record that stays keeps its own
values: where it has none it takes the other's, and where the rule that paired them trusts the
system the other came from, that system's. Where the rule would rather take the other's value
(changed more lately, at the account's own domain), the struck value says so beside `Take this
one`, and in which record (`changed last, in record 2`). Choosing the other record to stay gives it its own values, except those picked by hand.
Not the same and Merge (filled), each one press and a key, M and N, J and K for the next, behind
one quiet "?". Merge asks before it acts: its place takes the last press, which says what will
happen, `Keep Wren Café, merge Wren Café, LLC into it` (M again), beside Back. A phone takes one
pair at a time, `1 of 6`, the two records stacked as cards, the answers pinned above the bar.
Not the same is for good: no rule pairs them again.

**A merge** a person picks (a record's "…", or two rows ticked) is the same picture in a
dialog: first the other record, with those the rules say look like it offered before anything
is typed; its Merge asks the same last press. After any merge, one toast with Undo. A record that absorbed another says so in one
quiet line under its head, `Absorbed Golden Wok Restaurant · Thursday · Tom`, with Undo for 30
days, which says first what it puts back and what it cannot. A rule's own merge reaches the
bell, its line holding Undo.

**Duplicate rules** (Setup, under More after Lead scoring, and a tile on Setup's home): this
month drawn first, merged by rules, merged by people, kept apart and waiting, each its figure
over one bar, so every pair the month found is in one of them. Then the rules by object, the
object's head saying once `Two contacts are the same when their…` and each rule finishing it in
chips (`[Mobile or Phone] is the same number → Asks a person`), how many records it guards in one
line (`513 of 561 contacts have Mobile or Phone`),
or while it sweeps the records already here a share bar, `Sweeping 120 of 413`, and its
switch. A rule opens into its chips where it stands: the object, each field (`+` for "or
another"), how it is compared, `and their` for a second part; what a match does as four
pictures of two records meeting (merged into one, a question between them, an amber line
under the one being typed, the second struck); and its defaults as a sentence, `A merge
keeps [the older record] and each field takes [the value changed last]`. Only an address on
its own may merge by itself, and the picture says so when it can't be chosen. A rule the CRM
came with is switched off, never removed.

Needs: the check as a person types; the queue in groups; a pair with both records, what
hangs on each and the merge plan; the plan of any two; merge, not the same, undo; a record's
merges; the rules with what they guard and their sweep; this month's figures.

### 6.30 Templates

One home, `/templates`, reached from More, from the composer's bookmark, from a sequence's
step, from a flow's mail and from the desk's saved replies. Three columns: the list (Mine, then
each shared folder, then Standard, the ones the CRM came with), the template being written, and
beside it the mail a real record would get. A template has a name, who uses it (Only me, or
Everyone, which puts it in a folder), whose fields it merges (chips with the object tiles after
the label Merges from, and No merge fields as a quiet choice at the row's end), a subject under
its label and its words, which are plain: a link pasted in is a link, and files are attached
when the mail is written, as a line under them says. A merge field is a blue chip in the text, put in where the caret stands
from the row of chips under the words (the commonest six, the rest under More); it is taken or
written over whole. The preview is filled from a record picked at its top (`As Abel Ortiz`) and
follows every change; a field that record has nothing for shows amber there, and is counted (`1
empty`). Save is filled once something changed. On a phone the list is the page, and a template
opens to two tabs, Edit and Preview.

Needs: the templates the person may use; the object's fields; a few records of the object; a
draft filled on a record (which names the fields it could not fill); which sequences send it.

### 6.31 Sequences

`/sequences`, under More. The list is each sequence as a card: its name, its path in small, how
many are in it now, how many replied and booked.

A sequence is drawn as what it is, **a path**: a dot (`Enrolled`), then each step as a round
node (the envelope, the task circle) with the wait before it as the length of the line that
leads to it, labelled `2d`; a dashed line ends in a plus that adds a step. Under a node: its
template's name or its task, and once it has run, what came of it: `3 sent`, and in green `1
replied`, `1 booked`. The chosen node is tinted and ringed and is edited in one row under the
path: Mail or Task, its wait (`−` `2 days later` `+`), its template with `Edit it`, whether it
goes in the same thread, or the task's words; and a bin.

Its limits are **shown, each a small picture**: *Sends*, in the sender's own time, the week as
seven days pressed on or off, a bar of the day with the sending hours filled, and the two times;
*A day*, the person's own mailbox's number so far (`7 of 100 today`) on a share bar; *Stops on*,
four tiles (Reply, Bounce, Booking, Unsubscribe), each ticked, since each is always on, with how
many it has stopped.

**People**: each a row with the face, the name, the Run mark (a dot a step: done, here now,
stopped here, its key said once right over the dots), where they are in words (`Next step Tue`, `Replied` in green, `Stopped by hand`,
`The sender’s address became a support mailbox`, `Finished`) and Stop. Add people (filled once the sequence is saved) finds leads and contacts
by name, or takes everyone in one of the person's lists; from a list's ticked rows (Sequence
in the bulk bar) or a person's menu (Add to a sequence) the people arrive already in hand and
each sequence offers Enrol here, except one they are all in already, which says so and where
(`Dara Whitcombe is in it · step 2 of 3`); one some are in says how many. **It is not a newsletter tool, and says so as a kindness**:
more than 250 picked draws a crowd of dots, a few of them blue, `250 at a time`, and why (from
your own mailbox it reads as bulk mail, and mailboxes start refusing you), and how long the 250 take at the mailbox's number a day, with Keep the first
250 (filled) and Pick fewer. Who was left out is listed by name with why, in the server's words.
On a phone the path runs down the page, its waits as heights.

Needs: every sequence with its steps and each step's report; who is in one (steps done, when
the next is due, why they stopped); the person's mailbox's count today and the day's number.

### 6.31a Prospecting

`/prospecting`, under More beside Sequences, for whoever makes leads or contacts; search finds it
by Prospecting, Breeze, Agentforce SDR, AI SDR and Outreach. What the rep's own AI agent is doing
with their leads and contacts, as it happens, the way HubSpot's prospecting agent has its
workspace; the agent drives it, the page never runs it.

- **The head**: the title with its (i) (what the agent does, and that nothing goes until the rep
  sends it), for an Admin or a Manager a Whose select (Mine, then each colleague), and Copy for
  your agent, filled while the page is empty.
- **No playbook in use**: an amber line says the agent writes from one and there is none, with
  Write the playbook for an Admin and who writes it for anyone else.
- **Chips**: each state with people in it and its count, then Everyone; Waiting for you is
  chosen first when it has any.
- **The list** (a computer's left column, a phone's page): a row a person, newest change first:
  a tick for a draft waiting (Send all's), the object tile, the name, title and company, the
  state as a Status pill (Researching with the three dots, Waiting for you in blue, Sent and
  Replied green, Skipped and Discarded grey) and the cue in words; at the right the Run mark's
  four dots, researched, drafted, sent, answered (here now on the rep's turn, ended there for a
  reply, passed over for a skip, stopped for a discard). A row whose state changed live tints
  1.2s.
- **One person** (the right column; on a phone the page, with back): the name (to the record),
  title and company, the dots and the state; why now as the cue's chip and the agent's own line;
  then the mail: To, and where it goes (`First step of Intro, held until you send`, `In their
  thread`); for a draft waiting, its subject and words to change in place, Discard, Save once
  changed, and Send (filled, unless drafts are ticked); otherwise the mail as it went, and when.
  A held sequence that stopped meanwhile says so in amber. A skip says why. Then **What your
  agent found**: its lines, each page read as a chip that opens it, and that it is kept as a note
  on the person.
- **Ticked**: a bar under the list with your face, how many, Clear and Send all (filled); pinned
  above the tabs on a phone.
- Empty: the agent's tile and one line; Copy for your agent is the filled button above it.

Needs: the rep's prospects of the last 30 days and every draft waiting, each with its person's
name, title and company as the rep may read them, its state, cue, why, found, pages, subject,
words, sequence and whether that stopped; counts by state; whether a playbook is in use; a
live line when any changes.

**Setup's Prospecting** (`/setup/prospecting`, under Setup's More): the playbook, six boxes two
by two (What you sell, Who you sell to, The problems you solve, Proof points, Tone, Never say),
each with an example as its placeholder; Save once something changed, `In use since` beside it;
Have your agent draft it copies the line. A draft an agent wrote waits above the boxes on amber,
with when and the pages it read, and fills them: Discard, and Approve (filled), which saves what
the boxes say. Bring your agent has a card for prospecting, with its line and a link here.

### 6.32 Booking pages

`/booking`, under More: each page as a row (whose, its name and lengths, its address with
Copy). A page is set up **beside itself as a stranger sees it**: the form at the left, and at
the right the page itself in a frame under its address (Copy, and open). Every change is saved
a moment after it (`Saved` beside the title) and the frame follows. The form: its name and
address; what to expect, a line or two; with whom (a person, or a team `taken in turn`, chosen
when it is made); its lengths as chips, to 2 hours; its **hours as a week to paint**, a column a
day and a row an hour of two halves, pressed or dragged on and off (the company's hours until
painted, then `This page's own`, with Use the company's to go back); what is kept free around a
meeting, the soonest and the farthest a time is offered; the meeting link's kind, each chip with
the Connection mark of what makes it (a host's calendar, or the company's Zoom): one that can't
be made yet is `Set up first`, leading to where it is set up, and is never the page's way to
meet, and the page never promises it; Zoom for someone the company's Zoom can't host is the same,
with why; and where Zoom's Basic plan would cut a length short, an amber line under the links
says a booking longer than 40 minutes is cut off then, the length kept; where, for a meeting in person; and what it asks (name
and email always, then its own questions, each with Required). Each page in the list has its
On switch. On a phone the two are tabs, Set up and The page.

The stranger's pages (`/book/…`) stand in the middle of a computer's window; the page to pick
a time on is two columns there, who and how long, what to expect and where at the left, and the
days and times at the right, in the visitor's time zone, which they can change beside the day.
The booked ticket names what was booked under its time, and says a confirmation is on its way
only when the host's mail really sends; a practice mailbox's goes to nobody, so the page says to
keep its address instead. After a move it says `Your meeting is moved`, from when to when. The
host hears of a booking, a move and a cancel in the bell (`Kim Park moved Intro call`), never of
their own, and a move or a cancel stands in the changes of whom it was with; the sequence a
booking stopped says that meeting's time, or that it was cancelled since. In the editor, a
booking made in the frame shows its own address in the bar, and the event's menu opens it. Under
the hours, a line says how to keep fewer than the company's: press or drag, or type them. A
question's Required is a word beside its switch. A booked meeting
has one filled button, Join the call (or Add to calendar where there is no call), then Add to
calendar (a file any calendar takes) and Move as plain buttons, and Cancel this meeting as a
quiet line under them, so it is never pressed for Move.

Needs: the person's pages and their teams', each with its week; the company's hours; the page
as a stranger gets it; a booking as a calendar file.

## 7. Access in the interface

- **A hidden field is hidden everywhere.** The server leaves it out of records, lists,
  search, reports, dashboards, exports and what an agent is given, and names it in a list of
  hidden fields so the client can draw the Hidden mark where the value would stand: in a
  related row (an opportunity's amount on a case, seen by Support), as the whole of a
  dashboard tile built on it, and never as a blank, a zero or a dash. A column of a hidden
  field is not offered. A total that would reveal it is not shown.
- **What a role may not do is absent**, not disabled: no New on an object it cannot create,
  no pencil in a cell it cannot change. Disabled is kept for what will work once something
  else is done, and it always says what.
- **Own** means the owner and the managers of the owner's teams. A record owned by a team is
  seen by its members.
- **One person.** Run by itself there are no roles, teams, owner faces, Access tab, "Mine"
  views or hidden fields; the owner column and the owner control are not drawn.

## 8. A phone

- The main action is pinned above the bar on every record beside a one-line note field: the
  call when a call is due or overdue (one tap dials), otherwise the path's action; Send on a
  case; Reply on a case's Customer tab. On Home it is Done and Call.
- A head is the tile, the name, "…" at the name's right, the strip of values by the rule in
  section 1, and one card with the stage and its next action. Tabs follow within the first
  450px. Nothing floats on the back link's line.
- A record has two tabs: Activity, and Details (fields, then related lists).
- A list is two-line rows with a tick circle; line two is one thing: where the record belongs,
  or else its next step. Filters fold
  into one chip with a count.
- The board is one column and the edge of the next. Cards move by a sheet, not by dragging.
- Setup home is two tiles to a row; Object Manager is one row a field; a pipeline's path runs down the page; Access
  is one role at a time; a report's builder is behind Edit; New field starts with the type.
- A composer form, a dialog and a menu are sheets: as tall as their content, with a handle and
  their action pinned. While one is open the pinned bar is gone. Mail is written in that sheet
  with one thumb: To, the subject and the words stacked, and at its foot the two tools and Send
  with later beside it; a thread is read in the timeline, and a reply opens inside it.
- Every target is 44px or more. Nothing scrolls sideways except a strip of chips or the board,
  and a strip that scrolls fades at its edge.

## 9. Motion

Motion answers the hand and shows what changed; nothing moves to decorate.

| What | How |
|---|---|
| Hover, press, focus | 120ms, ease-out |
| A menu, popover or tooltip | fades and rises 4px, 120ms; leaves in 80ms |
| A dialog | the kit's; a sheet slides up 240ms and follows the finger down |
| A dragged card | follows the pointer with a 2° tilt; the place it left closes in 160ms; it settles in 200ms |
| A completed stage | the tint slides to the next step in 320ms, and the tick draws |
| Something saved from where it was written (a note, a call's follow-up, a person added from mail) | it slides in where it will live, its ground tinted for 1.2s |
| A blocked move | the card settles, then the popover rises; nothing shakes |
| A clock's ring | steps once a minute; turning amber is a 320ms cross-fade |
| A toast | one at a time, at the bottom; a newer one takes the place of the last, never stacks on it |
| Working, or someone writing | three pulsing dots, never a ring: a ring is a clock |
| A live change by someone else | the row's ground tints for 1.2s and fades |
| A deal put in another forecast category | the bar's parts grow to their new lengths and `to find` counts to its new figure, 480ms |
| Converted | the records it made land one after another, each ticked green |
| Loading | shapes stand still; no shimmer |
| First run | the records travel the stream once, 2.4s, then rest |
| The move, working | records travel the stream while it runs; a landed count ticks up |

With reduced motion asked for, every duration is zero and the stream stands still.

## 10. Accessibility

- No state rests on colour alone: stalled is a dot and its words; priority is a shape; a
  status is its word; won is one bar, not four green ones; a failed step is outlined and says
  why.
- Text is 4.5:1 or more on its ground; a field's edge is 3:1.
- Everything a pointer reaches, keys reach; focus is always visible; a focused row is ringed
  whole. Keys that do the main thing are shown on the button.
- A glyph alone is a button only with its name as its accessible name and tooltip. Marks that
  carry a figure say it in their accessible name (the disc: "60% likely"; the path: "Stage 3
  of 5, Proposal"). Pictures say what they show.
- A dialog traps focus and returns it; a popover closes on Escape.

## 11. Not here, on purpose

The App Launcher grid, Chatter, record types, profiles and permission sets, a role hierarchy,
a multi-tab service console, opportunity teams, splits, territories. Inviting people, adding
users and making teams are at llocal.

## 12. Open

What is not built yet, or not yet good enough, most important first.

1. **Mail.** Written as plain text: no bold, lists or pictures yet. An address is typed whole
   or taken from the record's people: there is no type-ahead over every contact. Files a
   message arrived with stay at the provider until the message is saved to a record. A message
   that was not sent is written again by hand. An opportunity's Send the quote does not open
   the composer yet, and the head's envelope still opens the device's own mail program.
2. **The desk's last steps.** A case form takes no file.
   A hand-over offers every team, and the server refuses one that Setup does not let hold
   cases. An account has no plan to show beside a case. A case made by a form whose team
   holds cases stays with the team, given to one of it in turn by routing, and waits there when
   nobody can take it; one whose team does not hold cases goes to one of it in turn and then
   belongs to no team. Mail into a team waits there for someone to take it, or for a flow's Assign. The queue's
   bands are of the cases it has read: a view longer than a page (50) bands each page as it comes.
3. **What a rule needs** is known ahead for the rules that name the field they are about; a
   rule with no field of its own is a need only while the record breaks it.
4. **Bring your agent** (6.21) is not built: Connections is set up by hand. Setup home has no
   tile for Connections yet. **Reports** wait on a mailbox for two things: a report sent on a schedule reaches the bell and
   waits in the outbox until a mailbox is connected; and a case's first reply, its solving
   and its rating are drawn from the day those are written, which the support work does.
5. **Setup's last steps.** A field's type changes in one transaction only on an object of
   50,000 records or fewer; a larger one is refused with its sentence, until the copy is a job
   in slices. A stage needs fields, not acts written as tasks ("Send the quote"), until the
   server keeps a stage's needs as acts. A case pipeline's clocks are not drawn yet. The
   audit trail puts nothing back; a rule does not say how many records break it now; and a
   form in the list cannot be removed, only switched off.
6. **Home** reads no quota yet, so "Won this quarter" has its line and the pace so far drawn
   dashed to the quarter's end, but no target or `ahead`; a
   task has a day and no time, so tasks lead Today without one.
7. **Flows** (6.20): mail arriving on a case starts no flow until a support mailbox is
   connected; a Tell reaches the bell, not Slack; an email template is picked, not written
   here; a step's failure is not struck through in its sentence; and an approval's card shows
   what the flow's Ask says, not a price struck beside the new one.
8. **Hidden fields** are left out by the server everywhere; the Hidden mark is drawn where a
   list's column or a record's field is one, and in an account's open opportunities; not yet
   in every related row.
9. **Motion**: first run's records stand still.
10. **The move's edits**, and the rest of what section 6 describes for screens not built.

## 13. What is built

| Screen | Address | Section |
|---|---|---|
| The shell | every page | 5 |
| Home, and first run | `/` | 6.1, 6.23 |
| A list, for every object but cases and articles | `/o/<object>` | 6.2 |
| The board | `/o/<object>?as=board` | 6.3 |
| A record, for every object but a case and an article | `/o/<object>/<id>` | 6.5 to 6.9 |
| New and edit, for every object | a dialog over any screen | 6.12 |
| Search or go to; all results | the shell; `/search?q=` | 6.13 |
| The Recycle Bin | `/bin` | 5 |
| Setup home | `/setup` | 6.16 |
| Object Manager: fields, sections, columns, rules, a new field, a new object | `/setup/objects/<object>?tab=&field=` | 6.17 |
| Access | `/setup/access` | 6.18 |
| Pipelines | `/setup/pipelines` | 6.19 |
| Flows; a flow with its runs; Work | `/setup/flows`, `/setup/flows/<id>`, `/setup/flows/work` | 6.20 |
| API and webhooks: Calls out, Addresses in, Keys | `/setup/api`, `/setup/api/in`, `/setup/api/keys` | 6.21b |
| Approvals | Home, the bell, a record | 6.20 |
| Company, Storage, Audit trail, Lead scoring, Forms, About; the Recycle Bin | `/setup/<page>`; `/setup/bin` | 6.16 |
| The forecast | `/forecast` | 6.4 |
| Tasks | `/tasks` | 6.24 |
| The calendar | `/calendar` | 6.25 |
| The bell | the shell | 6.26 |
| The case queue, and held mail | `/o/case?view=` | 6.11 |
| A case | `/o/case/<id>?view=` | 6.10 |
| Knowledge; an article | `/o/article`, `/o/article/<id>` | 6.27 |
| Response times; Support mail; Skills | `/setup/promises`, `/setup/mail`, `/setup/skills` | 6.28 |
| Duplicates; Duplicate rules | `/duplicates`, `/setup/duplicates` | 6.29 |
| Import: where a move begins and every move; connecting a system; a move on its track, with its mapping and check; To rebuild; Export | `/setup/import`, `/setup/import/from/<system>`, `/setup/import/<id>`, `/setup/import/<id>/rebuild`, `/setup/export` | 6.22 |
| The help center, an article, search; a customer's request; its rating; a case's web form | `/help`, `/help/articles/<slug>`, `/help/search?q=`, `/help/requests/<link>`, `/help/rate/<link>`, `/forms/<slug>` | 6.10 |
| Mail on a record: the composer, threads, meetings | `/o/<object>/<id>` | 6.5 |
| Templates | `/templates?id=` | 6.30 |
| Sequences | `/sequences?id=&people=` | 6.31 |
| Prospecting; Setup's playbook | `/prospecting?id=&owner=`; `/setup/prospecting` | 6.31a |
| Booking pages; the stranger's pages | `/booking`; `/book/<slug>`, `/book/manage/<link>` | 6.32 |
| Connections; My mailbox | `/setup/connections`; `/connections` | 6.21 |
| Reports | `/reports` | 6.15 |
| A report and its builder | `/reports/<id>`, `/reports/new` | 6.15 |
| A dashboard | `/dashboards/<id>` | 6.14 |

Where they stand apart from the sections above, on purpose:

- **What customers see** (the help center, a request, a rating, a web form) is drawn by the
  Go server, not Angular: quick, read by search engines, and with no script but the case
  form's article suggestions. It wears the kit's tokens, light and nearly wordless: the
  company's initial and name at the top, white cards on the ground, one filled button a
  page (Send, or a state's next step). Every state is a page of its own: not found, expired,
  closed, sent, rated, already rated, too many at once. Our replies sit left on white, the
  customer's own messages right on the accent's wash under `You`; a note never reaches them. A
  request says its number as people say it (`#514`). Once it is solved the page asks how we
  did, and the reply box folds to one line, "Not solved yet?" with `Reply to reopen`, which
  opens it: `Send and reopen` is then the filled button. A customer never reads an internal
  status: the pill says who acts next (`We're on it`, `Waiting for your reply`, `Solved`,
  `Closed`), the head says `Updated` with a date, an article says its date and never a time
  alone, and every page leads back (the company's name to Help; a rating and "Was this
  helpful?" to the request or the category). A link a reply keeps is a path, made whole at the
  CRM's address only when it is shown or mailed; an article put in is its title, linked. A case
  form's sent page gives its number and, while no mailbox would answer it, the request's own
  page there and then with `Copy the link` and words to keep it; it promises mail only when a
  mailbox will send it.

- **The shell** (5). Which objects are tabs in which app, and in what order, is the catalog's
  (`_tab`): Sales is Leads, Accounts, Contacts, Opportunities and Tasks; Service is Cases,
  Knowledge (the articles), Contacts and Accounts, and its phone's bar is Home, Cases,
  Knowledge, Contacts and More. A list or record of an object the open app has no tab for opens
  in the app that has one (a case in Service), and when a press moved the person there it says so
  plainly, `Switched to Service to open Cases`, with Undo, which goes back where they were. The tabs that do not fit the row go under More, by measurement at any
  width; after them More holds, in one order in every app, the Forecast, Events as the
  Calendar, Campaigns, Products and Price Books, mail's own places, then every other object
  the person may read that has a list, each of another app saying which; then the Recycle Bin
  after a rule. A quote is
  reached from its opportunity. People at llocal opens `/_llocal/app?tab=people` on the app's
  own address, which the host answers.
- **A list** (6.2). The bulk bar's Campaign makes a new campaign from what is typed, and a
  member takes the campaign's default status (Sent). The name's column has its heading, since a heading is how a column is
  sorted. The foot's count says what it counts (`14 opportunities`). A changed view has Reset
  beside Save and Save as new. A view's filters, columns and sort that differ from what is saved are in
  the address, so a changed list can be linked to. On a phone, line two is where the record
  belongs, or its next step where it belongs nowhere; a lead's carries its status as the Stage
  mark. Red outranks amber: a row both late and quiet keeps its late date at the right and puts
  `21d quiet` at the start of line two. New stands in the row of filters, so nothing floats over
  the rows.
- **The board** (6.3). A card also moves from its "…" menu ("Move to"), and with `[` and `]`
  while its name has focus. The last columns read Won and Lost whatever the stages are called;
  Won shows its first three and the count of the rest, which opens them as a list.
- **A record** (6.5 to 6.10). The filled button follows section 1's order for every object: the
  act of its open task due soonest when that task is overdue or due today (Call and the first
  name dials, Write the email opens the composer on the record, any other is named for the
  task and opens it); then the stage act (Mark stage complete, Convert on a lead, Solve on a
  case). It stands at the path's end, or in the head of a record with no path; on a phone the
  pinned bar holds it, and while it is the task's the stage card holds the stage act, plain,
  as `Complete` beside the stage's name.
  A lead's path is its statuses, ending Unqualified, which reads Converted once Convert has run. A case has a screen of
  its own (6.10).
  A field is changed where it stands by its pencil or a double-click (one touch on a phone,
  where a number or an address keeps its pencil, since a touch calls or writes): what it holds
  is selected, Enter or leaving saves, Escape puts it back, and nothing is sent while typing.
  One someone else changed meanwhile keeps what was typed in its box, with two values under it,
  each named: Yours, and Theirs with who saved it and when; then Use theirs (named by their value
  where it is a few words), filled, and Keep mine. A unique field whose index could not be made says why beside its value and in
  the form. An age under a day reads `today`. A fact is on the page once: what the head says
  the card beside does not, a next step that is the task under Next is not said again, and a
  case's description is the customer's message. The head's values come from the catalog for an
  object the CRM has no words of its own for: the first day and the first few columns its list
  leads with, and the amount at display size; a number carries its field's name as its words.
  A lead's rating stands where its score would while nothing scores it. An account's head has
  no plan and no "customer since": neither is kept yet. In the list of every field a section
  with nothing in it is a plus and its name. Closing asks for a reason before its button can
  be pressed, and its note is written on the timeline. Convert offers a new opportunity only
  to someone who may make one, and afterwards leaves for the contact the lead became. A record
  that is gone offers its list and the Recycle Bin. A call's line on the timeline is whom it
  was with and how it went; a note written on a case, there or on its account's timeline, is
  on the internal paper.
- **People** are picked from everyone who may open the CRM, by name, listed before anything is
  typed; where the record decides, from whom the server says may have it: `@` offers the
  colleagues who may read the record, and Change owner those who may, or would as its owner. An owner column is the face and the name.
- **A new record** (6.12) asks first for what is required and what the object's list shows;
  the rest is folded under its sections' names. A refusal is said by the server on Save. A
  possible duplicate is a record of the same name.
- **Search** (6.13). The results page says how many it found for what (`9 results for
  “brightwater”`), and the field keeps the words. The top hit has its quiet line and no sums,
  and is not said again in its group. A record named by a number (a case) is called by its
  subject, with `#2` in its quiet line. Email is not searched yet.
- **What opens over the page.** A popover or menu hangs by its opener, a layer over the page with
  its own shadow: under it at the edge asked for (or under the line its opener stands in, so a row
  of a list or a card's head stays whole), over it where there is no room under, beside it for an
  event; moved along only as far as the window makes it. It never lies on its opener, on that
  line, or on a record's head unless it was opened from inside it, and it keeps off the view's
  filled button where a place as near does. Only where no place by its opener fits in the window is
  it a sheet at the window's right; on a phone every one is a sheet from the bottom. A field's
  choices hang under the field at its width; where too little room is left, what the field stands
  in scrolls it up.
- **One width.** Every page's content starts at the page's gutter and runs to the other; no page
  caps its content narrower, so nothing stands centred with half the window empty beside it.
- **The bell's count** is one number, kept by the shell from the moment it loads and changed only by
  the server's answer or what is read here, so every screen and width shows the same.
- **Empty, failed and refused** are drawn one way everywhere: a tinted tile with its glyph (red only
  for a failure), one line, and at most one action, inside the content's own card. A new object's
  empty list is a small first run: records streaming into its tile, New (filled), and for leads
  "Bring them in", which goes to Forms.
- **Home's first thing** is the overdue task; else, for someone who works cases, the most urgent
  case with its clock; else the task due next; with nothing due, "Nothing due" names what comes
  next today. The headline never contradicts the list under it. Someone whose work is cases and who
  has no open deals sees their open cases counted by status, a bar each, where the pipeline would
  stand. Every role's stage shows a block for each deal big enough to see; the rest stand together as
  what they are, many slivers side by side as long as their sum, the stalled among them amber;
  how many deals a stage holds is the number beside its name, the same for one deal as for fifty. Where amounts are hidden from the role, deals are counted and the total is the
  Hidden mark.
- **A field someone else changed** while it was being typed is drawn as two named values, Yours and
  Theirs (with who and when), with Use theirs, the view's one filled button while it waits, and
  Keep mine.
- **Today** is the company's day in the company's time zone wherever a day is suggested, labelled
  or compared; a day field's hint is today, said as a hint (`A day, like Dec 8`), never as a day.
- **A read asks only for what the person may see**: a field hidden from their role is never asked
  for, summed, sorted or filtered by, so no screen fails for it. A related list's total that is the
  parent's hidden figure is left out.
- **An account list** carries an Open column: the account's open deals as blocks as long as their
  amounts (amber when stalled), and their sum. A quiet account says `15d quiet` beside its name.
- **A slow read**: where counting every match takes too long, the first rows show with "The first 50.
  Add a filter to see the rest" and no total; where even they cannot come in time, the server's
  sentence and Add a filter.
- **The calendar's week and day**: an event is tinted by when it is (grey past, blue to come), its
  edge in its record's hue beside the record's tile, inset in its day's column; the time grid opens
  with the time now in view on a day that shows today. An empty day says so beside its hours on a
  computer, and inside them on a narrower window. A week's block too short for two lines is its
  subject alone, its time in its tooltip; a day's says both; one with the room says its whole
  subject over two lines.
- **Delete** asks first and then offers Undo, since the Recycle Bin can always give it back.
  The bin offers Restore only for what the person may delete, and each row says in its quiet
  line what it is, who deleted it and when, and at its end how long it has before it goes for
  good: a share bar of the 30 days and `29d left`.
- **The forecast** (6.4). Its period is This quarter, Next quarter, Last quarter, This month or
  Next month. Whose lists Me, the teams the person may see and, for an Admin, everyone; a
  person's row in a team opens their forecast. A Manager sees their team's card under their
  own forecast's bar, and Whose says Me: the bar is theirs alone. The quota is set in place by an Admin, or by a Manager for someone in their
  team: a pencil beside it, or Set where there is none, typed for the whole period and kept a
  month at a time. The manager's call is typed in place the same way from the person's row.
  Commit or best case groups of more than eight show six and `12 more`. A deal names its account
  under its name. Someone else's forecast the person may not see is "Not yours to see" with Show
  mine, never a failure, and Whose names the person asked for, struck behind the Hidden eye. A close date already
  past is the late mark. Where amounts are hidden from the role, the forecast is counts of deals
  and the Hidden mark.
- **Reports** (6.15). The list is the person's own reports, then each shared folder's, every
  one a small picture of the chart it draws, its name and what it is of; a report of an object
  the person may not read is not offered. Fifteen are ready-made, in Sales and Service, and
  stay as they are: changed, one is saved as a copy. A bar and its group in the table are the
  same records: the dialog and the unfolded group read one list.
- **Dashboards** (6.14). `/dashboards` opens the one opened last, or the open app's own: Sales
  or Support, the two a CRM starts with. A tile's foot is left out where it would say the
  figure again.
- **Rights, record by record** (7). A record says what the person may do with it (`_may`):
  where it says no, its pencils, Edit, Change owner, the path's acts and Delete are not drawn,
  whatever the object allows.
- **Setup** (6.16 to 6.20). Someone who is not an Admin has no gear, no Setup in the app
  switch, no Setup places in search, and a `/setup` address takes them home with one sentence. Setup's tabs are
  Home, Object Manager, Flows, Pipelines, Access, Connections and Import; More holds Company, Storage, Audit trail,
  Lead scoring, Duplicate rules, Forms, Response times, Support mail, Skills, Export and About, then the Recycle Bin (section 5). On a phone the bar is Setup, Objects, Flows, Access,
  More. Saved replies are made where they are used, in a case's reply dock.
- **Object Manager** (6.17). New field starts with its type as tiles at both widths, the rarer
  types as chips behind "10 more", then the form. An object that isn't there says so in words
(`That object isn’t here`), never the piece of the address it was asked by, and offers All
objects and the Recycle Bin. Removing a field asks in a dialog titled with its name, listing
what stops working. A rule is tried on a real record before it is saved. A
  picklist value renamed keeps its value, so its records keep it; a value is retired, never
  deleted. Leads and contacts share their fields: a field is made for leads, contacts or both,
  and one on only one says so in its row. A field's type changes after a preview of how many
  values convert and the commonest that do not; those wait with the old field in the Recycle Bin. A
  removed field or object waits 30 days in the Recycle Bin with the day it goes, and Restore
  brings it back. On a phone a field's row has its Required and Hidden marks only, and fields
  are moved on the Sections tab. The Columns tab sets the All view's columns.
- **Lead scoring** is a picture: how the company's leads fall across scores, a column every
  five points with its count on it (its height by the count's square root, so one tall column
  does not flatten the rest); where Warm and Hot begin, each a line dragged along the scores
  or moved with the arrow keys; and how many leads are hot, warm and cold. Each rule is a
  line: its points, its name, its condition or the activity it counts, a share bar with how
  many leads it touches, and a switch. Each rule rests as its sentence of chips and opens to be changed with a press; the axis stops
  at 100 (or past Hot), a lead scoring more counted in the last column, marked `100+`; Warm's
  and Hot's labels stay inside the chart. The picture is worked out from what is on the page,
  saved or not, with what it was struck beside what it would be, so an Admin sees what a
  change would do before saving it.
- **Forms.** A form is edited beside itself as its visitor will see it, in a frame with its
  address, which follows every change; on a phone the two are tabs. Its fields move by drag
  or the arrow keys, each with a Required switch, and more are added from one menu. A form in
  the list is its own small picture, every one the same height, legible, faded at its foot, its
  fields cased as the form's are and its Send in the app's blue; its name, an On switch, and its link and embed code,
  each one press to copy.
- **Company.** Its name; its currency and time zone, each picked by the name people know it
  by, with the time there now; and its hours (the default business hours) as a week: a day a row, its hours a bar on the
  day's track, moved by dragging the bar or either end, or by the arrow keys on an end, with
  the hours written beside it and the week's total over it, and `Every set of hours` to Business hours; a day's copy button gives its hours
  to every working day. Its year is drawn as the twelve months in the calendar's order, each
  tinted by the quarter it falls in, `Q1` to `Q4` over each quarter's first month, the start
  month ringed and the current one dotted; a press (or the arrow keys) picks the start, and
  `Feb – Jan` says where it runs. Every "this quarter" and "this year" follows it. Where the year
  starts in another month than January they are called fiscal (`This fiscal quarter`), and a
  filter's days and a dashboard's period offer the calendar's beside them (`This calendar
  quarter`, `This calendar year`). Under it the
  terms every new quote starts with, one box.
- **Erase a person** (from the audit trail's tile, or a lead's or contact's "…" for an Admin):
  who they are; what goes for good and what stays, two cards of counted lines, each a glyph and
  its count in words, why behind an (i), a kind with nothing in it left out; then their name
  typed to confirm, and the filled button names them (`Erase Rosa Vidal`). After it, one line
  says it is done and where its trace is kept.
- **The audit trail.** Each change is a sentence (who did what to what, and through which
  agent; the name and the face always), the thing a chip that leads to it, and under it what changed as a diff: the old
  value struck and the new beside it (a field moved on its page by where it stands, `Details,
  after Title`, never a position number; a rule added as its name and points, `Owns the
  business, +30`; a month, a weekday, a length of time, a picklist's words, a field's label and
  money as people read them, `January → February`), or for a role's rights the two sets of steps. Grouped
  by day under a heading that stays, with three filters: who, as faces with first names, which part of Setup,
  and how far back. A change that changed nothing is not kept.
- **Storage.** What the app has used against what its plan holds (the size of the data folder's
  filesystem, which llocal's quota sets: one figure, the same on Setup home and here),
  as one bar of records and files, then the records by object as one bar in the objects' own
  hues. Where the limit is far beyond reach (less than a hundredth used) there is no `of` and no
  bar to nowhere: only what is used, and by what. From four fifths full it says so in amber,
  with the two things that make room; red only when writes are being refused.
- **The Recycle Bin** in Setup is one place for everything that can be brought back: the records in the
  Recycle Bin, and the fields and objects taken out of Setup, as two tabs, each grouped by
  kind (records by their object), every row with the day it goes for good and a quiet Restore.
- **About** says the CRM's own version (one constant a release tag follows), when it was
  built and from which commit, and the kit's version as the binary knows it.
- **Columns** are drawn as the list they start: the columns as its header, each dragged into
  place or taken off, over three real records; one Column button adds another from a menu.

- **Mail** (6.5, 6.21, 6.30 to 6.32). Sequences, Templates and Booking pages stand under More
  for whoever makes leads or contacts. A reply in a thread hides its subject: the thread's own
  is over it. The time a mail is sent later is by the company's clock; Another time is typed by
  the person's own. A thread written from a record is read by whoever may read that record; one
  that arrived in a person's own mailbox is theirs alone until they share it, unless the company
  chose otherwise in Connections. A practice mailbox (the demo's, or an Admin's to try mail
  before the company's app is set up) keeps what is written and sends it to nobody, and says so.
- **The move** (6.22). Import is a tab of Setup; Export is under More. Built as 6.22 says.
  A line of the mapping is changed in place by a select rather than a pencil. The pictures
  of the move travelling (section 9) are not drawn: the bars and the three dots stand in
  while it pulls and loads. There is no time left to say, and a pull or a load cannot be
  paused by hand (an upload cut off pauses and carries on; a pull waits out a limit by
  itself). The check's sample is one record at a time, not two cards.
