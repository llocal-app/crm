# The foundation

What an app over a catalog of objects is built on, whichever app it is: a Go module of its own,
`github.com/llocal-app/crm/base`. The CRM's `go.mod` replaces it with this folder; there is no
`go.work`, so a build anywhere takes what is committed.

- `engine/`: the data layer: the catalog in memory, the one query builder, every write and its
  history, who may see what, custom fields and objects, jobs in slices, flows, duplicates, reports,
  notes and files, the bell, importing and exporting, calls out and in, keys for machines, working
  hours, and mail through a Google or Microsoft mailbox.
  `engine/FILTERS.md` has what an object may ask for, and the shape of a filter, of a question about the
  past, of a move and of a board.
- `define/`: the words an app says its records in.
- `sql/`: the tables every app shares, and a file for each change since.
- `app/`: the server over it: the routes under `/api/`, the tools for people's AI agents, live changes,
  Setup, reports, moves, "Search or go to". `app.Run(app.Spec{…})` is a whole app.
- `push/`: what a browser's maker takes for somebody whose page is closed, as RFC 8291 and RFC 8292 have it.
- `formula/`: the formula language, as `formula/FORMULAS.md` specifies it.
- `values/`: a value in a text, `{{Name.toUpperCase()}}`; `days/`: working days, weeks, and the times a cron line names.
- `bundle/`: a bundle, a CSV file or a workbook, read as hostile into one shape. A reader of another
  system's own file fills a `NewSpreadsheet`, as `dataexport/` does.
- `i18n/`: messages in the reader's language. `i18n/words` holds an app's words to its catalogs.
- `web/`: the screens, a folder a part: the shell, lists, a board, forms, a record, what was said on
  it, reports, Setup, flows, moving in, duplicates, the marks, emoji, pictures, the app on a device. `copies/` lays them into an app.

## What belongs here

Code that reads the catalog and works for every object, or that knows no object at all.

Never: the name of an app or of an object only one app has; an import of the app's code (an app
hands in what is its own); another system's client, but for the two mailboxes; an app's migrations, routes or seed. A
difference between two apps is something an app registers, never an `if` here.

## An app's records

An app says what its records are in Go and writes no SQL for them:

```go
var boat = define.Object{
	Name: "boat", Label: "Boat", Icon: "boat", Access: "private",
	Fields: []define.Field{
		define.Number("length", "Length").Required(),
		define.Pick("rig", "Rig", "Sloop", "Ketch").Default("Sloop"),
		define.Section("Harbor"),
		define.Lookup("berth_id", "Berth", "berth").Tracked(),
		define.Stage("stage_id", "Season"),
	},
	Views:     []define.View{{Name: "Season", Board: "stage_id"}},
	Pipelines: []define.Pipeline{{Name: "Season", Steps: []define.Step{{Name: "Afloat", Category: "afloat"}, {Name: "Laid up", Category: "ashore"}}}},
}
```

A part hands them in with `e.Define(define.App{Objects: …})`; the roles with what each may do unless an
object's `May` says otherwise, the tabs' groups and the categories a stage may have are in an `App` too.
What isn't said is as in Setup: a name field, a section Details, the views All, Mine and Recently viewed,
records open to edit. `Of` names the lookup to the record an object is lines of, `Under` the one its
access follows.

`define.Rating` is a whole number from 1 to 5, given with one press in a list too, and `define.Slider` one from 0 to 100: numbers
to a formula, a filter and a report, by their field's `kind`, which a field made in Setup may have as well.

Change the words and the next start carries it in: a new field, choice, view, stage or tab is made, and
a changed title, colour or right takes the place of the old one wherever an admin has left it alone. A
choice no longer said is switched off; a field, an object or a stage stays with what it holds. A field's
type never changes. `_object.defined` keeps what was last carried in.

## The shared tables

`sql/base.sql` is frozen: a change is one more file beside it, named by its topic and numbered in
order. `go run github.com/llocal-app/crm/base/cmd/copy` takes the files an app lacks into its
`db/migrations/`, and an app's test calls `Differences` and `Missing` to hold it to them. An app adds
columns of its own to a shared table in a migration of its own. A column whose few values are an
app's to say has no `CHECK`: the engine knows them from what the app registers.

## An app's engine

`engine.Open(ctx, db, "crm", now, parts...)` opens one: the name goes into the folder its files are
under, its keys' prefix, its headers and `<NAME>_SEAL_KEY`, and `parts` run before anything is read.
An app embeds `*engine.Engine` in an engine of its own, and each of its parts registers what is its
own, by name:

- an object that behaves unlike any other: `Making`, `Before`, `After` and `Deleting` for its
  writes, `Trait` (what it asks for beyond that, which a `define.Object` may say too: `History` of every field, `Spans`,
  `Near`, `Counts` and `Always` for what an index answers by itself, `Words`, `Title` beside its name, `AnyTeam`, `Aside`), and `Absent`, when a record has no such field: it is
  blank then in every list, filter, total, history and search, and keeps what it held; `ch.Refuse` adds what is wrong
  with a write to what else is;
  `Alike` for its duplicates, `Landing` for how a move's rows come in;
- `Guard(func(w, record) error)` is asked of a record before anything is put on it or taken off: the record itself, a note, a
  reaction, a file, a follower and whatever hangs on it by a lookup, by every road;
- what flows gain, below; a job with `Handle` or `Repeat`, and `JobWords`. One that comes round to look says with `Falls` when it next
  has something to find;
- who may see and do what, where that isn't an owner's, a team's or a role's to say: `Scope`, under "Whose records";
- `Notices` and `Noticed`, `BellLine`, a `Coming` thing on a timeline, `Talk` for the kinds of note;
- what counts in working hours, `HoursUse`; for mail, what the next section names;
- `Loading` for what it keeps in memory beside the catalog, `Renaming` for what keeps a field by its name;
- a step that waits for people: `w.Ask("kind", record, round, request, people...)` puts it in each one's bell and mail, and
  `e.Approved("kind", func(w, decision))` says what comes of each answer. `w.Unask` takes back what is still asked;
- `CompanyPart` for what its company's settings hold beside the shared ones;
- `Reports`, `Gadgets`, `Saves` and `SharedWith`, under "What is saved and shared";
- a `Vendor` a move comes from, a `Signal` pages listen for, `SetupParts` an export carries, a `Demo`.

`engine/registry.go` holds them all.

What moves in and out takes one road, a bundle (`docs/IMPORT.md` in the CRM has its format):

- `Landing` says how an object's rows come in: `Twin` or `Within` find one that is here already, `Above` puts parents
  first, `Sets` are fields nobody may give and a move brings, `Sends` and `Landed` carry what the app keeps elsewhere.
  `Must` names the lookups that say who may see a row: without them it is refused. `Apart` gives it a name of its own
  beside another of the same name, for what grants access: it must never become the one that is here. `Loose` leaves out
  a value that can't be read, and says so, where the row would be refused.
