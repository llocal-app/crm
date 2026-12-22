# Every language and place

The CRM is written in English and built so that any language can be added as a file, any
company can work in its own currency, time zone and calendar, and a right-to-left language
needs no second style sheet. This is how, what was rejected, and what is left to do.

## 1. Screen text

**A message is a key and its English, written where it is used**:

```html
<h2>{{ t('bell.title', 'Notifications') }}</h2>
<crm-state [line]="t('list.none_yet', 'No {plural, lower} yet', { plural: o.plural_label })" />
```

`t` (`web/src/app/i18n.ts`) looks the key up in the person's catalog and falls back to the
English beside it. Patterns are ICU MessageFormat, the subset both sides implement:
`{name}`, `{n, number}`, `{n, number, percent}`, `{label, lower}`,
`{n, plural, =0 {…} one {# …} other {# …}}` (CLDR's categories, from `Intl.PluralRules` in the
browser) and `{s, select, a {…} other {…}}` for anything chosen by a value, gendered or not.

A sentence that holds an element (a face, a record's tile) is still one message; the
language decides where the element goes, and the template draws each piece:

```ts
parts('bell.line', '{actor} updated {record}', { actor: slot('actor'), record: slot('record') })
// → [{ slot: 'actor' }, { text: ' updated ' }, { slot: 'record' }]; in Polish the order is its own.
```

**Catalogs**: two layers of `<language>.json`, the foundation's in `base/i18n/` and the CRM's in
`i18n/` over them, each a flat object of key to pattern and an `@` header. A key is in the layer
that says it, and the foundation's where both do. `en.json` is never edited:
`I18N_WRITE=1 go test -run TestTheCatalog ./app`
extracts it from the code (the TypeScript's `t`/`parts` calls, the Go's `i18n.T` calls and
the server templates' `{{t .Lang …}}`). Every other file translates some of its keys.

**Loading**: English costs the first load nothing beyond the code it was already in, since the
words stay in the chunks that use them. Another language's catalog is one lazy chunk
(`import('../../../i18n/pl.json')`, hashed and cached for good), fetched only when the person's
language is set to it. While it loads the screen stays in the language it was in, and then every
word changes at once (the catalog and the language are one signal's change). `localStorage`
remembers the last language so a return visit can ask for it first.

**Measured** (`ng build`, production): the first load went from 464.92 kB to 472.62 kB raw
(114.37 to 116.47 kB sent), under the 480 kB warning: the catalog code, the locale-aware
formatters and the keys beside the English. The slice's Polish catalog (187 messages) is a
9.9 kB chunk, 3.6 kB compressed; a whole catalog for every screen will be about 3,700 messages,
near 200 kB raw and 70 kB compressed, fetched once, cached, and never for an English reader. Splitting it by area (shell, records,
setup) is a later choice if that ever matters; the key's first word already names the area.

**Rejected**:
- *Angular's own i18n* (`i18n` attributes, `$localize`, `ng extract-i18n`). It is the
  separate package `@angular/localize`, not installed here and not allowed in without need. Its
  documented model is one build per language (`"localize": true`), which breaks one binary and
  one build serving every company; its runtime mode, `loadTranslations`, must run before the
  app starts and, as its documentation says, "does not provide dynamic language changing without
  refreshing the browser". Its message ids are hashes of the English, which the Go server
  cannot share, and its XLIFF is a second format beside the server's.
- *English as the key* (gettext style): a fix to the English orphans every translation, and
  one English word ("Close", "Open") means different things in different places.
- *All English in a JSON file loaded at start*: the first load would grow by the whole
  catalog for every reader, or every screen would wait on a fetch.

## 2. Server sentences

The engine says a refusal as a message, never as words: `refusing(400, i18n.T("approval.waits",
"…", "whom", name, "days", 3))`. `engine.Error` carries the message; `base/app/route.go` says it at the
edge in the reader's language (`a.say`), so the body stays one sentence a line for tools,
agents and logs. Beside it, `X-Said` carries the pattern in that language and the values, and
the screen (`refusal()` in `api.ts`) renders it itself, so a number, a date or an amount is
formatted the screen's way. The customer's pages (`help.go`, the booking pages) and outgoing
mail are rendered on the server from the same catalog. One format, two readers: the Go side is
`base/i18n/i18n.go` (embedded catalogs, the same subset of MessageFormat, CLDR's plural rules and
number separators for the languages it has, the pseudo-locales).

Go has no locale data without a new module (`golang.org/x/text`), so the server formats only
what it must: numbers with each language's separators (a table, a line a language). Dates and
money inside server sentences are a sweep item (section 8): they travel as values in `X-Said`
for the screen; for mail, the plan is month and day names as keys in the catalog itself
(`format.month.1`…), so a catalog carries what the server needs to write a date.

## 3. Whose language, whose place

| What | Whose | Where it comes from |
|---|---|---|
| Language | the person's | `user_setting.language`, else the browser's `Accept-Language` where the company offers it, else `company.language` |
| Languages offered | the company's | `company.languages` (`["en"]` until it turns more on) |
| Time zone | the company's, a person's own where set | `company.time_zone`, `user_setting.time_zone` |
| Currency | the company's | `company.currency`, `currency_digits` |
| Fiscal year | the company's | `company.fiscal_year_month` |
| First day of the week | the company's, else the reader's language's | `company.week_start`, else `Intl.Locale.getWeekInfo()` (`weekStarts()` in `format.ts`) |

`base/app/languages.go` resolves it (`i18n.Pick`), the catalog sends it as `me.language`, and the
screens follow it. A customer on the help center or a booking page has no choice of their own:
their browser's language where the company offers it, else the company's. The person's menu
lists the offered languages by their own names only when there is more than one, and a choice
is kept for them (`PATCH /api/me/settings {"language"}`) and changes the page where it stands.
The pseudo-locales can be chosen through the API, never from a menu.

## 4. Formatting

`web/src/app/crm/format.ts` takes the language from `i18n.ts` and keeps one formatter of each
kind a language: dates and times (`when`, `dayIn`, `fullDay`), relative days (`Intl.
RelativeTimeFormat`: "Yesterday", "in 15 days", "wczoraj", "za 30 dni"), numbers (`num`),
percents (`pct`), lengths of time (`span`, unit formats: `3h 20m`, `3 godz. 20 min`), money
(`money`, `short`, always with the currency's code beside the amount), lists (`list`: "A, B
and C"), sorting (`collate`, `Intl.Collator` with numeric order) and searching (`fold`: case
and accents aside). Typing a day (`dayOf`) reads the person's month names and day-month order
as well as English.

**Money** is a whole number of the currency's smallest unit, and today every amount in the file
is in `company.currency`. A second currency later is an addition: a `currency TEXT` column
beside each money column (or on the record, as Salesforce's `CurrencyIsoCode`) defaulting to
the company's, `currency_digits` read per currency (from `Intl.NumberFormat(…).resolvedOptions()`
or ISO 4217's table), and a table of rates by day for reports that add amounts of two
currencies. Nothing in the screens assumes one: `api.money(minor)` is the one door, and it
already passes the currency.

**Names**: a person's name is one field, shown as written. `first()` (a button's "Call Bo")
takes the first word only for names written with spaces, and the whole name for one written
without (Chinese, Japanese, Korean). A name order (family first) per person is a later column.

## 5. Right to left

`dir` and `lang` on `<html>` follow the language. One style sheet serves both directions when
it says sides logically (`margin-inline-start`, `inset-inline-end`, `text-align: start`,
`border-start-end-radius`), and an arrow that points onwards flips under `[dir=rtl]`.
Measured: the CRM's own CSS uses physical sides 387 times in 28 files (`crm/setup.css` 68,
`crm/record.css` 41, `list.css` 33, `reports.css` 31, `crm/flows.css` 27, `search.css` 20, …),
its components' inline styles and positions 33 times in 16 files (`crm/pop.ts` places
popovers by left and right), the kit's styles 24 (the kit's to change, not the CRM's), and 19
lines already say sides logically. The help center's style is converted. The pseudo-locale
`ar-XB` lays the slice out right to left with English words, and the proof photographs it
(`32-rtl-*`): flex rows mirror by themselves; the physical margins and the popovers'
placement are what the sweep converts, file by file with its screens.

## 6. Content in more than one language

What a customer reads (articles, replies, templates, forms, the help center) will exist in
several languages. The design, for when it is built:

- **Articles**: a `language TEXT NOT NULL DEFAULT 'en'` on `article` and a
  `translation_of_id INTEGER REFERENCES article(id)` tying each translation to its source; the
  slug unique per language (`UNIQUE (slug, language)`). The help center shows the customer's
  language's version, else the source's.
- **Saved replies, mail templates, macros**: the same two columns; the composer offers the
  version in the case's language (`support_case.language`, set from the first mail's
  `Content-Language` or the contact's).
- **Forms**: the labels are the catalog's fields' labels (section 7); a form's own words
  (thanks, consent) a JSON of language to text.
- **A contact's language**: `contact.language` and `lead.language`, picked up by forms and the
  help center, so a reply, a template and a survey go out in it.

Nothing of this is added now: in SQLite a column with a default is added in an instant later,
and a unique index is dropped and made again in one migration. What would be expensive later
is content written with no way to tell its language; until a second language exists, all of
it is the company's language, which the new `company.language` now records.

## 7. The company's own words

Object and field labels, picklist values, stage and pipeline names, view names and report
names are the company's data, in the company's language, and pass through screens as values,
never as keys. When a company works in two languages, a label is translatable by the company:

```sql
CREATE TABLE label_translation (
  kind      TEXT NOT NULL,  -- 'object', 'object_plural', 'field', 'picklist_value', 'stage', 'view'
  ref_id    INTEGER NOT NULL,
  language  TEXT NOT NULL,
  text      TEXT NOT NULL,
  PRIMARY KEY (kind, ref_id, language)
) STRICT, WITHOUT ROWID;
```

The catalog is sent with labels already in the reader's language. Picklist values are stored
by their value, which never changes, and shown by their label, so a translated label changes
nothing stored. The standard objects, fields and views that every CRM starts with take their
labels from the message catalog (`object.opportunity.label`…) until the company renames one.

A message never inflects a company word: Polish cannot decline "Szansa" from a value, so the
Polish catalog writes around it (`Nie ma jeszcze rekordów: {plural}`), and English lowers it
only with `{label, lower}`. A person's name is not declined either: Polish puts it where no
case is asked of it (`… Zatwierdza: {whom}.`), not after "przez", which would need "Toma".

## 8. The sweep

The tripwire (`TestNoWordsOutsideTheCatalog`) finds words written outside the catalog in
screens (template text, the attributes people read, prose literals and sentences joined in
code) and in the server (refusals, `Error` texts, field errors, page templates). Each file it
finds them in is listed in its layer's `unconverted.txt` with its count today; the words they
hold may only get fewer. It counts 3,585 words in 141 files. Each group below is
files no other group touches, so they can be converted in parallel:

| Group | Files | Words |
|---|---|---|
| 1. A record and its parts: `record.ts`, `crm/about.ts`, `timeline.ts`, `composer.ts`, `form.ts`, `input.ts`, `value.ts`, `closing.ts`, `convert.ts`, `merge.ts`, `approvals.ts`, `marks.ts`, `keys.ts` | 13 | 411 |
| 2. Everyday: `home.ts`, `tasks.ts`, `calendar.ts`, `forecast.ts`, `search.ts`, `bin.ts`, `app.routes.ts`, `api.ts`, `crm/first-run.ts`, `day.ts`, `board.ts`, `filters.ts`, `saved.ts` | 13 | 297 |
| 3. Service: `case.ts`, `desk.ts`, `article.ts`, `knowledge.ts`, `crm/reply.ts`, `crm/support.ts` | 6 | 401 |
| 4. Reports: `report.ts`, `reports.ts`, `reports-api.ts`, `dashboards.ts`, `crm/charts.ts`, `crm/report-rows.ts` | 6 | 269 |
| 5. Setup, objects and access: `setup.ts`, `setup-routes.ts`, `setup-objects.ts`, `setup-field.ts`, `setup-types.ts`, `setup-rules.ts`, `setup-formula.ts`, `setup-access.ts`, `setup-seeas.ts`, `setup-audit.ts`, `setup-company.ts`, `setup-storage.ts`, `setup-about.ts`, `setup-removed.ts`, `setup-api.ts` | 15 | 543 |
| 6. Setup, automation: `setup-flow.ts`, `setup-flows.ts`, `setup-flow-words.ts`, `setup-condition.ts`, `setup-pipelines.ts`, `setup-support.ts`, `setup-forms.ts`, `setup-scoring.ts` | 8 | 578 |
| 7. Moving and connections: `setup-move.ts`, `setup-import.ts`, `setup-pull.ts`, `setup-export.ts`, `setup-rebuild.ts`, `connections.ts` | 6 | 320 |
| 8. Customers' pages, mail and chat: `help.go`, `book.go`, `forms.go`, `engine/booking.go`, `public.go`, `compose.go`, `notify.go`, `mail.go`, `slack.go`, `teams.go`, `zoom.go`, `chat.go`, `sequence.go`, `talk.go`, `macro.go` | 15 | 278 |
| 9. The server's refusals: every other `.go` file listed (`base/engine/structure.go` 61, `flow.go` 47, `pull.go` 22, `write.go` 21, `report.go` 20, `samemerge.go` 15, …) | 59 | 488 |

The counts are a floor: the scanner does not see sentences the server builds with
`fmt.Sprintf` or `+` outside a refusal (the bell's notice bodies in `base/engine/notify.go`, a
flow's "Asked Tom to approve" in `base/engine/hold.go` and `flowrun.go`, Slack's "Logged on" followed
by links and "told 3 in Slack" in `engine/slack.go`), nor lowercase fragments kept in a map.
Group 8 and 9 read those by hand.

**Not mechanical**, and to be decided where met:

- *Sentences built from fragments*: `setup-flow-words.ts` writes a flow as a sentence from
  its steps; `crm/filters.ts`'s `words()` writes a filter ("Close date is this month"); the
  timeline's "changed X from A to B"; `report.ts`'s titles. Each becomes a select over its
  kinds, or `parts`.
- *English logic*: `sentence()` in `api.ts` lowers words of a label (English sentence case);
  `lower()`, `plural()` and the `'a'`/`'an'` choices in `crm/about.ts`; `api.ts` picks a lead's
  lost status by the value `'Unqualified'` and the bell reads `approved it.` out of a notice's
  body; `since()`'s callers write "since " before it. Each becomes a meaning (`meaning` on the
  picklist value, a notice's kind) or a message.
- *Words in class names, test ids and keys*: views' `is_standard` names ("All", "Mine",
  "Recently viewed") are stored data; `launcher.go`'s places and their other names are matched
  in English on the server, so search must also match the reader's words.
