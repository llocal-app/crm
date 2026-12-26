# Rich text

A description, a comment or a long field is stored as one JSON document in ProseMirror's shape:
`type`, `attrs`, `content`, `text`, `marks`. `Read` checks every document that comes from outside: it
refuses a node, a mark or a link it does not know, drops attributes that are not the node's own, and gives
back what to store. A document is at most 1 MB and 50 parts deep. `From` takes what a person or an agent
sends: a document, a web page's HTML, or Markdown, whose lines stay lines as in a note (`FromLines`);
`FromMarkdown` runs them on, as in a file. `Stored` reads a column, which may hold the HTML kept
before there were documents.

| Node | Holds | Attributes | In Markdown |
|---|---|---|---|
| `doc` | blocks | | |
| `paragraph` | inline | | |
| `heading` | inline | `level` 1 to 6 | `## Title` |
| `bulletList`, `orderedList` | `listItem` | `start` on an ordered one | `- one`, `3. three` |
| `taskList` | `taskItem` | | |
| `listItem`, `taskItem` | blocks | `done` on a task | `- [x] sent` |
| `codeBlock` | `text` with no marks | `language` | a fence |
| `blockquote` | blocks | | `> said` |
| `panel` | blocks | `kind`: info, note, success, warning, error, decision | `> [!NOTE]`, `IMPORTANT`, `TIP`, `WARNING`, `CAUTION`, `DECISION` |
| `expand` | blocks | `title` | `<details><summary>Title</summary>` |
| `rule` | | | `---` |
| `table` | `tableRow` | | a table |
| `tableRow` | `tableHeader`, `tableCell` | | |
| `tableHeader`, `tableCell` | blocks | `colspan`, `rowspan` | |
| `media`, a picture or video | | `file`, `name`, `width` | `![shot.png](file:9?width=400)` |

| Inline | Attributes | In Markdown |
|---|---|---|
| `text` | | |
| `hardBreak` | | a line ending in `\` |
| `mention` | `person`, `team`, `record`, or `name` for someone who is neither here | `[@Ana Silva](mention:12)`, `[@Billing](mention:team-3)`, `[#general](mention:record-17)` |
| `emoji`, one of the company's own | `name` | `:party:`, read back as plain text |
| `date` | `day`, as 2026-12-31 | `[2026-12-31](date:2026-12-31)` |
| `status` | `text`, `color`: neutral, purple, blue, red, yellow, green | `[In review](status:blue)` |
| `file` | `file`, `name` | `[log.txt](file:7)` |

Marks, from the outside in: `link` (`href`: http, https, mailto or tel), `strong`, `em`, `underline`,
`strike`, `sub`, `sup`, `color` (`color`, as a status has; `<font color="red">`), `code`. An emoji everyone has is its own character, and `:party:` in plain text is drawn as the company's own of that name. A record's key, such as PAY-12, is plain
text: `Keys` finds it by the pattern an app's keys have (`Keyed`), and `HTML` links it where `View.Key` knows its
address.

A mention holds the person's, the team's or the record's id, never the name, so whoever shows a document says what
they are called now. A record's name is only for who may see it: `Name` gives each reader their own word for it, sign and
all, as `#general` or "a private channel".