- `Sheet` spreads a row of a spreadsheet into the records it tells of; `Vendor.Ext` reads a file of another kind.
- `SetupTables` are the tables of Setup a bundle carries, each once: `Held` the record fields that rest on its rows, `Of`
  the record its rows are part of, `Named` the column no two share, `IDs` what stands for the ids inside a document.
- `Remarks` says in the check what the person should know of such a file.
- `ExportPortion` writes part of the records with all they rest on. `BeginFrom` makes one anew, with no trace of a move. Its flows land
  switched off, and it says which were on, for whoever began it to switch on.
- A field or a stage may belong to one record of the app's: it sets `Field.Place` and `Short`, or `Stage.Place` and `Key`, as the
  catalog is loaded (`e.Loading`), and `Access.Place` says for whom that record is there. A field's `Label` then tells it from every
  other and `Short` is what it is called in its place; a stage's `Name` is what is read, and its `Key` what a bundle, an import and a
  filter know it by. `Anew.Theirs` are those a member may begin with a bundle. `Work.Rereads` has the catalog read again after.
- `Unowned`: a record nobody had is nobody's; a `bundle.Line` may say the same of itself. `UndoneWhole`: an undo takes back
  what was made in Setup too.
- `KeepsPlaces`: whoever isn't here, a person or a team, keeps a place by the name they had there. What was theirs points at it,
  and is given to them once they come (`engine/places.go`). A place opens nothing to anyone.
- A `Vendor` whose steps end with `There` is asked again what it has once all is in, for `Checks` to count by. `Busy` tells
  a refusal that is a wait, `Named` what a line is called there and its page, and `Unread` is the field in which a line says
  what of it was left out.

A file's number follows the clock and is never another's again. One that is a draft is told of to nobody, and `w.CopyFile` puts one on
another record under a number of its own. `e.Fetch` asks for what is at an address outside, nobody's inside.
A file over 8 MB comes a piece at a time (`engine/upload.go`): `StartUpload` says at once whether it fits in what the company
lets one be (`company.largest_file`) and in the room there is, `AddPiece` writes what comes as it comes, and what a lost
connection brought is kept. `RecordApi.addFile` does it in a page. Nothing holds a file in memory: `StageFile` and `File` stream.

A write is `e.Write(ctx, viewer, func(w *Work) error)`: one transaction, its history, flows and
duplicates with it. What it reads, people too (`w.person`), it reads through itself: asking for another connection waits
on the writes that wait for this one. A refusal is `Refusing(status, i18n.T(…))`, or `RefusingOn(field, …)` for one
field; several wrong fields at once are an `Error` of `Wrong(field, …)`.

## What open pages hear

A page holds one stream open (`app/live.go`), and a write tells it by `w.Events`, or `e.Changed` outside one:

- `Event{Object, ID}` says that something changed. Whether each person may read it is asked of the database, and a page that shows
  it asks for it again.
- With `Say` the event carries what it says, encoded once for everybody, and no page asks for anything. `To` says who hears it, from
  memory: it is asked of each person for each event, so it reads a map and never the database. Nobody else does: not a key, nor an
  Admin who looks as a role does.
- With `At`, the app's own count of what it said, given inside the write and higher each time, the event is kept, the last thousand
  of them, and a page that was cut off is told what it missed, once. Past that it hears `'*'`, as after any cut in an app that
  numbers nothing, and asks the app's own "since". Without `At` it is for whoever listens now, as that somebody is writing.

In a page `api.onChange((object, id) => …)` hears of the first and `api.onSaid((object, id, say) => …)` of the others. A page that is
hidden stops listening, unless the manifest says `awake`.

Being there is the open stream: a page says once what it has open (`records.here`), again each time `api.opened()` counts one more,
and it is so until it leaves or its stream ends. Work that falls due is asked for by one open page at a time,
when `e.Due` said it would: `app.Start` gives `Due` the hub, and a host that can wake an app at a time takes its place there, with
`Tick` for what it wakes. `go test ./app -run '^$' -bench 200` times what is said to 200 pages.

## Installed, and heard with it closed

An app people keep open or at hand says so once, and nothing of this is there until it does:

```go
app.Run(app.Spec{…, Installs: &app.Installs{Keeps: []string{"/api/records/boat/"}}})   // the last answers at these starts stay on a device
e.Push(ctx, person, push.Notice{Topic: "radio:1", Title: "Ada", Body: "Fog until noon", Page: "/radio/1"})   // on each device of theirs
e.TakeBack(ctx, person, "radio:1")   // it was read
e.Badge = func(ctx context.Context, person int64) (int64, error) { … }   // the number on the icon, where it isn't the bell's
```
```ts
here = inject(Installed); here.badge(() => waits()); here.read('radio:1');   // on this device; `<app-installed />` is its part of My settings
here.put('/api/radio?since=0', lines());                                      // what an address would answer now, said as the page is hidden
unsent = inject(Unsent); unsent.send('/api/radio/1', { body });               // at once, or once there is a connection: `all()` waits, or has a `why`
```

- A later push of a `Topic` takes the place of the one before, on the way and there. `Push` and `TakeBack` come after a write, never within one. `Ask`, an address under
  `/api/` that answers `{title, body}`, has the browser ask for the words as the person, where the app may not say them. Whoever wants no words shown has none sent.
- `send` names each thing written `client`: its route answers one it has had already as it did the first time.
- Its icons are beside its page, drawn from its mark: `node base/cmd/icons/make.mjs <sheet of glyphs> <glyph> <colour> <folder>`. Its `llocal.json` says
  `clear_on_sign_out`, and it needs `<NAME>_SEAL_KEY`.
- It is offered at the address the app keeps, once to somebody who has used it for a while. A device goes with its sign-in. What is kept is kept only where
  the app is installed or somebody asked, and goes as the page opens with nobody, or somebody else, signed in. `app/worker.js` does it; `engine/push.go` sends.
- The makers' servers are stood in for by `<NAME>_HOSTS`: `web/e2e/installed.spec.ts` in the CRM reads what was sent as a browser does.

## Whose records

A role says what it may do with an object, and an owner and a team whose a record is (`engine/access.go`). An
app that decides it another way gives the object a scope, which then takes the place of all three:

```go
e.Scope("berth", func(s *engine.Select, rec string, act engine.Act) string {
	if s.Viewer().Admin {
		return ""
	}
	return fmt.Sprintf("EXISTS (SELECT 1 FROM crew c WHERE c.berth_id = %s.id AND c.user_id = %d)", rec, s.Viewer().Self())
})
```

- It is SQL over the record called `rec`, `""` for every one and `"0"` for none, asked for each act: `ToRead`, `ToMake`,
  `ToChange`, `ToOrder`, `ToDelete`. Every list, count, search, report, link and tool has it in its query. What is made is
  held to `ToMake` once it is written, so its own fields may decide. A change is asked for on what stood before it: where a
  field decides who may, a `Before` refuses the change or asks again. `s.DB()` reads what the write it is in has changed.
- Only the statement's own list is `s.Lists("berth", rec)`: there `s.Col("name")` is a column of the record, and `s.Narrow()`
  says few are found by the condition, so the list starts from them.
