# What a spreadsheet should hold

As llocal CRM 0.9.1 reads one, checked 2026-12-09. The CRM's `docs/IMPORT.md` describes the bundle
format and the rest of Import in full.

- **One object a sheet.** A workbook's sheets are each an object: name the sheet for it
  (Accounts, Contacts). A CSV file is one object, named by its file.
- **The first row names the columns**, which are matched to fields by name, and each column's
  type is judged from its values: `Account Name`, `Email`, `Phone`, `Close Date`, `Amount`.
- **An id column**, if the source has one (`Id`): a second run finds each row's record again by
  it. Without one, a row is found again by its email, or else its name.
- **Dates** as `2026-12-05`; **money** as plain numbers in the company's one currency; **yes and
  no** as true and false, or yes and no.
- Up to 500 columns and two million rows a sheet.
- **Files** don't come in a spreadsheet; a bundle carries them.
