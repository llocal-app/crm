# Every language and place

The CRM is written in English and built so that any language can be added as a file, any
company can work in its own currency, time zone and calendar, and a right-to-left language
needs no second style sheet. This is how, what was rejected, and what is left to do.

## 1. Screen text

**A message is a key and its English, written where it is used**:

```html
<h2>{{ t('bell.title', 'Notifications') }}</h2>
<app-state [line]="t('list.none_yet', 'No {plural, lower} yet', { plural: o.plural_label })" />
```

`t` (`base/web/i18n.ts`) looks the key up in the person's catalog and falls back to the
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
words stay in the chunks that use them. Another language's catalog is a lazy chunk a layer
(`base/web/i18n.ts` and the manifest, hashed and cached for good), fetched only when the person's
language is set to it. While it loads the screen stays in the language it was in, and then every
word changes at once (the catalog and the language are one signal's change). `localStorage`
remembers the last language so a return visit can ask for it first.

A whole catalog for every screen is near 200 kB, 70 kB compressed, fetched once and never for an
English reader. Splitting it by area (shell, records, setup) is a later choice if that ever
matters; the key's first word already names the area.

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
money inside server sentences are still to do (section 8): they travel as values in `X-Said`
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

`base/web/format.ts` takes the language from `i18n.ts` and keeps one formatter of each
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
The pseudo-locale `ar-XB` lays a screen out right to left with English words: flex rows mirror by
themselves, and what does not is a physical side (`left`, `margin-right`) to convert where it is met.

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

## 8. What is left to put through the catalog

`TestNoWordsOutsideTheCatalog` finds words written outside the catalog, in screens and in the
server. Each file it finds them in is listed in its layer's `unconverted.txt` with its count, which
may only go down. To convert a file: put its words through `t` or `i18n.T`, run
`I18N_WRITE=1 go test -run TestTheCatalog ./app`, take the file off `unconverted.txt`, lower the
count the test gives, and look at its screens in `en-XA`, where any word still plain English is one
the catalog missed.

The counts are a floor. By hand, look for what the scanner does not see and what a file alone
cannot fix:

- sentences the server builds with `fmt.Sprintf` or `+` outside a refusal, and lowercase words
  kept in a map;
- a sentence built from fragments (a flow or a filter said in words): a select over its kinds, or
  `parts`;
- English logic: a word lowered, made plural or given an article in code. It becomes a meaning (a
  picklist value's `meaning`, a notice's kind) or a message;
- a server sentence with a date or an amount: on a screen they travel as `X-Said` values; in mail
  they need the catalog's month and day names (section 2);
- places and their other names (`launcher.go`), which are matched in English on the server.

## 9. The proof

`pl.json` covers the slice (the shell, the opportunities list, an opportunity's head, the bell,
"Search or go to", the refusal of a change waiting for an approval, the help center's home). It
is a proof, not a shipped translation, and says so in its header; no company is offered it
unless it turns it on. `languages.spec.ts` walks the slice in English, Polish, the
pseudo-locale and right to left, and switches language where the person stands. `languages_test.go` holds the catalog to the code, the
Polish to its plurals and order, and the server's refusals and help pages to the reader's
language.