- A lookup to a record of such an object the viewer can't read is blank, by whatever road.
- `e.ScopeForAll("berth", …)` is a scope nobody is above. An Admin is asked it as anyone is, by an export of everything and the count of
  what is kept too, and what is read for nobody, by a flow, a formula or a roll-up, is read as an Admin who is nobody: `Self()` is 0. A
  flow starts on such a record only where that one reads it, and one that acts as a person reads there what both may.
- What hangs on a record is kept by its number, and people, teams and hours have numbers of their own: whatever takes an object
  and a number to such a table asks `e.IsRecord(ctx, v, object, id)` first.
- `"file"`, `"item"` (a note) and `"follower"` take one too, over the row, for who adds, changes and removes them.
- `e.Many` may refuse changing several records at once. A machine's key is `Viewer.Key`. A key or an
  inbound address (`Viewer.Machine`) writes under the id of whoever made it and is nobody: `v.Self()` is 0.
- Work the app does by itself says so in `Viewer.Doing` (`v.Does("import")`), which only code sets. `Viewer.Through` is
  what history shows: an agent calls itself what it likes, so nothing is ever decided from it. `e.Untold` takes a `Doing`.

## Flows

A flow is `When`, then a tree of steps, in `engine/flow*.go`; `base/web/flows` is its builder and its
log. An app adds to it by name, in the part that owns the thing:

- a trigger: `e.Trigger("due", Trigger{Own, Check, Changes})`, set off in the write it happens in by
  `w.StartFlows("due", object, record, key, cause, changed, fits)`: `key` starts it once for that key, `changed` is what
  `{{change}}` reads (with `Changes`), `fits` reads its `Own`;
- a step: `e.Step("mail", StepKind{Own, Names, Check, Do, Makes})`. `Own` makes the struct its fields are read into,
  `Names` which of them are ids of which table, `Check` says what is wrong when it is saved, and `Do` does it for
  `d.Record()` and says so with `d.Tells(i18n.T(…))`; when `d.Dry` it only says, and `d.Make` takes back what it made, so a
  trial says what would be refused. `Outside` is for what happens before the transaction;
- a condition: `e.Condition("@open", Condition{Check, Holds, Means})`, used as a filter's field: `Holds` asks it of one
  record, `Means` says it as filters, so it finds records too, and `Here` has it only where there is a record;
- a value: `e.Fact("plan", Fact{Sample, Read, On})`, read as `{{plan.name}}`; `Sample` has its shape, so a
  wrong name is refused when the flow is saved. `e.Spelled` gives values other names, `e.Naming` lets a step's values
  name records, and `e.Payload` adds to what a call out sends;
- a ready-made flow: `e.ReadyFlow("welcome", FlowSpec{…})`. It is laid at the start switched off, and
  follows the app's words until someone saves it or switches it on. Where flows are kept to places it is offered there
  instead, until `TakeReady` makes it one of the place's.

**A place of its own.** `e.FlowsKeptTo(FlowPlaces{Object, Of, Keeps, Keepers, Acts})` lets whoever `Keeps` a record of `Object`
make flows `Within` it, that start on what is `Of` it alone. `Keepers` are told what becomes of them, and `Page` is where theirs are read. `People` are who works
there, whom `assign` with `here` hands work round. The screens take a `FlowPlace` (`web/flows/place.ts`), which says where
they stand. Whoever wrote such a flow gets nothing by it that they could not have themselves:

- `Acts` gives the viewer it reads and acts as, never the app's own: an app bounds it with `Viewer.Bound`, which its own
  `Scope`s read. Acting as whoever set it off, it still reads as itself, and does what both may: its viewer has `Both`, and
  every `Scope` is asked of each. What it sets off has nobody to act as;
- so a step reads as `d.Reads()`, does things as `d.V`, and prints a value with `e.SaidTo`, never by SQL of its own. What it says
  to a person, `readBy` has read as they may too;
- a call out is an Admin's whole step. Letters go outside to whom an Admin allows (`engine/addresses.go`): that is asked as the
  flow is saved, as it runs and as the letter leaves. An app has others `KeptToList` too;
- it makes and sends 500 things a day at most, counted in `Work.Create`, `Work.Note` and where a letter or a notice is written;
- one kept to several places ends with whoever last saved it, once they no longer keep them all.

A refusal's `Ask` is what an Admin alone allows. `<app-refused>` shows it with the button to allow it or to ask them; the flow is
saved meanwhile with that step `off`, and `w.allowed` tells whoever asked once it is.

**What becomes of a flow** is told as the flow's and never as the record's (`engine/flownews.go`): that it failed at a step, can't
run any more, was held back or switched off, once a day at most and not again while unread. Every change of Setup has
`checkFlows` look for one that lost what it reads, and `e.FlowsWithout` names those that use a field, on or off, before it is deleted.
A record that an If turned away leaves its last time in the log, as the outcome `unmet`; a letter nobody could be sent ends its
run in `errors`.

**A condition** is filters wherever they can say it, which find records too and move with a company by name. The builder writes
them as lines (`web/flows/lines.ts`), each value picked from what its field may hold; a formula is for the rest.

In the screens `add('flows', '*', {steps, triggers, conditions, values, words})` says the same names, each with its words
and its form (`web/flows/kinds.ts`); `owner` is what the app calls a record's owner. `{{…}}` is read by `values/`, dates by `days/`.

## Linked apps

An app may be linked to others by its host: `e.Siblings` is the way to them, which `app.Start` fills from the kit, and an app
with none draws nothing of it. A record bound to one of another app's is a **bond**, and each app keeps its own half
(`engine/bond.go`, `sql/bonds.sql`): their ids and how the other's stands, never a word of it.

- `e.Introduces("boat", Introduction{Reads, Says, Notes})`: how a record is told of to a linked app, from the fields its reader may
  see. Its words are given to a screen as they are asked for, as that person, and kept nowhere.
- `e.Bonds(Bond{Object, App, Kind, Count, Stands, By, May, Heard, Said})`: which of the two may be bound. `App` is the other's slug and
  `Kind` its name for the record. `May` is who binds and parts them; `Heard` follows from what is told of one, in the write that takes
  it in; `Said` puts what was written there on the record here, and says which note that made.
