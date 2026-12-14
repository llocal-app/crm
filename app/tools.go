package app

import (
	"encoding/json"
	"strings"

	"llocal.app/kit"
)

// The tools a person's AI agent has: each is one of the routes in api.go, called as that
// person, so it does what they may do in the CRM and no more. None is written for one
// object: describe_crm says what objects and fields there are, and the others take the
// object's name.

// args is a tool's arguments as a JSON schema. Each is "name type: what it is"; a name that
// ends ? may be left out. A type is string, integer, boolean, object, strings or integers.
func args(each ...string) json.RawMessage {
	properties, required := map[string]any{}, []string{}
	for _, arg := range each {
		head, about, _ := strings.Cut(arg, ": ")
		name, kind, _ := strings.Cut(head, " ")
		property := map[string]any{"type": kind, "description": about}
		if of, list := strings.CutSuffix(kind, "s"); list {
			property["type"], property["items"] = "array", map[string]string{"type": of}
		}
		if name, optional := strings.CutSuffix(name, "?"); optional {
			properties[name] = property
		} else {
			properties[name], required = property, append(required, name)
		}
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false})
	return schema
}

const (
	object = "object string: the object's name, from describe_crm: account, contact, lead, opportunity, case, task, or a custom one like project__c"
	record = "id integer: the record's id, from find_records or search_crm"
	values = "values object: the fields to set, by name, as describe_crm lists them for the object. Money is a whole number of the currency's smallest unit (1250 for 12.50), " +
		"a date is 2026-12-05, a time is 2026-12-05T15:04:05Z, yes or no is true or false, a picklist is one of its values, a lookup is the id of the record it points at, " +
		"a stage is its name. null empties a field"
)

