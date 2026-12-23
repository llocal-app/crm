# Formulas

One small language, used wherever the CRM needs something worked out or decided from a
record. This document is its whole specification: this package is built from it
and from nothing else.

| Where | The formula gives | Stored in | "Before" | `$User` |
|---|---|---|---|---|
| A formula field | a value, worked out each time the record is read | `_field.formula` | no | yes |
| A validation rule | yes or no: when yes, the save is refused with the rule's sentence | `_validation_rule.criteria` | yes | yes |
| A flow's condition | yes or no: whether the flow runs | `flow_version.criteria` | yes | yes |
| A flow step's condition | yes or no: whether the step runs | `flow_version.steps` | no | no |
| An SLA policy | yes or no: whether the policy fits a case | `sla_policy.criteria` | no | no |
| A scoring rule | yes or no: whether a person earns the points | `score_rule.criteria` | no | no |
| A roll-up's filter | yes or no, over the child record: whether it is counted | `_field.rollup_filter` | no | no |
| A field's default | a value of the field's type, when it starts with `=` | `_field.default_value` | no | yes |

"Before" is whether `ISNEW`, `ISCHANGED` and `PRIORVALUE` may be used there: only where a
save is being judged. `$User` is whether the person signed in may be read: not where the
result is stored or worked out by a job with nobody there.

It uses the function names, the operators and the way of reaching a related record that
Salesforce's formulas use, cut down to what is listed here, so that an ordinary formula
pasted from there works unchanged. A formula that uses anything else is refused when it is
saved, with a sentence that names what is not here.

It reads fields and works things out. There are no loops, no variables, no calls out, and
nothing in it can change anything.

## An example

```
IF(ISPICKVAL(StageName, "Closed Won"), Amount * 0.02, 0)
```

"2% of the amount once it is won." `StageName` and `Amount` are fields of the record the
formula belongs to, an opportunity; `"Closed Won"` is text; `IF(test, then, otherwise)`
picks one of two values.

## What a formula is made of

```
formula    = or
or         = and { ("||" | "OR") and }
and        = not { ("&&" | "AND") not }
not        = { "!" | "NOT" } comparison
comparison = join [ ("=" | "==" | "<>" | "!=" | "<" | "<=" | ">" | ">=") join ]
join       = sum { "&" sum }
sum        = product { ("+" | "-") product }
product    = unary { ("*" | "/") unary }
unary      = { "-" } primary
primary    = number | text | "TRUE" | "FALSE" | "NULL" | call | field | global | "(" formula ")"
call       = NAME "(" [ formula { "," formula } ] ")"
field      = NAME [ "." NAME [ "." NAME ] ]
global     = "$" NAME "." NAME
number     = digits [ "." digits ] | "." digits
text       = '"' characters '"' | "'" characters "'"       -- \" \' \\ \n and \t inside
NAME       = letter { letter | digit | "_" }               -- the 26 letters
comment    = "/*" anything "*/"                             -- ignored, anywhere outside text
```

- `AND`, `OR` and `NOT` are functions: `AND(a, b)`. `&&`, `||` and `!` are the same three as
  operators, and so are the words `AND`, `OR` and `NOT` written between values, as a condition
  is typed in Salesforce's other places: `Amount > 50000 AND NOT ISBLANK(NextStep)`. A word is
  the operator where an operator can stand, and `NOT` only before a value that is not in
  brackets (`NOT(a)` is the function). Every spelling works and they may be mixed.
- `=` and `==` are the same, and so are `<>` and `!=`.
- Operators bind in the order of the grammar, loosest first: `||`, `&&`, `!`, comparisons,
  `&`, `+ -`, `* /`, unary minus. `1 + 2 * 3` is 7, and `a & b = c` joins before it compares.
  A comparison does not chain: `a < b < c` is refused. Brackets change the order.
- Function names, field names, `TRUE`, `FALSE` and `NULL` are not case-sensitive:
  `isblank(amount)` is `ISBLANK(Amount)`. Text in quotes is, always: `"closed won"` is not
  `"Closed Won"`.
- A name followed by `(` is a function; any other name is a field.
- Spaces and line breaks mean nothing outside quotes. A formula is 5,000 characters at most,
  and brackets nest 100 deep at most. With the formula fields it reads put in its place, it
  is 10,000 parts at most (names, numbers, texts, operators, brackets and commas).

## Names

**A field.** A name is looked up among the fields of the formula's object, by four rules in
this order; the first that finds one wins. Case never counts.