- `e.Unsaid("chore", "outcome", means)` is what a choice of a field means where nothing says, as one that came in by a move.
- A linked record stands `todo`, `progress`, `done`, `out` (done, and where it was meant to go), `dropped` (over, not done) or `same` (closed as the same as one that isn't over).
  `define.Stands("mending", "Mending", …)`, named as a bond's `Stands`, is a field that says it on ours for lists and flows, and `By` a
  lookup of who bound them last. A field a bond names is in the catalog only while that app is linked.
- `define.Bound("chores_open", "Open chores")`, named as a bond's `Count`, is a field that counts those not over, for each reader of
  those they may read there. It is worked out in the builder, so it orders, filters and totals. It is nothing for a flow, a key or a
  formula. Who may read which, `e.Sight` asks the other app as each person, while they have the app open.
- Bound, parted, deleted there and back are lines of the record's history (`field_history`, event `bond`), whose other record is named
  only to who may read it now. A note that crossed is marked on both sides (`bond_item`).
- That a bound record was bound or parted is live news to whoever reads ours, who sees that something is there. That it moved on is
  only for those who read it: its event is `bond 5 boat` with the boat's id, and a screen hears of the boat.
- `w.Relay("crew", "shipped", ids…)` tells the app of that slug of something that happened to a record, by a word its `Heard` knows. A change of
  what `Reads` names, a record binned, brought back or merged (`w.Rebind` where an app merges by itself) is told by itself.
- What an app refuses waits by itself, with what came later of the same two records, and the rest is told (`engine/news.go`). An answer that
  names neither `is_bound` nor `is_known` is an older version's, and ends no bond.
- `Note.Passes` names one linked app where a note is said too, on what is bound to the record there; no other hears of it. `e.MayPass` asks
  first whether its writer sees any of it. On a page `TalkKind.beyond` are the places offered, each by what the app calls it.
- A trigger with `App` starts on what that app tells, and the step `elsewhere` uses one of its tools, as this app with nobody
  there. Only someone who may open the other app saves or switches on a flow that does either. What a call set off carries its
  cause (`kit.Cause`), so two apps that set each other off stop. A step of the app's own that acts there says so with `Across`, and
  `Fits` asks the other app at save what it would need. It asks for what it made with `e.AskBound` ahead of its write and binds it with
  `w.KeepMade` in it; the app that makes it does so through `w.MakeFor`, so that a step tried again is given the one it made; `e.BindMade` does both for somebody present. `e.ReadyOn` is a ready-made flow that is on from the start, for
  one that only a linked app sets off.
- `a.Across("POST /api/boats", "Make a boat", args)` offers a route to other apps' flows, its needed fields first.
- What is about a bond asks `v.Present()`: a flow, a key and a linked app with nobody behind it read none.
- **A card** is what a page's address shows wherever somebody pasted it, as they may see it (`engine/cards.go`): any record, a note on one
  (`?comment=`), a view, a report, whatever `Saves` a page of its own, and a record's bare key. It has what `Introduces` says, else the name and the stage, whose it is, and
  a few facts: `Introduction.Facts`, else the first two of its page with something in them. `e.Pages(func(ctx, url) (object, id, err))` says which record an address of the app's own is of.
  `a.OnCard("boat", func(ctx, v, card) ([]engine.CardAct, error))` says what may be done from it now, three tools at most with what each asks for; with
  no more said it is moving it to a stage and writing on it (`a.MoveAct`, `a.NoteAct`).
- An app that shows another's cards asks to hear of each record once, `e.WatchThere(ctx, v, address, on)`, and `e.OnCardNews(func(w, from, news) error)` follows what it is
  told: an address, one word, a line's id and whose doing, never what it says (`engine/watched.go`). `e.ShowsCards` says who may have an address on a page, and their
  pages ask for it anew. `e.CardsThere`, `e.PeopleThere` (who belongs to it, and who may read it) and `e.ActThere` ask as somebody present.
- On a page `<app-card [address]="a" />` draws one, and with `[small]="true"` in a line of words. All on the screen are asked for in one call (`linked/cards.ts`).
- **One bell** (`app/bell.go`, `linked/bells.ts`): the bell shows this app's notices at once and the linked apps' under their mark as each
  answers, with one count. A page asks for them when its stream opens and whenever the host rings, never by the clock, and one that is asleep, slow or
  refuses keeps what it last said; after a reload that is its number, on a faded line that opens it. Reading one marks it where it was made. An app that answers `talk` keeps conversations: it is a line with its own number,
  in no count, and none of its words. `e.NoticeTold(kind, func(n, to) Telling)` says a kind of the app's own there, in the sentence its `notice` part has:
  `i18n.Shown(key)` is that one, by its key.
- **A notice rings once.** An app that rings for its people's other apps says `carries_notices` in `llocal.json` and
  `a.Carries(func(ctx, people []int64) ([]int64, error))`, which is told whose bells changed and gives back whom it rang for; `e.Carry(ctx, people, on)` says it of
  people as they choose it. In the others `notice_carrier` has for whom (`engine/carried.go`): a letter of theirs then waits two minutes, leaves for good once that app says it had
  the notice, and goes as if there were no such app where it says nothing. What goes by mail alone, and what the bell keeps `Apart`, never waits. Whatever else rings outside the page
  asks `w.waits` as `MailNotice` does.
- **A person's day**: `a.WaitsFor(func(ctx, v, lang) ([]Due, error))` gives the records that wait for them, the most pressing first, each with a line that says what for and the tool
  of its card's that does it in one press. Their other apps show the first five, after what they are asked to approve.
- **Talk**: `<app-talk object="boat" [id]="id" />` is what a linked app that keeps conversations says about a record to whoever looks: its channel with a box to write in, the
  threads about it folded beneath, or a way in at `/about?address=` there, to begin one or, while that app gives no answer, to see what there is. Where no app keeps any it draws nothing. With `class="brief"` it is the
  channel and its last words, for the first tab on a phone, and with `[chip]="true"` its name alone, for a row that has other things to say. It is on a record's page already; a page of an app's own has one
  behind `@if (linkedApps().length)`. The record is asked after by `e.KnownAs`, the address it was first given.
- `app/linked.go` and `app/cards.go` have the doors. A screen puts `<app-bound object="boat" [id]="id">` where the linked records go; `linkedApps()` says
  whether there are any apps at all. The launcher and the app switch reach the person's other apps by themselves.
- `Demo.Linked` pairs records of the sample with those of a linked app's sample.

## Mail

- A mailbox is connected with `Connect` and `Connected` through the company's own app (`SaveApp`), or
  with `Practice` at the stand-in, `e.StandIn`, which tests deliver to and read from. It is a person's
  own (`personal`) or the company's (`support`). `Joined` is told of each, and by `Passed` when the address was someone else's; `Scopes` asks for more there, and
  `Systems` adds another outside system whose calls go through `Provider`, to its own hosts alone.
- What goes out is a row of `outbox` (`e.Post`), sent on the tick. `sender` picks its road, a mailbox
  by the order `Roads` gives its purpose; `Sending` may refuse it or add headers.
- `ConnectByPassword` connects any mailbox by its address and a password, once its IMAP and SMTP servers both took it
  (`engine/imap.go`, `imapbox.go`, `smtp.go`; `servers.go` finds them). It only looks: nothing there is marked, moved or
  deleted. A server is dialled at a public address alone, on 993, 465 or 587, over TLS; every answer has a size and a time
  it may take, a mailbox as a whole too. A password counts as refused from before it is given, one is tried at a time, and
  refused, not again until there is another; a host that says there were too many is left alone. An address that was somebody
  else's here is passed on by an Admin alone. `e.SharedMail` has an app take no mailbox of a person's own. `e.Owns` has an app say no to an
  address, `AllowPasswords` switches the whole road off, and the form is `web/mail/password.ts`. Its mail is trusted as
  someone's answer only where the provider's own verdict is known (`Login.verdict`). An address there may have a server of
  its own (`WriteAs`); Gmail puts the mailbox's own in place of one it doesn't know, which the first letter's copy shows
  (`fromAnother`), and `MayWrite` leaves such an address out. `e.Writes` is told of each address. `mailtest` stands in for a host in tests, `cmd/mailhost` on a laptop, through `<NAME>_HOSTS`.
- A mailbox writes as each address in `mailbox_address` (a connection's `sends_as`), which Gmail is asked for at every pass. A letter
  goes from its row's `from_address`, else a personal mailbox's default or a shared one's own, with the name beside it.
- A letter whose mailbox must be connected again waits for it. `e.WritersHear(purposes…)` rings `unsent` for whoever wrote
  one that could not go; the app draws that kind, `from_another` and `passwords_off` beside `mailbox`.
- A connection that ends, by whatever hand, stops its mailboxes and drops their keys (`connection_ended`), and somebody who
  leaves takes their own with them (`user_left`).
- An address header is read with `ParseAddress` and `ParseAddresses`, never `net/mail` alone: a long one costs its square.
- A mailbox that must be connected again rings its person with the kind `mailbox`, whose line the app draws.
- A notice goes by mail to whoever chose that, or unless they said no for the kinds in `ByMail`;
  `Wording` writes a kind's letter. With `e.Gathers` what someone is told of one record within a while leaves as one
  letter, written as it leaves for what they may still see and still want, and a second after the write for the kinds `AtOnce`.
  Its `Shown` is the letter a test sends.
- `e.Tells(object)` leaves telling people of an object's changes to the app, which calls `w.Ring`; `e.Apart` keeps
  kinds in the bell's second tab, `e.NoticeSays` fills in what each says, and `e.Watching` says who may have someone
  else follow a record.
- `ByHost` is the road through the host's own mail, `e.Host`, once an app sets one. It writes to this app's people only.
  `MailState` says how letters leave and what came of them; with no road nothing is written and nothing fails, and a screen
  that asks for mail says so by `e.Mails`. A letter nobody wrote by hand that waits a day for a road is let go. `e.FlowsList` draws
  what a flow's mail lists.
- `e.Answers(func(w, reply) (item, error))` takes a person's answer to a notice: the one it was sent to,
  vouched for by the system it arrived at, in their own thread, once, and never an automatic reply. The part
  writes it as that person and gives back the item; its files are kept on it. An app that takes answers has
  each person's mail about one record in one thread, kept in `external_ref` as `mail:<person>:<message id>`.

## What is saved and shared

A report, a dashboard and a list view are saved things: each has an owner, whom it is shared with
(`share`) and who starred it (`star`). `engine/share.go` is asked by every road. `e.Saves(Thing{Kind,
Table, Page, …})` makes one of an app's own table, which has an `id`, a `name` and a `user_id`: then
`e.Thing` and `e.Changing` say who may open and change it, `e.Giving` who may give it away or throw it away:
its owner, or an Admin, and never whom it is shared with. A share to change gives a role that changes no
record nothing more than reading. `/api/shared/{kind}/{id}` shares it, and `<app-share>`, `<app-shares>`, `<app-shared>` and `<app-star>` (`web/share/`) are its marks.
`e.ToAll` says who may share a kind with everyone. With `Called`, what one of the kind is, "Search or go to" finds each by its name.

```go
e.SharedWith(engine.Audience{Kind: "crew", Label: i18n.T("crew.word", "Crew"),
	Named: `SELECT id, name FROM crew_row`,
	Among: func(v *engine.Viewer, _ string) string { return fmt.Sprint("SELECT crew_id FROM crew_member WHERE user_id = ", v.Self()) }})
```

`Named` is each there is, `Among` the viewer's own, `Offered` those a person may share with, where that is
not all. Everyone, a person and a team are there already.

A report an app computes is asked, saved, filtered, shared, exported, sent and put on a dashboard as any
other. `Run` reads as the viewer does and gives rows; the records behind a point are what it handed to `Behind`:

```go
e.Reports(engine.ReportKind{Name: "laying_up", Title: i18n.T("laying_up.title", "Laying up"), About: i18n.T("laying_up.about", "Boats still afloat, day by day"),
	Object: "boat", Chart: "burn", During: "this_quarter", Reads: "stage_id",
	Inputs: []engine.Question{{Name: "berth", Label: i18n.T("laying_up.berth", "Berth"), Type: "lookup", Lookup: "berth"}},
	Run: func(ctx context.Context, a *engine.Asking) error {
		a.Levels = []engine.Level{{Label: "Day", Kind: "date", By: "day"}}
		a.Values = []engine.Figure{{Label: "Afloat", Kind: "number"}, {Label: "Guide", Kind: "number"}, {Label: "New", Kind: "number"}}
		a.Row(engine.Key{Value: "2027-05-01"}, engine.Behind([]int64{4, 9}, 2, 2.0, 0))
		return nil
	}})
```

- `How` says how its figures are worked out, behind an (i) beside its title. Where `Off` says so it isn't offered.
- `engine.Point(n, func() []int64, …)` is a point whose records are looked for only once it is pressed; `a.Of(ids)` then says which it is all of.
- `e.Talked(ctx, v, ids)` counts the notes on records that the reader may hear, and who wrote them.
- `a.Like(ctx, engine.Report{Rows: …, Chart: …})` answers with a report of the records themselves, narrowed as this one was asked.
- An input's `Type` is a field's, or `object`, `field` (one of `Lookup`'s fields, of the types in `Of`), `stage` (a stage of `Lookup`), or `saved` (a saved thing of the kind `Lookup`). `Blank` says
  what it means left empty, and with `Several` it is told more than one, a `[]string` in the order they were chosen.
- `e.Queries("boat", func(ctx, v, query) ([]Filter, error))` reads an app's own query language: any report of boats is then narrowed by
  its `query` too. In the browser `add('report', '*', { query: Bar })` is the bar it is written in, given `query` and `said(query)`.
- `add('report', 'boat', { opens })` opens the records behind a point the app's own way. A point (`Cell`) may carry the `Query` that finds the same.

`a.Query` is the saved filters as a query, `a.Inputs`, `a.From` and `a.To` what was asked. `e.List`, `e.Turns` and
`e.Spans` answer it. What each chart reads of a row's values:

| `Chart` | Values |
|---|---|
| `burn` | rows by day, each as the day ended or as it was at `Key.On` a moment: left, the guide, what the scope changed by; `a.Marks` are days to draw a line at |
| `bands` | rows by day, a column for each band |
| `dots` | the figure, its rolling average, the band's low and high; `Key.On` is the day, `Key.Tone` `late` an outlier (`UsualOf` works all three out) |
| `bubbles` | a row each: how far right, how high, how large |
| `pairs` | two columns, each bar with the records behind it, or two figures; `a.Usual` is drawn across |
| `heat` | rows and columns |
| `calendar` | rows by day |
| `road` | `Key.On` or a date, `Key.Tone` `done` or `late`, and a percent if there is one |

The older ones (`bars`, `line`, `ring`, `number`, `table` and the rest) take any report. `a.Tell` says a line on it.

A tile of a dashboard is a gadget: a saved report, a list, my records, what I watch, the activity, starred views, a
note, and what an app registers with `e.Gadgets(engine.Gadget{Kind, Title, About, Inputs, Run})`, whose answer the
part `add('gadget', kind, { body })` draws in the browser. The body takes `data`, and `width` where the part says `sized`.

## Rich text

A document is `rich.Doc`'s JSON (`rich/`): what a field of `define.RichText("plan", "Plan")` holds, and a
note that says more than plain words. A person's screen is given the document. An agent, a key, a flow and
an export are given Markdown and give it; `?rich_text=document` on their request asks for the document.
Lists, searches and filters read its words. A mention in it reaches the bell of whoever may read it.

A mention may be of a record: `{person}`, `{team}` or `{record}`. Its name is nowhere in the text. `Trait{Sign: "#"}` puts a sign
before it, and has what mentions one found by the name it has now, by whoever may see it. To anyone else it is
"a private channel", by the object's label. A page has the names by itself and follows a rename. In an app's engine:

- `Reading.Text`, for what all who read the item may see, says only `#channel`. `Reading.Sought` is what its words' index is given,
  or an index of the app's own takes `reading.Records()`, and asks `e.RecordsCalled(ctx, v, word)` which are meant by a word;
- `e.WordsFor(ctx, v, body, doc)` is what was said in plain words as somebody may read it, for an excerpt, a notice or a letter, and
  `e.NamesFor(ctx, v, docs…)` what `Markdown`, `Plain` and `HTML` take.

In an app's engine:

- `e.Keyed(engine.Keys{Pattern: "[A-Z]{2,10}-[0-9]+", Find: …, Link: …})` makes a record's key a link wherever
  it is written, struck once the record is over;
- `e.KeptTo(engine.Teams, engine.Roles(titles))` lets a note be kept to a team or a role the writer is
  in, or to an `Audience` of the app's own, the same as things are shared with; `Among` is told the record the note
  is on, and `Offered` leaves out what its writer may not keep to. Every road reads the one rule in `engine/kept.go`; whoever wrote it reads it, an admin doesn't;
- a note `Answers` another: it is one more item of the same conversation, one level deep, so its readers are that note's. A `Spoken` says
  whose it is a reply to, a timeline has them as `replies`, and a `TalkKind` whose `replies` is true has the button for one;
- a write that takes words takes a `Prose`, and `w.Reads(prose)` gives its plain words and its document.
  `w.Note` does all of it; a kind of item an app writes itself calls `w.Takes(item, reading, …)` after.

On an app's page:

```html
<app-read [doc]="r['plan']" [may]="may()" (ticked)="save($event)" />
<app-rich-field object="visit" [rec]="r" [field]="f" [may]="may()" (saved)="show($event)" />
<app-editor label="Plan" [value]="plan()" [around]="records.around('visit', id)" (changed)="plan.set($event)" />
```

- `editor/read.ts` draws a document, in a list too, and has none of the editor's code;
- `editor/field.ts` is a record's field whole: read, ticked, written in place, its draft kept, saved, and
  a change made meanwhile shown;
- `editor/editor.ts` is the box alone, for a form of an app's own. The code behind it comes with the first
  one shown. `around` is where its files go and whom `@` finds; without it there are neither. `editor/draft.ts` keeps a draft;
- a record's page has the notes' box and timeline already. A `TalkKind` whose `oldestFirst` is true starts
  with the oldest, its box at the end; one whose `faces` is true draws who said it in place of a glyph, one whose
  `tabs` is true shows one of its `filters` at a time, and `words` names what it writes;
- `web/package.json` of an app needs the `prosemirror-` packages at the CRM's versions.

## A line at a time

`editor/line.ts` is the box of an app whose people write to each other: the same document, in another dress.

```html
<app-line #box [placeholder]="'Message #' + c.name" [draft]="'channel:' + c.id" [pickers]="pickers" [put]="put" [enter]="enter()"
  (send)="post($event)" (typing)="tell()" (keydown.arrowup)="box.bare() ? changeMyLast() : undefined" />
```

- `(send)` gives `{doc, plain, files, went}`. The box keeps it all until `went()`, and for good where told `went(false)`; what is typed meanwhile
  stays either way. A file of `files` has its `name`, `seen` (a picture of it, there at once) and `put`, a promise of what it became here,
  which may still fail. `part()` is how much of it is there, and one that was cut off is `failed()`: `again()` sends it anew, as its button does.
- `put` takes a file, as an `Around`'s does, and says with `tell` how far it is; without it there are no files. 20 go with one message.
  `attach(files)` is for what is dropped elsewhere on the page, and `[draws]` a component that takes `held` and draws one that is no picture.
- `(pasted)` hears of a paste of eight lines or more, with the `language` where the editor it came from says it: `back()` takes it out again.
- A picker is `{sign, find, draw?}` for `@`, `#`, `:` or `/` (at the start alone). `find` answers from memory where it can. A choice `puts` words, or a
  node such as `{type: 'mention', attrs: {person: 12}}`; `{name: 'here'}` is a mention of nobody. `draw` is a component that takes a choice as
  `found`, and what it needs besides goes in the choice's `of`. With no picker for `:` it has the emoji's.
- `draft` is a place, a short name of the app's own. What is typed there is in the page at each letter, on the server once the hand
  rests, and at the person's other pages (`Drafts`, whose `places()` are where something waits). Nobody else ever reads it, an Admin included, and no tool does. Once
  a message went its draft is gone. `value` is what the box begins with in place of one: a message being changed.
- `adds` are more choices of its plus, `later` those of the arrow beside Send, each given what is sent. `[above]` and `[under]` in it are lines over and under the words, and
  anything else stands beside its buttons. `fill({doc, files})` puts what was sent back into it, and `bare()` is true while nothing is in it.
- `a.Setting(app.EnterSends)` lets each person choose whether Enter sends (`enter_sends`), and the app hands it on as `enter`: `sends` or `breaks`.
- Its code is a chunk of its own, asked for as soon as a page that has one is read. Until it stands a plain box takes the words.
- With a choice that `puts` `{type: 'mention', attrs: {record: 17}}`, `#general` is drawn with the picker's sign at once.

Its keys follow the habits of Slack, and the CRM's own editor keeps its other ones:

| Typed | Is |
|---|---|
| Enter | sent; in code a line. With `breaks`, and always on a touch screen, a line |
| Mod+Enter | sent, from anywhere |
| Shift+Enter | a line: the next item, more of a quote or code. On an empty item it leaves the list; code and a quote are left by the third |
| Backspace at a line's start | out of the list, the quote or the code |
| `*a*` or `**a**`, `_a_`, `~a~`, `` `a` `` | bold, italic, struck, code; nothing between backticks is read |
| `- ` or `* `, `1. `, `> `, three backticks, `# ` to `### ` | a list, a quote, code, a heading |
| Mod+B, I, U; Mod+Shift+X, C, U | bold, italic, underlined; struck, code, a link |
| Mod+Shift+7, 8, 9; Mod+Alt+Shift+C or Mod+Shift+Enter | numbers, bullets, a quote; code |
| Mod+Shift+F | the Markdown chosen, or all there is, is read |
| Mod+Z right after a sign | the sign as it was typed |

While it is written each line is a paragraph; `line-shape.ts` makes them one with breaks, and an empty line parts two. Pasted Markdown is
read, but not with Shift held. `web/e2e/box.spec.ts` in the CRM has each key and paste with what it leaves, on a page of its own (`npx ng build box`).

## Emoji

`web/emoji/` has everyone's, from open data as text the first load knows nothing of (35 KB beside it, as much again for Polish),
drawn by the device. Their names are those people type elsewhere. `cmd/emoji/make.mjs` makes the data anew.

```html
<app-emoji-picker (picked)="put($event)" />   <!-- in <app-pop look="pop ep-pop">: 🎉, 👋🏽 or :party: -->
<app-emoji [is]="reaction.emoji" />            <!-- any of these, drawn -->
<app-read [doc]="m.doc" [large]="true" />      <!-- a message of emoji alone is large -->
```

- A company's own is `:party:` wherever it is kept: a node in a document, plain text from an agent, a reaction. `inject(Emojis)`
  finds, names and counts them; `often(3)` are the three a person uses most. Their tone and those are `me.emoji`.
- `e.Face(ctx, said)` is what a reaction is kept as, whatever name it was given by; it refuses what is no emoji. `e.EmojiBy(func(v) bool)`
  says who of everyone doesn't add one, and `e.AddEmoji` is how a move brings them.
- `faces.json` and `words-pl.json` hold a group a paragraph, in the same order: the emoji, `~` where it takes a tone, `^17` for a
  set too new for some devices, its names, and after `|` its words. `web.Files` has them for Go.
- Windows draws no flags: there alone, `flags.woff2` is asked for by the first one on a page.

## Pictures

`web/pictures/` draws a picture again before it is sent, off the page's own thread: 2,560 pixels at most, WebP or JPEG, whichever is
smaller, under 400 KB, upright, without its place and camera. `around(…).put` does it for every box; `put(file, true)` sends the
original. `ready(file)` does it alone. What is small already and tells nothing goes as it is, and so does what moves. A picture
the browser can't open, as HEIC outside Safari, goes as a file as it came, and the person is told what it tells.

- `FileInfo.picture` is its size and whether it moves, and `/api/files/{id}/small` a small one, or the picture itself where it has none.
- `<app-pictures [files]="files" />` shows several together, and `<app-picture [file]="f" />` one: small ones alone, in the room they
  will take. One that moves has a button that stops it, and stands still from the start for whoever asked for less motion.
- `e.AddFile` and `e.DraftFile` take an `*engine.Picture` last. The small ones gather by the hundred into files (`engine/pictures.go`).

## An app's screens

Angular compiles an app's own folder, so an app holds copies, which `go run
github.com/llocal-app/crm/base/cmd/copy` writes from its root: `web/` to `web/src/app/base/`, every
language but English to `web/src/app/words/`, and the kit's design system to `web/src/app/ui/` and
`web/src/styles/`. An app's test calls `copies.Differences(".")`, which names each file that is not its
source's copy, and the source to change.

What a page of an app's own is made of:

- `<app-change object="visit" [rec]="r" [field]="f" (saved)="show($event)" (closed)="shut()" />` (`form/change.ts`) is one
  field changed where it stands: saved when left, and a change made meanwhile shown beside one's own. `among` gives a
  lookup its choices. `<app-input>` alone draws every kind of field, several records, a length of time and an exact number too;
- `<app-present object="visit" [id]="id" />` (`record/present.ts`) is who else has the record open;
- `api.spelled(seconds)` and `api.seconds('1d 4h')` write and read a length of time in the company's own days;
- a box that is read as one types in it (a length of time, an amount, a whole number) takes `[typed]` (`form/typed.ts`), never
  `[value]`: what is typed stands until the box is left. Its journey types key by key, since `fill` never shows it.

**A frame of the other kind.** An app starts with `App` (`shell/app.ts`), a row of tabs over the page, or, where it stays open all day,
with `Rail` (`shell/rail.ts`): `bootstrapApplication(Rail, …)` in `main.ts` and `main.server.ts`, so neither carries the other. A bar of places
at the far left, the list each brings, whose width its reader drags, the page, and a pane beside it; on a phone each is a screen, and the
first three places are the dock, with Search and More. The manifest's `rail` says what stands in it:

- `places`: a `Page` with a `glyph`, the `list` it brings (`wide` where its lines have more than one row) and its `count`, a number that waits
  for the person or `true` for something new, which may inject and read signals. Where nothing leads, More does: the app's other pages,
  the bin and Setup, whose pages are then the list;
- `panes`: what may stand beside a page, by the name the address says it with. `[queryParams]="{ thread: 17 }"` opens the one called
  `thread`, whose input `of` is 17, and Back closes it;
- `makes`, what New makes; `face` and `mine`, the person's picture and what it opens, where the app has its own.

A route whose page fills the white sheet, with a head and a foot of its own, says `data: { fills: true }`: it is a column, and what scrolls in it
is `.scrolls`. On a phone its head has a button that calls `inject(Places).back()`, and there is no dock under it. Any other page stands
on the ground as it does under tabs. A list's head is `.rail-head`, a line `.rail-way`. `web/example` in the CRM is one whole, over
`cmd/harbor`, and `web/e2e/rail.spec.ts` its journey.

**Light and dark.** Every colour is a name with two values: the kit's in `styles/tokens.css`, whose second values are in `look/kit.css`, and
the foundation's own in `look/colours.css`. A screen writes a name, never a colour; an app's own names go in one sheet of its own, both values
side by side, called `colours.css`. `copies.Colours` finds a colour written by hand, and `look/contrast.mjs` holds each word to 4.5 and each
mark to 3 on what it stands on, in both looks and under any accent. The rules that keep both readable:

- on `--accent-fill`, words and marks are `--on-accent`; on `--ink` or a status (`--good`, `--warn`, `--bad`) they are `--surface`, and on
  `--chart-warn` `--on-bright`. What is drawn in the accent and has no words on it, a bar or a dot, is `--accent-mark`;
- a colour mixed with a surface, the ground or the ink is mixed `in oklab`: in oklch a grey turns the hue;
- a shadow is `rgb(var(--shade) / .1)`; what stands up from a wash, the chosen one of a few, is `--raised`; what floats over the page in
  either look, a toast or the bar for the rows picked, is `--float`; what lies on the page and is dark in either, an agent's tile or a chart's
  tip, is `--night`; what shows as its reader outside will see it is `--paper`, or `data-look="light"` on the whole of it;
- a picture somebody gave keeps its colours, and one that may be drawn on nothing, a logo, stands on `--plate`;
- a colour by its hue is `oklch(var(--hue-wash) var(--h))`, and `--hue-ink` on it.

An app asks for dark with two lines of its `index.html`: a script that sets `data-look` on the page before its first paint, and a `theme-color`
whose own `data-look="dark"` is what has the build put the dark values into the styles that paint is made with. An app without them stays
light. `inject(Look)` (`look/look.ts`) has the person's `choice`, kept for them as the setting `look`, and `choices` (`look/choices.ts`) are
the three to offer, as each person's menu does.

A page adds what it does to "Search or go to" while it is open: `inject(Commands).add(() => […], inject(DestroyRef))` (`shell/commands.ts`). A
record's page says what its head and its menu offer.

A handler in a template that gives back `false` stops the key or the press it heard, so none is written `when() && act()`:
Tab on such a button goes nowhere. It is `when() ? act() : undefined`.

A page that would lose something unsaved says so with `Leaving.hold` (`web/leaving.ts`) and has `canDeactivate: [leaves]` on its
route; the frame asks.

`configure(manifest, routes)` (`web/config.ts`) is an app's whole `appConfig`; a route of its own comes
before the shared one at the same path. The manifest (`web/manifest.ts`) says the app's name, glyphs,
words, docks, menus and Setup pages, and what the catalog can't about each of its objects (`bare`: a
notice names it without its tile, and a list draws it with its tick; `keyed`: a notice has its key before its title).
`hears` is where someone chooses what they are told of. `wordless` leaves the app's mark alone at the top left; an app of
`apps` with `tabs` has those pages for its row; `makes` is the one thing New makes, and `beside` a
component drawn on every page; `tones` says how a stage's category is coloured. A glyph of
an app's own is a row of the manifest's `glyphs`, drawn in the app's sheet and named in `OwnMeanings`.

Where a record can hold a phone number, one pressed on a computer opens in the app the person calls
with (`shell/dial.ts`), and `Dial.called` says which was, for a part that writes the call down.

What one object or one app does its own way is a part, registered by place and object, `'*'` being
every object with none of its own: `add('record', 'visit', Visit)`. Each place's type is in the file that
reads it, and the manifest's `parts` names the file that registers a place, loaded with the first screen
that needs it, so the first load carries none.

Words the app's people know by another name are said its way: `says({ 'flow.on.made': () => t('visits.created', 'is created') })`
(`web/i18n.ts`), by the key here, from the file of the part whose screens say them. A thing that goes by another name everywhere is
said in one place for the screens, `calls` in the manifest, and in one for the server, `i18n.Calls`; the catalog's test then asks the
app's other languages for each sentence it changes.

| `parts` | Places | What they are |
|---|---|---|
| `list` | `list` | a `ListKind`: what is done with the rows picked, a column, a panel |
| `list` | `value` | the app's own drawing of an object's fields, by name, wherever a value shows: a component that takes the record as `rec`; `edits` where it changes the field itself |
| `record` | `record`, `row` | a `RecordKind`: the head's acts, the lists and their lines |
| `search` | `hit` | a search result's own line |
| `launch` | `launch` | a record in "Search or go to" drawn the app's own way: the component `is` takes it as `rec`, with what was typed as `q`, and `reads` names its fields |
| `launch` | `commands` | what "Search or go to" does from anywhere as it is typed, as New lead: a function that gives them, each only while it may be done |
| `bell` | `notice` | a kind of notice's glyph, line and link |
| `report` | `report`, `gadget` | the field a quota is set on, what its hours count; how a gadget of its own is drawn |
| `same` | `same` | what a merge shows, and which rules may merge alone |
| `setup` | `setup`, `stages`, `flows`, `agent`, `move` | Setup's order, tiles and words, an object's stages, a flow's own steps and triggers, the agent's lines, the systems a move comes from |

`same`, `setup`, `flows`, `agent` and `move` are for the whole app, and each needs its `'*'`. An app without `same` merges nothing:
its server says `a.Without("/api/same", "POST /api/records/{object}/{id}/merge")`, and its manifest leaves out `duplicates`.

A box a secret is pasted into is `<input (appSecret)="…">` (`marks/secret.ts`), never a plain password box: an agent that reads the
page would read what is in one.

## An app's server

```go
func main() {
	i18n.App = i18n.T("app.name", "Harbor")
	app.Run(app.Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Words: words, Skills: skills,
		Engine: []func(*engine.Engine){boats}, Parts: []func(*app.App){tides}})
}
```

`Name` goes where the engine puts it, and into `describe_harbor`, `HARBOR_CLOCK` and the skills' prefix.
A part takes the `App` before the shared routes are made, and gives it what is the app's own:

- a route, `a.Get(path, a.As(func(v, r) (any, error)))` or `a.Stream` for a download, and `a.Tool(route, …)`
  beside it. An app's own route, or its own tool on a route, stands in for the shared one; `a.Adds(tool, …)`
  adds words and arguments to a shared tool, and `a.Alias` gives one an old name. An agent takes 32 KB at once: a reading tool with
  nothing to narrow it by takes `rest`, and gives a longer answer a piece at a time (`long.go`);
- what changes a whole thing says so in its tool's words, or keeps what it isn't sent: an app's own company settings do (`ownOf`);
- `a.Without(route, …)`, the shared routes an app has no use for, or all that start with a path, and their tools;
- `a.Places`, `a.PlacesOf` for those that hang on who looks, and `a.Elsewhere` for "Search or go to" (its All results go where the manifest's `results` says), `a.Seen` for where a person sees what a tool did, the most of its route first;
- `a.Machines(routes…)`, which of its routes a machine's key may call under `/api/v1`; the tools on those that change something are
  what a linked app's flows may use, in the roles `llocal.json` gives as `link_roles`;
- `a.Setting`, one of a person's own settings; `a.Staged(objects…)`, whose stages ask for what they need;
  `a.Act`, an object's one next act; `a.Draft`, a kind of thing a move drafts;
- `a.SettingWords`, what its settings are called in the sheet of the audit trail;
- `a.Home`, `a.Ready` (reports and dashboards), `a.Checklist`, `a.Beside` (what a report's
  answer carries with it).

The roles are `llocal.json`'s. `admin` may do everything, and a `manager` reads what their teams' people have.
In a tool's words `{app}` is the app, `{name}` its name, `{roles}` its roles and `{objects}` its first objects.

## Words

- `{app}` in a message is the app's own name, which it gives as `i18n.App`; `{app, upper}` starts a
  sentence with it.
- Catalogs are layers: `base/i18n/<lang>.json`, and over it an app's `i18n/<lang>.json`, which its
  start lays with `i18n.Lay(files)`; `i18n.Catalogs` is these files.
- A word goes where its code is: `i18n.T` in `base/`'s Go and `t()` in `base/web` are the
  foundation's. A key both say is the foundation's alone, with the same English.
- `I18N_WRITE=1 go test -run TestTheCatalog ./app` extracts every `en.json` and moves a message's
  translations with its code. Then translate what it says a language lacks, and run `base/cmd/copy`.
- An app's test names its layers, lowest first: `words.Hold(t, said, layers...)`. An app that has the
  foundation as a dependency lists its own alone and gives `maps.Clone(i18n.English())`, taken before
  it lays its own, for `said`.
- `words.Swept` fails on words written any other way; a layer's `unconverted.txt` lists the files
  still to do.