func tools(app *kit.App) {
	app.Tool("GET /api/describe", kit.Tool{Name: "describe_crm", Title: "Describe the CRM",
		Description: "What the CRM holds. With no object: every object the person may read, by name. With an object: its fields (name, label, type, a picklist's values, " +
			"what a lookup points at, whether it is required or read only), its stages if it has them, and the objects whose records look up to it. " +
			"Call it before finding or changing records of an object you have not seen: field names, custom ones included, come from here.",
		Input: args("object? string: an object's name, for its fields")})
	app.Tool("GET /api/records/{object}", kit.Tool{Name: "find_records", Title: "Find records",
		Description: "A list of an object's records the person may read, 50 at a time, as {records, next}. Each record has its id and the fields asked for; beside a lookup " +
			"or a stage, <field>.name is the name of what it points at. Narrow it with filter, q or scope and ask only for the fields you need: an answer over 32 KB fails. " +
			"With totals, answers how many records there are and the sums of the fields named, not the records.",
		Input: args(object,
			"fields? string: the fields to return, separated by commas; a field of a record it looks up to is written account_id.industry. Left out: the object's usual columns",
			`filter? strings: conditions that must all hold, each "field op value": "amount > 100000", "stage_id = Negotiation/Review", "close_date = this_month", `+
				`"owner_id = me", "email blank". op is one of = != < <= > >= contains starts in includes blank not_blank. A day may be today, yesterday, tomorrow, this_week, `+
				`last_week, next_week, this_month, last_month, next_month, this_quarter, this_year, last_30_days or next_7_days; a quarter and a year follow the company's fiscal `+
				`year (this_fiscal_quarter says so too), and this_calendar_quarter or last_calendar_year are the calendar's`,
			"q? string: words to look for in the records' names and searchable fields",
			"tag? string: only records with this tag",
			"scope? string: mine for what the person has, my_teams for what their teams have, recent for what they opened lately, waiting for where a customer wrote last on a linked mail thread (each record then says waiting_since; the person's own first, the longest wait next)",
			"sort? string: fields to sort by, separated by commas; a leading - is downwards: -amount,name",
			"after? string: the next value of the answer before, for the records after it",
			"limit? integer: how many, 50 unless set and 200 at most",
			"totals? string: fields to sum, separated by commas, or empty for only the count: answers {count, sums} and no records")})
	app.Tool("GET /api/records/{object}/{id}", kit.Tool{Name: "get_record", Title: "Read a record",
		Description: "One record: every field the person may see, by name, with <field>.name beside each lookup and stage. Fails with a sentence when there is no such " +
			"record or it is not theirs to read.",
		Input: args(object, record, "fields? string: only these fields, separated by commas")})
	app.Tool("GET /api/records/{object}/{id}/related", kit.Tool{Name: "list_related", Title: "List a record's related records",
		Description: "The records that look up to this one, a list for each object and lookup (an account's contacts, opportunities and cases): how many there are and the " +
			"first five of each. For more of one list, use find_records with a filter on that lookup.",
		Input: args(object, record)})
	app.Tool("GET /api/records/{object}/{id}/history", kit.Tool{Name: "read_history", Title: "Read a record's history",
		Description: "What happened to a record, newest first: each change to a tracked field with its old and new value, who made it and when, and through which AI " +
			"connection if one; and when it was deleted, restored or merged.",
		Input: args(object, record)})
	app.Tool("GET /api/search", kit.Tool{Name: "search_crm", Title: "Search the CRM",
		Description: "Records of any object whose name or searchable fields have all the words given, best first: each one's id, object and name, and for a case its subject (title). A case's number, as 529 or #529, finds it. Use it when you know " +
			"what something is called and not what kind of record it is. With object, only that object's records; with names, only names that start with the words.",
		Input: args("q string: the words; each may be the start of a word", "object? string: only records of this object", "names? boolean: match names only, as a lookup's type-ahead does")})
	app.Tool("GET /api/bin", kit.Tool{Name: "list_bin", Title: "List the Recycle Bin",
		Description: "What was deleted in the last 30 days and can be restored, newest first: each record's id, object, name, when it was deleted and by whom.",
		Input:       args("limit? integer: how many, 200 at most; 50 is plenty and keeps the answer small")})

	app.Tool("POST /api/records/{object}", kit.Tool{Name: "create_record", Title: "Create a record",
		Description: "Makes a record of the object, owned by the person unless owner_id says otherwise, and answers it with its id. A refusal is a sentence for each field " +
			"that is wrong or missing. Ask the person before making records they did not ask for.",
		Input: args(object, values)})
	app.Tool("PATCH /api/records/{object}/{id}", kit.Tool{Name: "update_record", Title: "Change a record",
		Description: "Changes the fields given and leaves the rest. Answers the record as it is now. Send was, the values you read for the fields you are changing, and the " +
			"change is refused if someone else changed one of them meanwhile, so nothing is overwritten unseen. Where a flow needs an approval for the change, it is " +
			"not made yet: the answer's held says whom it waits for (tell the person), and the record stays as it was until they approve. Where the change takes the " +
			"record out of the person's sight (handed to someone whose records they may not read), it is made and the answer is out_of_sight true, with no record.",
		Input: args(object, record, values, "was? object: the values you last read for the fields in values, by name")})
	app.Tool("DELETE /api/records/{object}/{id}", kit.Tool{Name: "delete_record", Title: "Delete a record",
		Description: "Moves a record to the Recycle Bin, with what belongs to it (an account's contacts and opportunities, an opportunity's products), where restore_record " +
			"brings it back for 30 days. A line that belongs to another record (a product on an opportunity, a campaign member) is removed for good. Ask the person first.",
		Input: args(object, record)})
	app.Tool("POST /api/records/{object}/bulk", kit.Tool{Name: "change_records", Title: "Change or delete several records",
		Description: "Makes one change to up to 200 records of an object, or deletes them: all of them or, if one is refused, none, with the sentence that says which and why.",
		Input:       args(object, "ids integers: the records' ids", "values? object: the fields to set on every one, as update_record takes them", "delete? boolean: true to delete them instead")})
	app.Tool("POST /api/records/{object}/{id}/merge", kit.Tool{Name: "merge_records", Title: "Merge two records",
		Description: "Folds one record into another of the same object: everything that pointed at the one given as from (contacts, tasks, mail, files, history in other " +
			"systems) points at the one that stays, values are set on it, and the other is deleted for good. It cannot be undone: ask the person first.",
		Input: args(object, "id integer: the record that stays", "from integer: the record that is folded into it and deleted", "values? object: fields to set on the record that stays")})
	app.Tool("POST /api/records/{object}/{id}/view", kit.Tool{Name: "mark_viewed", Title: "Mark a record as viewed",
		Description: "Puts a record at the top of the person's Recently viewed. Use it when you open a record for them to look at; not for records you only read.",
		Input:       args(object, record)})
	app.Tool("POST /api/bin/{id}/restore", kit.Tool{Name: "restore_record", Title: "Restore a record",
		Description: "Brings a record back from the Recycle Bin, with what went with it.", Input: args("id integer: the record's id, from list_bin")})
	app.Tool("POST /api/views/{object}", kit.Tool{Name: "save_view", Title: "Save a list view",
		Description: "Saves a list of an object's records as a view the person finds again: its name, filters, columns and sort. With id it changes that view. It is the " +
			"person's own (is_mine true) unless they are an Admin saving one for everyone. Answers the view's id.",
		Input: args(object, "name string: what the view is called", "is_mine? boolean: true for the person's own view",
			"id? integer: an existing view to change, from describe_crm", "scope? string: all, mine, my_teams, recent or waiting", "columns? strings: field names, in order",
			`filters? objects: each {"field": "amount", "op": ">", "value": 100000}`, "sort? strings: field names, a leading - downwards",
			"layout? string: table or board", "board_field? string: a board's columns: a stage or picklist field")})
	app.Tool("DELETE /api/views/{id}", kit.Tool{Name: "delete_view", Title: "Delete a list view",
		Description: "Removes a saved view: one of the person's own, or for an Admin one everyone sees. All, Mine and Recently viewed stay.", Input: args("id integer: the view's id")})

	app.Tool("POST /api/setup/fields", kit.Tool{Name: "add_field", Title: "Add a custom field",
		Description: "Adds a field to an object, for an Admin. Its name is made from the label and ends __c. Types: text, long_text, rich_text, number, currency, percent, " +
			"date, datetime, checkbox, picklist, multi_picklist, email, phone, url, lookup, auto_number, formula, rollup. Answers the field. Ask the person first.",
		Input: args(object, "label string: what people call it, like Renewal Date", "type string: one of the types",
			`values? objects: a picklist's values, in order, each {"value": "Gold"}, or with controlling_field {"value": "Gold", "when": ["Retail"]}: offered only while that field is Retail`,
			"controlling_field? string: another picklist of the object whose value says which of these values are offered: a value with a when only while it holds one of those",
			"lookup? string: the object a lookup points at", "on_delete? string: for a lookup: clear, cascade or restrict",
			"formula? string: a formula field's formula, in the CRM's formula language, like Amount * Probability", "formula_type? string: what the formula gives: text, number, currency, percent, date, datetime or checkbox",
			"rollup? object: {fn: count, sum, min or max; object: the object whose records look up to this one; lookup: their lookup field; field: the field to sum}",
			"format? string: an auto_number's format, like INV-{0000}", "scale? integer: a number's decimal places", "help? string: a line of help",
			"default_value? string: what a new record starts with", "is_required? boolean", "is_unique? boolean", "is_indexed? boolean: it is filtered often", "is_tracked? boolean: its changes are kept in history",
			"is_searchable? boolean: its text is searched")})
	app.Tool("PATCH /api/setup/fields/{object}/{field}", kit.Tool{Name: "change_field", Title: "Change a field",
		Description: "Changes a field, for an Admin: its label, help, default_value, whether it is required, tracked, searchable or filtered often, a formula field's formula, " +
			"a picklist's values (the whole list in order: a value left out is retired, not deleted) and the picklist they depend on, or a custom field's name, which rewrites the formulas that name it.",
		Input: args(object, "field string: the field's name", "label? string", "help? string", "default_value? string", "name? string: a custom field's new name",
			"formula? string", `values? objects: the whole list, each {"value": "Gold"}, or with controlling_field {"value": "Gold", "when": ["Retail"]}: offered only while that field is Retail`,
			"controlling_field? string: the picklist these values depend on; empty for none", "is_required? boolean", "is_tracked? boolean", "is_searchable? boolean", "is_indexed? boolean")})
	app.Tool("DELETE /api/setup/fields/{object}/{field}", kit.Tool{Name: "remove_field", Title: "Remove a custom field",
		Description: "Removes a custom field, for an Admin: it is gone from every screen at once, and its values go for good 30 days on. Ask the person first.",
		Input:       args(object, "field string: the field's name, ending __c")})
	app.Tool("POST /api/setup/fields/{id}/restore", kit.Tool{Name: "restore_field", Title: "Restore a removed field",
		Description: "Puts back a custom field removed in the last 30 days, with its values.", Input: args("id integer: the field's id")})
	app.Tool("POST /api/setup/rules/{object}", kit.Tool{Name: "save_rule", Title: "Save a validation rule",
		Description: "Makes a validation rule on an object, for an Admin, or with id changes one: when its criteria are true of a save, the save is refused with its " +
			"message, shown beside its field. Criteria are a formula in the CRM's formula language that gives true or false, and may use ISNEW(), ISCHANGED(field) " +
			"and PRIORVALUE(field): AND(ISCHANGED(Amount), Amount < PRIORVALUE(Amount)). describe_crm lists an object's rules' ids. Answers the rule's id. Ask the person first.",
		Input: args(object, "name string: what the rule is called, like Amount only goes up", "criteria string: when this is true, the save is refused",
			"message string: the sentence people are shown, saying what to change", "field? string: the field to show the message beside; left out, at the top",
			"is_active? boolean: false to keep the rule without it refusing anything", "id? integer: an existing rule to change")})
	app.Tool("DELETE /api/setup/rules/{id}", kit.Tool{Name: "remove_rule", Title: "Remove a validation rule",
		Description: "Deletes a validation rule, for an Admin. To stop it refusing for a while, save it with is_active false instead.", Input: args("id integer: the rule's id")})
	app.Tool("POST /api/setup/objects", kit.Tool{Name: "add_object", Title: "Add a custom object",
		Description: "Makes a custom object, for an Admin: its records have a name, an owner, list views, search and the Recycle Bin from the start. Its name is made from " +
			"the label and ends __c. Answers the object. Ask the person first.",
		Input: args("label string: one record of it, like Project", "plural_label? string: several, like Projects", "tab? string: sales or service, to give it a tab there",
			"default_access? string: edit (everyone changes every record), read or private", "name_format? string: number its records instead of naming them, like P-{0000}",
			"fields? objects: fields to add to it, each as add_field takes them")})
	app.Tool("PATCH /api/setup/objects/{object}", kit.Tool{Name: "change_object", Title: "Change an object",
		Description: "Changes an object's label, plural label or default access, for an Admin.",
		Input:       args(object, "label? string", "plural_label? string", "icon? string", "default_access? string: edit, read or private")})
	app.Tool("DELETE /api/setup/objects/{object}", kit.Tool{Name: "remove_object", Title: "Remove a custom object",
		Description: "Removes a custom object, for an Admin: it is gone at once, and its records go for good 30 days on. Ask the person first.", Input: args(object)})
	app.Tool("POST /api/setup/objects/{object}/restore", kit.Tool{Name: "restore_object", Title: "Restore a removed object",
		Description: "Puts back a custom object removed in the last 30 days, with its records.", Input: args(object)})
	app.Tool("GET /api/setup/access", kit.Tool{Name: "read_access", Title: "Read who may do what",
		Description: "For an Admin: the CRM's roles, who holds each and who is in each team (given at llocal, where people are added and given roles), what each role " +
			"may do with each object (create, read, edit, delete, view_all, modify_all), each object's default_access (edit: everyone changes every record; read: " +
			"everyone reads every record; private: its owner, its team, a Manager in a team with its owner, and those with view_all; parent: as the record it " +
			"belongs to), which fields are hidden or read_only for a role, which objects each team may hold, and for someone gone how many records they still have."})
	app.Tool("PATCH /api/setup/access/objects/{object}", kit.Tool{Name: "set_object_access", Title: "Change what roles may do with an object",
		Description: "For an Admin: an object's default_access, and for each role named the whole of what it may do with the object's records. Admin may always do " +
			"everything. A role that creates, edits, deletes or views all also reads; one that deletes also edits; one with modify_all also edits, deletes and " +
			"views all. Ask the person first: it changes what everyone holding the role sees.",
		Input: args(object, "default_access? string: edit, read or private", `rights? object: by role (manager, sales, support, viewer), each `+
			`{"create": true, "read": true, "edit": true, "delete": false, "view_all": false, "modify_all": false}`)})
	app.Tool("PATCH /api/setup/access/fields/{object}/{field}", kit.Tool{Name: "set_field_access", Title: "Hide a field from a role, or make it read-only",
		Description: "For an Admin: for each role named, whether a field is hidden, read_only, or neither (an empty string). A hidden field is gone everywhere for " +
			"someone whose every role hides it, with whatever is worked out from it. Ask the person first.",
		Input: args(object, "field string: the field's name", `roles object: by role, "hidden", "read_only" or "" for neither, like {"sales": "hidden"}`)})
	app.Tool("PATCH /api/setup/access/teams/{id}", kit.Tool{Name: "set_team_objects", Title: "Say which records a team may hold",
		Description: "For an Admin: the objects whose records a team may hold until someone takes them, like lead and case: the whole list. Teams themselves are made at llocal.",
		Input:       args("id integer: the team's id, from read_access", "objects strings: the objects' names")})
	app.Tool("POST /api/setup/people/{id}/hand-on", kit.Tool{Name: "hand_on_records", Title: "Hand someone's records on",
		Description: "For an Admin: gives every record a person has, usually someone gone from llocal, to someone else who may open the CRM, a slice at a time. " +
			"Ask the person first.",
		Input: args("id integer: the person whose records they are, from read_access", "to integer: who takes them")})
	app.Tool("GET /api/setup/audit", kit.Tool{Name: "read_setup_audit", Title: "Read who changed Setup",
		Description: "For an Admin: who changed what in Setup and when, newest first, and through which AI connection if one: objects, fields, rules, access, people's records handed on.",
		Input:       args("before? integer: the id of a line, for the lines before it", "limit? integer: how many, 100 at most")})
	app.Tool("GET /api/me/settings", kit.Tool{Name: "read_my_settings", Title: "Read your own settings",
		Description: "The person's own settings: whether they are away (skipped when work is handed round their team), their time zone, their signature, what they are told about and how, their home app, and the team their case queue shows (queue_team_id; null for every team)."})
	app.Tool("PATCH /api/me/settings", kit.Tool{Name: "change_my_settings", Title: "Change your own settings",
		Description: "Changes the person's own settings given, and nobody else's. Ask the person first.",
		Input: args("is_away? boolean", "time_zone? string: like America/Denver; null for the company's", "signature? string",
			`notify? object: for each kind of notice, bell, mail, both or off, like {"mention": "both"}`, "home_app? string: sales or service",
			"queue_team_id? integer: the team whose queue the case queue shows, from case_teams; null for every team")})
	app.Tool("POST /api/work", kit.Tool{Name: "do_due_work", Title: "Do due work",
		Description: "Does one slice of the CRM's waiting work (an index being made, the Recycle Bin being emptied) and answers whether more is due. The CRM does this itself; " +
			"call it only to hurry something the person is waiting on."})
	salesTools(app)
	sameTools(app)
	flowTools(app)
	app.Tool("GET /api/reports", kit.Tool{Name: "list_reports", Title: "List reports",
		Description: "The reports the person may open, their own and the shared ones (the ready-made among them: pipeline by stage, forecast by month, cases by status and the " +
			"rest): each one's id, name, folder, the object it is of and its definition. Run one with run_report."})
	app.Tool("GET /api/reports/run", kit.Tool{Name: "run_report", Title: "Run a report",
		Description: "A report's figures as the person may see them: how many records, a row for each group with its count and figures (and its figure in each column " +
			"across, and the groups inside it), and the totals. Give the id of a saved report from list_reports, or a definition to ask something new: an object, up to two " +
			"fields to group rows by and one across, figures (count, sum, avg, min, max of a field, or share: the percent where it is ticked), and filters as find_records " +
			"takes them. hidden names fields the report reads that the person may not see: it then has no figures. Money is in the currency's smallest unit.",
		Input: args("id? integer: a saved report's id, from list_reports",
			`definition? string: instead of id, JSON like {"object": "opportunity", "rows": [{"field": "stage_id"}], "across": {"field": "close_date", "by": "month"}, `+
				`"values": [{"fn": "sum", "field": "amount"}], "filters": [{"field": "is_closed", "op": "=", "value": false}]}. A day is grouped by day, week, month, quarter, year or age. `+
				`with names one related object: a lookup ("account_id", its fields then "account_id.industry"), another object's lookup here ("opportunity.account_id", its `+
				`fields "opportunity.amount"), or "history" for the time in each stage ("history.stage", "history.days")`,
			"period? string: put on the report's date in place of its own: this_quarter, last_quarter, this_month, last_month, this_year, last_30_days, last_90_days; a quarter and a year are the fiscal ones, this_calendar_quarter and this_calendar_year the calendar's",
			"whose? string: mine, my_teams, team:<id> or user:<id>; left out, everything the person may read")})
	app.Tool("GET /api/reports/rows", kit.Tool{Name: "report_records", Title: "Read the records behind a report",
		Description: "A page of the records a report counts, as the person may see them, with the report's columns: every one, or with at those of one group. Each has its id " +
			"and _object, the object it is a record of. For the next page pass after, the next of the answer before.",
		Input: args("id? integer: a saved report's id", "definition? string: instead of id, a definition as run_report takes it",
			`at? string: JSON, a value for each grouping in turn (the rows' and then the one across), null for any: [{"value": "Web"}, null]`,
			"sort? string: columns to sort by, separated by commas; a leading - is downwards", "after? string: the next value of the answer before", "limit? integer: how many, 50 unless set and 200 at most",
			"period? string: as run_report takes it", "whose? string: as run_report takes it")})
	app.Tool("POST /api/reports", kit.Tool{Name: "save_report", Title: "Save a report",
		Description: "Keeps a report the person can open again, answers it with its id. It is theirs alone unless folder names a shared folder, which is made if there is none. " +
			"A definition that cannot be answered is refused with the reason. Ask the person before saving one they did not ask for.",
		Input: args("name string: what the report is called", "definition object: the question, as run_report's definition describes it", "folder? string: a shared folder's name; left out, the person's alone")})
	app.Tool("PUT /api/reports/{id}", kit.Tool{Name: "change_report", Title: "Change a saved report",
		Description: "Replaces a saved report's name, folder and definition: its maker's to change, or an Admin's. A ready-made report stays as it is: save a copy with save_report.",
		Input:       args("id integer: the report's id", "name string", "definition object", "folder? string: a shared folder's name, or empty for the person's alone")})
	app.Tool("DELETE /api/reports/{id}", kit.Tool{Name: "delete_report", Title: "Delete a saved report",
		Description: "Deletes a saved report for good, with its place on any dashboard and its schedules: its maker's to delete, or an Admin's. Ask the person first.",
		Input:       args("id integer: the report's id")})
	app.Tool("PUT /api/reports/{id}/schedule", kit.Tool{Name: "schedule_report", Title: "Send a report on a schedule",
		Description: "Sets when the person has a report sent and to whom: it lands in each person's bell with a link, and by mail once a mailbox is connected. " +
			"Leave every out to stop it. A report that is the person's alone goes only to them. Ask the person first.",
		Input: args("id integer: the report's id", "every? string: day, week or month", "hour? integer: the hour of the company's day, 0 to 23",
			"weekday? integer: for a week, 0 (Sunday) to 6", "recipients? integers: the people's ids, from find_records on user")})
	app.Tool("GET /api/dashboards", kit.Tool{Name: "list_dashboards", Title: "List dashboards",
		Description: "The dashboards the person may open, their own and the shared ones: each one's id, name and folder."})
	app.Tool("GET /api/dashboards/{id}", kit.Tool{Name: "read_dashboard", Title: "Read a dashboard",
		Description: "A dashboard's tiles in order, each with the report it draws: run each with run_report, with the period and whose the person wants.",
		Input:       args("id integer: the dashboard's id, from list_dashboards")})
	app.Tool("POST /api/dashboards", kit.Tool{Name: "make_dashboard", Title: "Make a dashboard",
		Description: "Makes a dashboard of saved reports, a tile each in order. It is the person's alone unless folder names a shared folder, which is made if there is none; " +
			"a shared dashboard's reports must be in shared folders. Answers it with its id and tiles. Ask the person first.",
		Input: args("name string: what it is called", "folder? string: a shared folder's name; left out, the person's alone",
			`tiles? objects: in order, each {"report_id": from list_reports or save_report, "title"?: in place of the report's name, "width"? and "height"?: 1 to 4}`)})
	app.Tool("POST /api/dashboards/{id}/tiles", kit.Tool{Name: "add_dashboard_tile", Title: "Add a report to a dashboard",
		Description: "Puts a saved report on a dashboard as its last tile: the dashboard is its maker's to change, or an Admin's. Ask the person first.",
		Input:       args("id integer: the dashboard's id", "report_id integer: the report's id, from list_reports")})
	importTools(app)
	pullTools(app)
}