1. The field's own name: `close_date`, `Close_Date`, `Renewal_Date__c`.
2. The field's alias: `StageName` for an opportunity's `stage_id`, `LastModifiedDate` for
   `updated_at`. [The aliases](#the-standard-aliases) are listed below.
3. For a standard field, its name without the underscores: `CloseDate` is `close_date`,
   `NextStep` is `next_step`, `AnnualRevenue` is `annual_revenue`, `AccountId` is
   `account_id`, `IsWon` is `is_won`. A custom field's underscores count.
4. The field's label, as people see it, written without its spaces: `Budget` is a custom
   `budget__c` labelled Budget, `BudgetLeft` one labelled Budget left.

So a field can be written the way Salesforce writes it or the way this database does. Every
object also has `Id`, the record itself. A formula is stored as it was typed; when a field
is renamed, the formulas that name it are rewritten.

**A related record.** `Account.Industry` is the Industry of the account this record looks up
to. The name before a dot stands for a lookup field, found by these rules, case never
counting:

1. A standard lookup's name without `_id` and without underscores: `Account` for
   `account_id`, `Parent` for `parent_id`, `ReportsTo` for `reports_to_id`, `Owner` for
   `owner_id`, `OwnerTeam` for `owner_team_id`, `CreatedBy` for `created_by`.
2. Its alias without a final `Id`: `LastModifiedBy` for `updated_by` (`LastModifiedById`),
   `Pricebook2` for `price_book_id`.
3. A custom lookup `project__c`: `Project__r`, or `project__c` itself.

Two dots at most: `Opportunity.Account.Name` on a line item and `Contact.Account.Name` on a
case work; a third dot is refused. When a lookup on the way is blank, or what it points at
is gone or in the bin, every field reached through it is blank.

- **`Owner`** is the person who has the record: `Owner.Name`, `Owner.Email`, `Owner.Id`.
  When only a team has it, `Owner.Name` is the team's name; for an imported record whose
  owner is not here yet, it is the name they had where the record came from. `Owner.Email`
  is blank in both cases. The same holds for `CreatedBy` and for a custom lookup to a user.
- **`Stage`** is the stage an opportunity or a case is in: `Stage.Name`, `Stage.Category`
  (`open`, `won`, `lost`; for a case `new`, `open`, `pending`, `on_hold`, `solved`,
  `closed`), `Stage.Probability`. The stage field itself (`StageName`, a case's `Status`)
  reads as the stage's name.

**The person signed in.** `$User.Id`, `$User.Name`, `$User.Email`, and `$User.Roles`, which
reads as a multi-select picklist of the role names the person holds (`admin`, `manager`,
`sales`, `support`, `viewer`): `INCLUDES($User.Roles, "admin")`. When nobody is signed in
(a write by a form, by mail or by an import) all four are blank. No other `$` name exists.

## Types

| Type | From | Notes |
|---|---|---|
| Number | `number`, `currency`, `percent`, `rollup` and number, currency or percent `formula` fields; literals | A currency field reads in the currency's main unit, with decimals: `Amount` is `4680.00`, not `468000`. A percent field reads as a fraction: a Probability of 75% is `0.75`. So the numbers in a pasted formula mean what they meant |
| Text | `text`, `long_text`, `rich_text`, `email`, `phone`, `url`, `auto_number`, `picklist`, `multi_picklist` and `stage` fields; literals | A picklist reads as its value. A multi-picklist reads as its values joined with `;`. A stage reads as the stage's name |
| Date | `date` fields; `TODAY()` | a day, with no time and no time zone |
| Date/Time | `datetime` fields; `NOW()` | an instant |
| Checkbox | `checkbox` fields; `TRUE`, `FALSE`; every comparison and test | |
| Id | `lookup` fields; `Id`; `$User.Id` | only `=`, `<>`, `ISBLANK`, `BLANKVALUE`, `ISCHANGED` and `PRIORVALUE` apply: `OwnerId = Account.OwnerId` |

Types are checked when the formula is saved, and nothing is converted silently: `"5" + 1` is
refused, and `TEXT(5) & " seats"` is how a number joins text. The only things that pass for
another type are these:

- `NULL` is a blank of whatever type its place needs. Where nothing says (`NULL = NULL`,
  `ISBLANK(NULL)`) it is Text.
- A picklist, multi-picklist or stage field is Text everywhere Text is taken. A picklist may
  be compared directly, `Industry = "Banking"`, as well as in the two ways a pasted formula
  does it, `ISPICKVAL(Industry, "Banking")` and `TEXT(Industry) = "Banking"`. All three mean
  the same.

The whole formula must give what its place needs: a validation rule and every `criteria`
give a Checkbox, a formula field gives its `formula_type` (`number`, `currency` and
`percent` are all Number: a currency formula gives main units, a percent formula a
fraction), a default gives its field's type.

## Operators

| Operator | On | Gives |
|---|---|---|
| `+` `-` `*` `/` | two Numbers | a Number. Dividing by zero gives blank |
| `-` in front | a Number | a Number |
| `+` | two Texts | them joined, as `&` |
| `&` | two Texts | them joined |
| `Date - Date` | | a Number: whole days between them |
| `Date/Time - Date/Time` | | a Number: days between them, with a fraction (`0.5` is twelve hours) |
| `Date + Number`, `Date - Number` | | a Date that many days on or back; a fraction is dropped |
| `Date/Time + Number`, `Date/Time - Number` | | a Date/Time that many days on or back, to the nearest second; `1/24` is an hour |
| `=` `<>` | two of the same type | a Checkbox. `<>` is always the opposite of `=` |
| `<` `<=` `>` `>=` | two Numbers, two Texts, two Dates or two Date/Times | a Checkbox |
| `&&` `\|\|` `!` | Checkboxes | a Checkbox. `&&` and `\|\|` stop as soon as the answer is known |

- Numbers are 64-bit floating point. Two Numbers are equal when they differ by less than
  `0.0000000005`, so `0.1 + 0.2 = 0.3` is true; `<` and `>` mean "and not equal", `<=` and
  `>=` mean "or equal", by the same measure.
- Text is compared exactly, case and all, and ordered by its bytes as UTF-8.
- A Date and a Date/Time do not mix: `TODAY() - CreatedDate` is refused, and
  `TODAY() - DATEVALUE(CreatedDate)` is the days since a record was made.

## Blanks

A field with no value is blank. What a blank does is fixed, the same everywhere:

| A blank | As an operand of an operator, or a value given to a function |
|---|---|
| Number | `0` |
| Text | text of no characters: `LEN` is 0, `&` adds nothing, it equals `""` |
| Checkbox | false |
| Date, Date/Time | blank. Arithmetic with it gives blank; `=`, `<`, `<=`, `>`, `>=` with it are false, and so `<>` is true |
| Id | blank. Equal to nothing, not even another blank |
| A field reached through a blank lookup | blank, of its type, by the rows above |

The functions that look at blankness itself see the truth, not the row above: `ISBLANK`,
`BLANKVALUE`, `TEXT`, `ISCHANGED` and `PRIORVALUE`. `ISBLANK(Amount)` is true for an
opportunity with no amount, though `Amount + 0` is 0. A formula written in Salesforce with
"treat blank fields as zeroes" works out the same here, except that there `ISBLANK` of such
a number is never true.

An app may read the formula fields a company makes on one of its objects another way (`Trait.Whole`): one
that works with a number that is blank is itself blank. A count of none is still 0, and `BLANKVALUE` says
what to take in place of a blank: `Impact / Effort * BLANKVALUE(Confidence, 100)`.

A formula field whose result is blank shows nothing. A blank where a Checkbox is needed (a
validation rule that comes to blank, a flow's condition) counts as false: the save goes
through, the flow does not run.

## Functions

`T` is any one type, the same wherever it appears in a row. "Any" is any type.

| Function | Gives | What it does |
|---|---|---|
| `IF(test: Checkbox, then: T, otherwise: T)` | T | `then` when `test` is true, else `otherwise`. Only the one chosen is worked out |
| `CASE(x: T, v1: T, r1: R, .., otherwise: R)` | R | The result after the first value that equals `x`, by `=` as above; `otherwise` when none does. `x` is a Number, a Text or a Date. Any number of value and result pairs, one at least. Only the result chosen is worked out |
| `AND(a: Checkbox, ..)` | Checkbox | true when every one is true. One value at least. Stops at the first that is not |
| `OR(a: Checkbox, ..)` | Checkbox | true when any one is true. One value at least. Stops at the first that is |
| `NOT(a: Checkbox)` | Checkbox | true when `a` is false |
| `ISBLANK(x: Any)` | Checkbox | true when `x` has no value: an empty field of any type, a text of no characters, a lookup to nothing, a Number that came from dividing by zero. A text of only spaces is not blank. A Checkbox is never blank |
| `BLANKVALUE(x: T, fallback: T)` | T | `x`, or `fallback` when `ISBLANK(x)` |
| `CONTAINS(text: Text, part: Text)` | Checkbox | true when `part` occurs in `text`, case and all. True when `part` is blank |
| `BEGINS(text: Text, start: Text)` | Checkbox | true when `text` starts with `start`, case and all. True when `start` is blank |
| `LEN(text: Text)` | Number | how many characters (Unicode code points). 0 for blank |
| `LOWER(text: Text)` | Text | the text in lower case, in any alphabet |
| `TEXT(x: Number, Text, Date or Date/Time)` | Text | A Number as the shortest decimal that says it to nine places: `4680`, `0.75`, `-12.5`, never an exponent. A Date as `2026-12-05`. A Date/Time as `2026-12-05 15:04:05Z`. A picklist's value; text as it is. Blank gives blank, for a Number too |
| `ISPICKVAL(field, "value")` | Checkbox | true when the field has that value. `field` is a picklist or stage field, reached through dots or not, or `PRIORVALUE` of one; the value is text written in quotes. `ISPICKVAL(field, "")` is true when it is blank |
| `INCLUDES(field, "value")` | Checkbox | true when the multi-select picklist field, or `$User.Roles`, has that value among its values. The value is text written in quotes |
| `ROUND(x: Number, places)` | Number | `x` to that many decimal places, halves away from zero: `ROUND(2.5, 0)` is 3, `ROUND(-2.5, 0)` is -3, `ROUND(1.005, 2)` is 1.01, `ROUND(1234, -2)` is 1200. `places` is a whole number from -9 to 9, written out |
| `TODAY()` | Date | the day it is, in the company's time zone |
| `NOW()` | Date/Time | the present moment |
| `DATEVALUE(x: Date/Time or Text)` | Date | The day of a Date/Time, in the company's time zone; or the Date a text of exactly the form `2026-12-05` names. Blank for a blank, and for text that is not a day |
| `DATE(year: Number, month: Number, day: Number)` | Date | that day; blank when there is no such day (`DATE(2026, 2, 30)`). Fractions are dropped |
| `YEAR(d: Date)`, `MONTH(d: Date)`, `DAY(d: Date)` | Number | the year, the month (1 to 12), the day of the month. Blank for a blank date. A Date/Time is refused: `YEAR(DATEVALUE(CreatedDate))` |
| `ADDMONTHS(d: Date or Date/Time, months: Number)` | as `d` | The same day of the month that many months on, or back; the month's last day when it has no such day; and the month's last day whenever `d` is its own month's last day (31 January plus one month is 28 February, and 28 February plus one month is 31 March, as in Salesforce). A fraction of a month is dropped. For a Date/Time the day is the company's time zone's and the time of day is kept. Blank for a blank |
| `ISNEW()` | Checkbox | true while the record is being made |
| `ISCHANGED(field)` | Checkbox | true when this save changes the field |
| `PRIORVALUE(field)` | the field's type | what the field held before this save |

`ISNULL` and `NULLVALUE`, Salesforce's older names for `ISBLANK` and `BLANKVALUE`, are
accepted and mean the same.

That is all of them.

### Before and after

`ISNEW`, `ISCHANGED` and `PRIORVALUE` are allowed where the table at the top says "Before".
The field given to `ISCHANGED` or `PRIORVALUE` is one of the record's own stored fields,
named plainly: not one reached through a dot, not a formula field, not a roll-up.

| | While a record is being made | While one is being changed |
|---|---|---|
| `ISNEW()` | true | false |
| `ISCHANGED(f)` | false | true when what is stored for `f` differs from what was stored before: a picklist's value, a lookup's id, a stage's id, cents. Blank and blank are the same |
| `PRIORVALUE(f)` | the value `f` has now | the value `f` had before, read as `f` is read: a stage as its name then, money in main units |

A validation rule is not asked when a record is deleted or restored.

## The standard formula fields

Some standard fields are formulas, made by the first migration, and are how several of
Salesforce's names keep their meaning:

| Object | Field | Type | Formula |
|---|---|---|---|
| lead, contact | `name` | text | `IF(ISBLANK(last_name), BLANKVALUE(first_name, email), IF(ISBLANK(first_name), last_name, first_name & " " & last_name))` |
| lead, contact | `is_converted` | checkbox | `NOT(ISBLANK(converted_at))` |
| lead, contact | `converted_date` | date | `DATEVALUE(converted_at)` |
| opportunity | `is_closed` | checkbox | `Stage.Category <> "open"` |
| opportunity | `is_won` | checkbox | `Stage.Category = "won"` |
| opportunity | `expected_revenue` | currency | `Amount * Probability` |
| quote | `discount` | currency | `subtotal - total` |
| quote | `grand_total` | currency | `total + tax + shipping` |
| case | `is_closed` | checkbox | `OR(Stage.Category = "solved", Stage.Category = "closed")` |
| every record | `last_activity_date` | date | `DATEVALUE(last_activity_at)` |

So `ConvertedDate` is a Date, as it is in Salesforce, and `TODAY() - ConvertedDate` works; a
case's `IsClosed` is true from Solved on, which is what Salesforce's Closed means.

## The standard aliases

The `_field.alias` values the first migration writes: every Salesforce name of a standard
field that the three rules above do not already reach. An import that makes a custom field
for a source's standard one (`Fax`, `Salutation`, `MiddleName`, `OtherStreet`) gives it that
name as its alias, so formulas keep the name they were written with.

| Object | Alias | Field |
|---|---|---|
| every record | `CreatedDate` | `created_at` |
| | `CreatedById` | `created_by` |
| | `LastModifiedDate` | `updated_at` |
| | `LastModifiedById` | `updated_by` |
| account | `AccountSource` | `source` |
| | `NumberOfEmployees` | `employees` |
| lead, contact | `MobilePhone` | `mobile` |
| | `LeadSource` | `source` |
| | `DoNotCall` | `is_do_not_call` |
| | `EmailBouncedDate` | `email_bounced_at` |
| | `MailingStreet`, `MailingCity`, `MailingState`, `MailingPostalCode`, `MailingCountry` | `street`, `city`, `state`, `postal_code`, `country` |
| lead | `NumberOfEmployees` | `employees` |
| | `ConvertedContactId` | `contact_id` |
| opportunity | `StageName` | `stage_id` |
| | `LeadSource` | `source` |
| | `ForecastCategoryName` | `forecast_category` |
| | `Pricebook2Id` | `price_book_id` |
| product | `ProductCode` | `code` |
| | `QuantityUnitOfMeasure` | `unit` |
| price book entry | `Pricebook2Id`, `Product2Id` | `price_book_id`, `product_id` |
| opportunity and quote line items | `Discount` | `discount_percent` |
| | `TotalPrice` | `total` |
| | `SortOrder` | `position` |
| | `Product2Id` | `product_id` |
| quote | `QuoteNumber` | `number` |
| | `TotalPrice` | `total` |
| | `ShippingHandling` | `shipping` |
| case | `Status` | `stage_id` |
| | `CaseNumber` | `number` |
| | `ClosedDate` | `solved_at` |
| task | `ActivityDate` | `due_date` |
| | `ReminderDateTime` | `reminder_at` |
| | `CompletedDateTime` | `completed_at` |
| event | `StartDateTime`, `EndDateTime` | `start_at`, `end_at` |
| | `IsAllDayEvent` | `is_all_day` |
| activity | `Type` | `kind` |
| | `CallDisposition` | `outcome` |
| | `CallDurationInSeconds` | `duration_seconds` |

Names the rules reach without an alias include `CloseDate`, `NextStep`, `AnnualRevenue`,
`Birthdate`, `IsClosed`, `IsWon`, `IsConverted`, `ConvertedDate`, `ExpectedRevenue`,
`LastActivityDate`, `HasOptedOutOfEmail`, `OwnerId`, `AccountId`, `ReportsToId`, `WhoId`,
`WhatId`, and every `Billing` and `Shipping` address field.

## What is refused, and the sentence for each

A formula is checked when it is saved, and one that does not pass is not saved. Each refusal
is one of these sentences, with the words in braces filled in. "Character 12" counts
characters from 1. Types are named in the sentences as: a number, text, a date, a date and
time, yes or no, a record.

| When | Sentence |
|---|---|
| Nothing but spaces and comments | `A formula needs something in it.` |
| Over 5,000 characters | `A formula can be 5,000 characters at most.` |
| A character the language has no use for (`^`, `#`, `{`) | `Character {n}: {c} cannot be used in a formula.` |
| Text never closed | `Character {n}: this text has no closing quote.` |
| A comment never closed | `Character {n}: this comment has no closing */.` |
| A bracket never closed | `Character {n}: this bracket is never closed.` |
| Something out of place where a value is wanted (`IF(TRUE, 1,)`) | `Character {n}: {what is written there} cannot come here.` |
| Something out of place after a value (`1 2`, `StageName is "Won"`) | `Character {n}: {what is written there} cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, {or the end, or ), or a comma, or )}.` |
| A `)` too many | `Character {n}: ) cannot come here: no bracket before it is open.` |
| A second comparison (`a < b < c`) | `Character {n}: < cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.` |
| It ends on an operator (`Amount *`) | `Nothing follows *: put a value or a field after it, or take it away.` |
| Brackets over 100 deep | `The formula is nested too deeply.` |
| Over 10,000 parts with the formula fields it reads in place | `This formula is too large once the formula fields it reads are put in place.` |
| A function that is not here | `{NAME} is not a function here.` |
| The wrong number of values | `{NAME} takes {count}, and this has {n}.` where the count is `no values`, `1 value`, `2 values`, `3 values`, `1 value or more`, or for `CASE` `an even number of values, 4 or more` |
| A name that is no field | `{Object} has no field {name}.` |
| A name before a dot that is no lookup | `{Object} has no lookup {name}.` |
| A third dot | `{the whole name} reaches too far: a formula follows two lookups at most.` |
| An operator on types it does not take | `{operator} cannot be used between {type} and {type}.` and for one in front, `{operator} cannot be used on {type}.` Between text and a number it goes on ` TEXT() turns a number into text.`; between a date and a date and time, ` DATEVALUE() gives the day of a date and time.` |
| A function given the wrong type | `{NAME}: value {i} must be {type}, and it is {type}.` |
| Results that differ in type (`IF`, `CASE`, `BLANKVALUE`) | `{NAME}: its results must be one kind of value, and these are {type} and {type}.` |
| `ISPICKVAL` on something else | `ISPICKVAL needs a picklist field, then a value in quotes.` |
| `INCLUDES` on something else | `INCLUDES needs a multi-select picklist field, then a value in quotes.` |
| `ROUND`'s places not a number written out | `ROUND: its second value is a whole number from -9 to 9, written out.` |
| `ISCHANGED` or `PRIORVALUE` of something that is not the record's own stored field | `{NAME} needs one of this record's own fields.` |
| `ISNEW`, `ISCHANGED` or `PRIORVALUE` where there is no "before" | `{NAME} can be used in a validation rule or a flow's condition, not here.` |
| `$User` where nobody is there | `$User cannot be used here: nobody is signed in when this is worked out.` |
| Another `$` name | `{$Name.Field} is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.` |
| The whole formula gives the wrong type | `This formula gives {type}, and here it must give {type}.` |
| A formula field that reads itself, straight or through others | `{field} is worked out from this one, so this formula cannot read it.` |
| Formula fields over five deep | `Formula fields can build on one another five deep at most.` |
| A formula field it reads no longer parses | `{field} is a formula that no longer works: {that formula's sentence}` |

Nothing is refused when a formula is worked out. What could go wrong then gives blank:
dividing by zero, a day that does not exist, a day before 0000-01-01 or after 9999-12-31,
text that is not a date.

## Not in the language

Refused when saved, as "not a function here": `ABS`, `MAX`, `MIN`, `MOD`, `FLOOR`,
`CEILING`, `UPPER`, `TRIM`, `LEFT`, `RIGHT`, `MID`, `FIND`, `SUBSTITUTE`, `VALUE`, `REGEX`,
`ISNUMBER`, `DATETIMEVALUE`, `WEEKDAY`, `VLOOKUP`, `HYPERLINK`, `IMAGE`. Also the `^`
operator, every `$` name but `$User`'s four, and a third dot.

## How it is worked out

A formula is parsed and checked once, when it is saved. It then has two readings that must
agree, and the package's tests hold them together: every example below is worked out both
ways against a real SQLite, and the two answers must be the same.

- **On one record**, in the server: a validation rule on save, a flow's condition, a
  default, a formula field on a record's page.
- **As one SQL expression**, which is how a list view filters and sorts on a formula field,
  a report groups by one, and a roll-up applies its filter, without reading every row into
  the server.

A formula field may name another formula field, five deep at most, and never itself; the
other's formula is put in its place when this one is parsed. A formula can read a hidden
field; a formula field is hidden from a role like any other.

### The package

`base/formula/` in this repository, package `formula`. It imports only the standard library (its
tests also use the kit's SQLite driver). It knows nothing of the database: the engine tells
it what fields there are, hands it stored values, and says what SQL stands for each.

```go
type Type int

const (
	Number Type = iota + 1
	Text
	Date
	DateTime
	Checkbox
	ID
)

// Kind is how a field's stored value is read.
type Kind int

const (
	Plain         Kind = iota // as it is stored
	Currency                  // an integer of the currency's smallest unit
	Percent                   // 12.5 for 12.5%
	Picklist                  // one value
	MultiPicklist             // values joined with ;
	Stage                     // the id of a stage: reads as that stage's name
)

// Field is one field a formula can name.
type Field struct {
	Name    string // close_date, renewal_date__c
	Alias   string // StageName; "" where there is none
	Custom  bool   // its underscores count
	Type    Type   // what it reads as. A lookup is ID; a Stage is Text
	Kind    Kind
	Target  string // the object a lookup or a Stage points at: "account", "stage". "" otherwise
	Formula string // a formula field's formula. "" for a stored field
}

// Catalog is what the engine knows. Objects are named as _object.name has them; "user",
// "team" and "stage" are objects too.
type Catalog interface {
	// Fields are the fields a formula on the object can name: its own, those of the table it
	// shares that apply to it, the registry's, and id. Nil when there is no such object.
	Fields(object string) []Field
	// Label is the object's name in a sentence: "Opportunity".
	Label(object string) string
	// CurrencyDigits is how many decimal places the company's currency has.
	CurrencyDigits() int
}

// Place is where a formula is used.
type Place struct {
	Object string // the object whose fields it names
	Gives  Type   // what it must give; 0 when any type will do
	Before bool   // ISNEW, ISCHANGED and PRIORVALUE may be used
	User   bool   // $User may be used
}

// Formula is a parsed and checked formula. Its fields are the package's own.
type Formula struct{ /* unexported */ }

// Parse checks a formula and makes it ready. A refusal is an *Error.
func Parse(source string, catalog Catalog, at Place) (*Formula, error)

// Error is a refusal.
type Error struct {
	Pos  int    // the character it is about, counted from 1; 0 when it is about the whole formula
	Text string // the sentence
}

func (e *Error) Error() string // Text

// Ref is one stored value: a field of the record, or of a record one or two lookups away.
type Ref struct {
	Path   []string // the lookup fields followed, by name: nil, {"account_id"}, {"opportunity_id", "account_id"}
	Object string   // the object the field is on: "account"
	Field  string   // its name: "industry"
}

func (r Ref) String() string // "account_id.industry"

// Name is one name as it is written in the source.
type Name struct {
	Ref      // the field it stands for; a formula field is named as itself
	Pos, End int // source[Pos:End], in bytes
}

// Gives is the type the formula comes to.
func (f *Formula) Gives() Type

// Reads lists every stored value the formula needs, each once: what Value, and for
// PRIORVALUE Before, will be asked for.
// Formula fields it names have been replaced by what they read.
func (f *Formula) Reads() []Ref

// Names lists every field name written in the source, in order. Each part of a dotted name
// is one entry: in Account.Owner.Name, Account stands for account_id on this object, Owner
// for owner_id on account, Name for name on user. It is what renaming a field rewrites, and
// what says which formulas a field cannot be removed from under.
func (f *Formula) Names() []Name

// Record is what a formula is worked out on.
type Record struct {
	Value  func(Ref) (any, error) // the stored value: int64, float64, string, or nil for none
	Before func(Ref) (any, error) // the same, as it was before this save. Asked only where Place.Before
	New    bool                   // the record is being made
	Now    time.Time
	Zone   *time.Location // the company's time zone
	User   *User          // who is signed in; nil for nobody
}

type User struct {
	ID    int64
	Name  string
	Email string
	Roles []string
}

// Eval works the formula out. The result is float64 (Number), string (Text; a Date as
// 2026-12-05; a Date/Time as 2026-12-05T15:04:05Z), bool (Checkbox), int64 (ID), or nil for
// blank. The only errors are Value's and Before's own, and a stored value of the wrong kind.
func (f *Formula) Eval(on Record) (any, error)

// SQL gives the formula as one SQLite expression. column says what stands for a stored
// value: a column, or whatever the engine has joined up for it. An error only for a formula
// that uses ISNEW, ISCHANGED or PRIORVALUE, which has no SQL reading.
func (f *Formula) SQL(column func(Ref) string) (string, error)

// SQLFunc is a function the SQL reading calls. The engine gives each to SQLite, as
// deterministic, before it opens the database. Values are int64, float64, string or nil.
type SQLFunc struct {
	Name string
	Args int
	Call func(args []any) (any, error)
}

func SQLFuncs() []SQLFunc
```

- **`Value` is asked for stored values, never for worked-out ones.** For a currency field it
  returns cents and the package divides; for a stage field read as text, the package asks
  for `Ref{Path: {"stage_id"}, Object: "stage", Field: "name"}`; for `ISCHANGED(StageName)`
  it asks `Value` and `Before` for `Ref{Object: "opportunity", Field: "stage_id"}`; for
  `PRIORVALUE(StageName)` it asks `Before` for the stage's name, as `Value` is asked. What
  `Owner.Name` falls back to is the engine's answer to that `Ref`, and the package never
  knows.
- **`Eval` asks only for what the chosen branches need**, so `IF(ISBLANK(AccountId), 0,
  Account.AnnualRevenue)` does not ask for the account of a record that has none.
- A parsed formula is not changed by being used, and may be used from many goroutines.
- A formula field that reads itself is found as its formula is put in place: when a formula
  field's formula is saved, the catalog given to `Parse` has that field with the formula being
  saved.

### The SQL reading

The expression is built only from the formula's own literals (text quoted with `'` doubled,
numbers written as decimals with a point, `2.0`), what `column` returns, the named
parameters below, and SQLite's own functions and the package's.

| Named parameter | Is |
|---|---|
| `:today` | the day it is in the company's time zone, `2026-12-05` |
| `:now` | the present moment, `2026-12-05T15:04:05Z` |
| `:zone` | the company's time zone, `America/Denver` |
| `:user_id`, `:user_name`, `:user_email`, `:user_roles` | the person signed in (roles joined with `;`), or NULL |

The engine binds every one of them on any statement that holds a formula.

| The package's function | Gives |
|---|---|
| `formula_lower(text)` | lower case, in any alphabet |
| `formula_text(number)` | `TEXT` of a Number |
| `formula_round(number, places)` | `ROUND` |
| `formula_day(instant, zone)` | the day of an instant in a time zone |
| `formula_datevalue(text)` | `DATEVALUE` of a Text |
| `formula_date(year, month, day)` | `DATE` |
| `formula_addmonths(day or instant, months, zone)` | `ADDMONTHS` |

Each gives NULL for a NULL, and each is the same Go code `Eval` runs, which is what keeps
the two readings together where SQLite's own functions would differ (its `lower()` folds
only the 26 letters, its `round()` and month arithmetic round otherwise). They are used in
queries only: never in an index, a trigger, a view or a generated column, so the file still
opens in any other tool.

How each thing is written. `X` is the SQL for `x`; `N(x)` is `coalesce(X, 0.0)`, `S(x)` is
`coalesce(X, '')`, `B(x)` is `coalesce(X, 0)`: a blank read as an operand.

| In the formula | In SQL |
|---|---|
| A Number field | `column(ref)`; a currency field `(column(ref) / 100.0)`, by the currency's digits; a percent field `(column(ref) / 100.0)` |
| A Text, Date, Date/Time, Checkbox or Id field | `column(ref)` |
| `TRUE`, `FALSE`, `NULL` | `1`, `0`, `NULL` |
| `a + b`, `a - b`, `a * b` on Numbers | `(N(a) + N(b))`, and so on |
| `a / b` | `(N(a) * 1.0 / nullif(N(b), 0.0))` |
| `-a` | `(-N(a))` |
| `a & b`, `a + b` on Texts | `(S(a) \|\| S(b))` |
| `Date - Date` | `(julianday(A) - julianday(B))` |
| `Date/Time - Date/Time` | `((unixepoch(A) - unixepoch(B)) / 86400.0)` |
| `Date + n`, `Date - n` | `date(A, CAST(N AS INTEGER) \|\| ' days')`, with `-N` to go back |
| `Date/Time + n`, `- n` | `strftime('%Y-%m-%dT%H:%M:%SZ', unixepoch(A) + CAST(round(N * 86400.0) AS INTEGER), 'unixepoch')` |
| `a = b` on Numbers | `(abs(N(a) - N(b)) < 5e-10)`; `<` is `(N(a) - N(b) <= -5e-10)`, `<=` is `(N(a) - N(b) < 5e-10)`, and `>`, `>=` the same with the sides changed |
| `a = b` on Texts | `(S(a) = S(b) COLLATE BINARY)`, and `<`, `<=`, `>`, `>=` likewise |
| `a = b` on Dates, Date/Times, Ids | `coalesce(A = B, 0)`, and `<`, `<=`, `>`, `>=` likewise |
| `a = b` on Checkboxes | `(B(a) = B(b))` |
| `a <> b` | `(NOT ..)` of the `=` |
| `a && b`, `a \|\| b`, `!a` | `(B(a) AND B(b))`, `(B(a) OR B(b))`, `(NOT B(a))` |
| `IF(t, a, b)` | `CASE WHEN B(t) THEN A ELSE B END` |
| `CASE(x, v1, r1, .., o)` | `CASE WHEN <x = v1> THEN R1 .. ELSE O END`, each test written as `=` is above |
| `ISBLANK(x)` | Text: `(S(x) = '')`. Checkbox: `0`. Any other: `(X IS NULL)` |
| `BLANKVALUE(x, f)` | Text: `CASE WHEN S(x) = '' THEN F ELSE X END`. Checkbox, never blank: `B(x)`. Any other: `coalesce(X, F)` |
| `CONTAINS(t, p)` | `(S(p) = '' OR instr(S(t), S(p)) > 0)` |
| `BEGINS(t, p)` | `(substr(S(t), 1, length(S(p))) = S(p) COLLATE BINARY)` |
| `LEN(t)`, `LOWER(t)` | `length(S(t))`, `formula_lower(S(t))` |
| `TEXT(x)` | Number: `formula_text(X)`. Date/Time: `replace(X, 'T', ' ')`. Text or Date: `X` |
| `ISPICKVAL(f, "v")` | `(S(f) = 'v' COLLATE BINARY)` |
| `INCLUDES(f, "v")` | `(instr(';' \|\| S(f) \|\| ';', ';v;') > 0)` |
| `ROUND(x, p)` | `formula_round(N(x), p)` |
| `TODAY()`, `NOW()` | `:today`, `:now` |
| `DATEVALUE(x)` | Date/Time: `formula_day(X, :zone)`. Text: `formula_datevalue(X)` |
| `DATE(y, m, d)` | `formula_date(N(y), N(m), N(d))` |
| `YEAR(d)`, `MONTH(d)`, `DAY(d)` | `CAST(substr(D, 1, 4) AS INTEGER)`, `substr(D, 6, 2)`, `substr(D, 9, 2)` likewise |
| `ADDMONTHS(d, n)` | `formula_addmonths(D, N(n), :zone)` |
| `$User.Id`, `.Name`, `.Email`, `.Roles` | `:user_id`, `:user_name`, `:user_email`, `:user_roles` |

`Eval` does the same arithmetic in the same order on the same 64-bit numbers, so the two
agree to the last bit: whole days and seconds are counted as whole numbers before any
division, and `ROUND` is `trunc(x × 10^places × 1.000000000001 ± 0.5) ÷ 10^places`, the
small factor being what makes `1.005` round as it is written.

## The examples

Each is given with what it is for and what it comes to on a sample record, and each is a
test of the package, in both readings.

The opportunity is "Acme Supply: 40 seats": Amount $4,680.00 (stored `468000`), Probability
75% (stored `75`), stage Proposal/Price Quote (category `open`), close date `2027-01-31`,
made `2026-12-02T16:00:00Z`, next step blank, Regions (a custom multi-select picklist,
`regions__c`) `West;Mountain`, the custom fields `discount_percent__c` (percent) and
`discount_reason__c` (text) blank, owner Ben Hale (id 2). Its account is Acme Supply:
Industry blank, Annual Revenue $2,500,000.00, owner Ben Hale, whose email is
`ben@northwind.example`. Before this save its stage was Prospecting and its Amount
$4,000.00. Today is `2026-12-05`, now is `2026-12-05T18:30:00Z`, the company's time zone is
America/Denver, the currency has two decimal places, and Ben is signed in, with the role
`sales`.

The first twelve are written exactly as they would be in Salesforce, with its field names,
and must work unchanged.

| # | For | Formula | Comes to |
|---|---|---|---|
| 1 | Expected revenue (a formula field, currency) | `Amount * Probability` | 3510 |
| 2 | Commission once won (currency) | `IF(ISPICKVAL(StageName, "Closed Won"), Amount * 0.02, 0)` | 0 |
| 3 | A 1 for each won deal, to add up in a report (number) | `IF(ISPICKVAL(StageName,"Closed Won"), 1, 0)` | 0 |
| 4 | Days until it closes (number) | `CloseDate - TODAY()` | 57 |
| 5 | Its age in days (number) | `TODAY() - DATEVALUE(CreatedDate)` | 3 |
| 6 | Validation: a won deal must be at 100% | `AND(ISPICKVAL(StageName, "Closed Won"), Probability <> 1)` | false: saves |
| 7 | Validation: the close date cannot be in the past | `CloseDate < TODAY()` | false: saves |
| 8 | Validation: a large deal needs a next step | `AND(Amount > 100000, ISBLANK(NextStep))` | false: saves |
| 9 | Validation: a discount over 30% needs a reason (custom fields) | `Discount_Percent__c > 0.30 && ISBLANK(Discount_Reason__c)` | false: the blank discount reads as 0 |
| 10 | The account's industry, or a word when it has none (text) | `BLANKVALUE(TEXT(Account.Industry), "Unknown")` | Unknown |
| 11 | How complete the record is, as a share (percent) | `(IF(ISBLANK(Amount), 0, 1) + IF(ISBLANK(NextStep), 0, 1) + IF(ISBLANK(CloseDate), 0, 1)) / 3` | two thirds, shown as 67% |
| 12 | A label for a list (text) | `Name & " (" & TEXT(Probability * 100) & "%)"` | Acme Supply: 40 seats (75%) |

The next eight use the same language in the CRM's own places. The lead is Dana Reyes
(`dana@acme.example`, no title, not converted). The case is hers: priority Normal, stage
Open, subject "Cannot export invoices", its contact Dana, whose account is Acme Supply. The
quote has subtotal $4,900.00, total $4,680.00, no tax or shipping.

| # | For | Formula | Comes to |
|---|---|---|---|
| 13 | A person's name field (lead, contact) | `IF(ISBLANK(last_name), BLANKVALUE(first_name, email), IF(ISBLANK(first_name), last_name, first_name & " " & last_name))` | Dana Reyes |
| 14 | A roll-up's filter on an account's opportunities: only the won ones | `IsWon` | false for this opportunity |
| 15 | A quote's grand total (currency) | `total + tax + shipping` | 4680 |
| 16 | A flow's condition: only leads with a work address | `NOT(ISBLANK(Email)) && !CONTAINS(LOWER(Email), "@gmail.com")` | true |
| 17 | An SLA policy: urgent cases from large accounts | `ISPICKVAL(Priority, "Urgent") && Account.AnnualRevenue >= 1000000` | false |
| 18 | A scoring rule: a title that sounds senior | `OR(CONTAINS(LOWER(Title), "director"), CONTAINS(LOWER(Title), "vp"), CONTAINS(LOWER(Title), "chief"))` | false |
| 19 | A flow step's condition, three days on: the lead was not converted | `ISBLANK(ConvertedDate)` | true |
| 20 | Validation on a case: solved needs a subject of some length. A comment is ignored | `ISPICKVAL(Status, "Solved") /* the stage's name */ && LEN(Subject) < 5` | false |

The last fourteen are the rest of the language, on the opportunity unless it says
otherwise.

| # | For | Formula | Comes to |
|---|---|---|---|
| 21 | Two dots, on one of the opportunity's line items | `Opportunity.Account.Name` | Acme Supply |
| 22 | Two dots, on the case: its contact's account | `Contact.Account.AnnualRevenue >= 1000000` | true |
| 23 | A number for each stage | `CASE(StageName, "Prospecting", 1, "Proposal/Price Quote", 2, "Negotiation/Review", 3, 0)` | 2 |
| 24 | A seventh, to the cent | `ROUND(Amount / 7, 2)` | 668.57 |
| 25 | The quarter it closes in (text) | `"Q" & TEXT(ROUND((MONTH(CloseDate) + 1) / 3, 0)) & " " & TEXT(YEAR(CloseDate))` | Q1 2027 |
| 26 | The last day of the month it closes in (date) | `ADDMONTHS(DATE(YEAR(CloseDate), MONTH(CloseDate), 1), 1) - 1` | 2027-01-31 |
| 27 | A month after it closes (date) | `ADDMONTHS(CloseDate, 1)` | 2027-02-28 |
| 28 | Whose deal it is, by its name | `BEGINS(Name, "Acme")` | true |
| 29 | One of several regions | `INCLUDES(Regions__c, "Mountain")` | true |
| 30 | Validation: only an Admin may lower a deal's amount | `AND(NOT(ISNEW()), ISCHANGED(Amount), Amount < PRIORVALUE(Amount), NOT(INCLUDES($User.Roles, "admin")))` | false: it went up |
| 31 | Validation: a won deal stays won | `ISCHANGED(StageName) && ISPICKVAL(PRIORVALUE(StageName), "Closed Won")` | false: it was Prospecting |
| 32 | Validation: only its owner moves the close date | `ISCHANGED(CloseDate) && OwnerId <> $User.Id` | false |
| 33 | Open or not, whatever the stage is called | `Stage.Category = "open" && NOT(IsClosed)` | true |
| 34 | Days since the lead converted (number), on the lead | `TODAY() - ConvertedDate` | blank |

Notes on these:

- 1 and 6: a percent is a fraction, so 75% is `0.75` and "at 100%" is `= 1`.
- 3 is the usual way to make won deals something a report can add up.
- 4: a Date minus a Date is whole days.
- 5: `CreatedDate` is a Date/Time, so it is turned into its day first. 16:00 UTC on
  2 December is 2 December in Denver.
- 9: `&&` and `AND()` are the same; the fields are a customer's own.
- 10: `TEXT()` of a picklist is its value; here it could be left out.
- 11 is 2 of 3, since Next Step is blank: `ISBLANK` sees a blank for what it is.
- 14 and 33: `IsWon` and `IsClosed` are formula fields over the stage's category, put in
  place when the formula is parsed, so both read `stage_id` and the stage's `category`.
- 17 and 22 compare in dollars: `1000000` is one million, whatever the stored cents.
- 19, 20 and 34: `ConvertedDate` is the formula field `converted_date`, a Date, and `Status`
  is the alias of a case's stage.
- 25: months 1 to 3 give 1, 4 to 6 give 2, and so on.
- 27: 31 January is its month's last day, so the answer is February's.
- 30 to 32 have no SQL reading; they are worked out on the record being saved, with what it
  held before.
- 34: a Date minus a blank Date is blank, and the field shows nothing.