- *Server sentences with a date or an amount*: `engine/compose.go`'s quote and mail
  sentences, `base/engine/flowrun.go`'s waits, `base/app/schedule.go`'s scheduled mail, `engine/booking.go`'s
  times. On a screen, they move to `X-Said` values; in mail, they need the catalog's month and
  day names (section 2).
- *Tests*: the e2e specs find things by their English names; each group runs its specs in
  English, and a converted screen gets a pseudo-locale photograph like `32-pseudo-*`.

Each worker: convert the files of its group, run `I18N_WRITE=1 go test -run TestTheCatalog ./app`,
take the files off `unconverted.txt` and lower the count `TestNoWordsOutsideTheCatalog` gives, and photograph
its screens in `en-XA`, where any word still plain English is one the catalog missed.

## 9. The proof

`pl.json` covers the slice (the shell, the opportunities list, an opportunity's head, the bell,
"Search or go to", the refusal of a change waiting for an approval, the help center's home). It
is a proof, not a shipped translation, and says so in its header; no company is offered it
unless it turns it on. `languages.spec.ts` photographs the slice in English, Polish, the
pseudo-locale and right to left (`32-*`), switches language where the person stands, and opens
the help center in a Polish browser. `languages_test.go` holds the catalog to the code, the
Polish to its plurals and order, and the server's refusals and help pages to the reader's
language.
