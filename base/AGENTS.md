# The foundation

What an app over a catalog of objects is built on, whichever app it is: a Go module of its own,
`github.com/llocal-app/crm/base`. The CRM's `go.mod` replaces it with this folder; there is no
`go.work`, so a build anywhere takes what is committed.

- `formula/`: the formula language, as `formula/FORMULAS.md` specifies it.
- `bundle/`: a bundle, a CSV file or a workbook, read as hostile into one shape. A reader of another
  system's own file fills a `NewSpreadsheet`, as `dataexport/` does.
- `i18n/`: messages in the reader's language. `i18n/words` holds an app's words to its catalogs.

## What belongs here

Code that reads the catalog and works for every object, or that knows no object at all.

Never: the name of an app or of an object only one app has; an import of the app's code (an app
hands in what is its own); another system's client; an app's migrations, routes or seed. A
difference between two apps is something an app registers, never an `if` here.

## Words

- Catalogs are layers: `base/i18n/<lang>.json`, and over it an app's `i18n/<lang>.json`, which its
  start lays with `i18n.Lay(files)`; `i18n.Catalogs` is these files.
- A word goes where its code is: `i18n.T` in `base/`'s Go and `t()` in `base/web` are the
  foundation's. A key both say is the foundation's alone, with the same English.
- `I18N_WRITE=1 go test -run TestTheCatalog ./app` extracts every `en.json` and moves a message's
  translations with its code. Then translate what it says a language lacks.
- An app's test names its layers, lowest first: `words.Hold(t, said, layers...)`. An app that has the
  foundation as a dependency lists its own alone and gives `i18n.English()` for `said`.
- `words.Swept` fails on words written any other way; a layer's `unconverted.txt` lists the files
  still to do.
