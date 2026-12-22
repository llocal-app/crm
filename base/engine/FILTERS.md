# Filters, the past, order and boards

A filter is `{"field", "op", "value"}`, and a list of them means all must hold. `Query.Filters`, a
report, a saved view and `?filter=` all take it. What the reader may not see is never found: a hidden
field is refused as one that does not exist, and a condition on a record they may not read is false.

## Asked for

An object that asks for none of this pays nothing. One that does says so where it is defined, and may
ask later: a job then writes what its records lack.

```go
define.Object{Name: "chore", Label: "Chore",
	History: true,          // every field's changes, not only those marked Tracked
	Spans:   "state crew",  // the fields whose past can be asked
	Words:   true,          // its texts, and what is said on it, by their words
	Near:    "boat",        // the lookups its lists in order are narrowed by
	Fields: []define.Field{
		define.Lookup("under", "Under", "chore"),       // a lookup to itself is its parent
		define.People("crew", "Crew"),                  // Person, Group, Groups
		define.Lookups("beside", "Beside", "boat"),     // several records
		define.Duration("time", "Time"),                // seconds; takes "1d 4h"
		define.Decimal("weight", "Weight").Places(2),   // exact, 6 places unless said
		define.Pick("work", "Work", "Hull", "Rig").Under("Hull", "Paint", "Other"),   // stored "Hull/Paint"
		define.Rank("place", "Place"),                  // an order of its own
	}}
```

An object Setup made asks with `e.Trait`. A field of several is given and shown as a list of ids, with
`crew.name` its names, blank for what the reader may not see.

## Groups

```json
[{"field": "state", "op": "!=", "value": "Done"},
 {"op": "or", "value": [
   {"field": "lead", "op": "=", "value": "me"},
   {"op": "and", "value": [{"field": "lead", "op": "blank"}, {"field": "team", "op": "=", "value": "mine"}]}]},
 {"op": "not", "value": [{"field": "boat.name", "op": "=", "value": "Gull"}]}]
```

`not` is every record its list does not find, those with a blank among them; `!=` finds blanks too. A
language that passes over blanks adds `not_blank`.

## One field

| `op` | `value` |
|---|---|
| `=` `!=` `<` `<=` `>` `>=` | a value. A day or a time also takes `today`, `last_7_days`, `this_quarter`; a person `me`; a team `mine` |
| `in` | a list. On a field of several, any of them |
| `includes` | one of a field of several, or `me` |
| `contains`, `starts` | text |
| `blank`, `not_blank` | |
| `member_of` | a person's, or people's: a team's id, a list, or `mine` |
| `under` | a lookup's: a record's id, for it and all beneath it at any depth. A choice's: that choice and its second steps |

`choice.position` is a choice's place in its list, to compare or to sort by. `field.blank` is 1 where a
field is, so a sort by `due.blank,due` has those with none last.

## Beside a record

Read as fields of it, unless its object has one of that name: `followers`, who follows it, as a field of
several people; `followers.count`; `files.count`; `viewed_at`, when the reader last opened it.

```json
{"op": "touched", "value": {"by": "me", "after": "2026-03-01"}}
```

What someone made, changed or spoke on, as far as the reader may see that they did. `by`, and the days or
times of the past below.

## Records joined to it

`field` is a field of several records, or `object:lookup` for the records whose lookup points here, or
`object:lookup*` for those beneath them too, at any depth. A path may lead to it: `boat.job:boat`.
`value` is a list of filters on those records, empty for any.

```json
{"field": "job:under*", "op": "some", "value": [{"field": "state", "op": "=", "value": "Open"}]}
{"field": "parts", "op": "none", "value": [{"field": "name", "op": "=", "value": "Mast"}]}
{"field": "job:under", "op": "count >= 2", "value": []}
```

`some`, `all`, `none`, or `count` with `=`, `!=`, `<`, `<=`, `>`, `>=` and a number. Only what the
reader may see is counted. `all` holds where there are none.

## Set aside

A record is left out of lists, counts, boards, reports and search while a field its object names in
`Aside` is filled, or that field of a record it points at: `shelved boat.sold`. A filter that names the
field asks for them too, and a record set aside still opens by its id.

## Words

```json
{"field": "notes", "op": "matches", "value": "paint \"two coats\" manag*"}
```

Every word by its stem, a phrase in quotes, a word begun with `*`, a letter left out with `?`; all in one
field. With no `field`, in any field the reader may see or in what was said on the record; `"talk"` for
what was said alone. For an object that asks for `Words`, in fields marked `Searched`, its long texts and
the texts Setup added.

## The past

```json
{"field": "state", "op": "was", "value": "Open"}
{"field": "state", "op": "was", "value": {"is": ["Open", "Held"], "by": "me", "during": ["2026-03-01", "2026-03-31"]}}
{"field": "state", "op": "was_not", "value": {"is": "Done", "before": "2026-03-01"}}
{"field": "state", "op": "changed", "value": {"from": "Open", "to": "Done", "after": "2026-03-01T09:00:00Z"}}
```

`before`, `after`, `on` and `during` take a day, a time or a word such as `last_week`. `null` is blank.
`by` is who set it. `was` asks a field `Spans` names; `changed` any field with a history.

## The past, read

`e.Spans(ctx, v, query, "state", "crew")` gives which value each record the query finds held, from when
until when; `e.Turns` gives each change, old and new. What writes `field_history` itself, as a move does, calls `w.Replay(object, id)`.

## Order

A new record goes last, and a list with no sort is in this order.

```go
e.Rank(ctx, v, "job", []int64{12, 15}, Beside{After: 9})   // or Beside{Before: 9}
```

Up to 1,000 move at once and keep their order among themselves. `w.Rank` does it inside a write, with
the change of column a drop makes. It is no change to the record: no history, no `updated_at`.

## A board

```go
e.Columns(ctx, v, Query{Object: "job", Fields: fields, Filters: filters}, []string{"cost"}, "state",
	[]Column{{Name: "To do", Values: []any{"Open", nil}}, {Name: "Done", Values: []any{"Done"}}}, 50)
```

Each of `groups` has its `count`, `sums`, first 50 `records` and `next`; `rest` counts the values no
column holds. A column's next page is a list with the same filters, `{"field": "state", "op": "in",
"value": [...]}` and `after`. A lane is a board with one more filter.
