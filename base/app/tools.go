package app

import (
	"encoding/json"
	"maps"
	"strings"

	"llocal.app/kit"
)

type schema struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
	Required   []string       `json:"required"`
	Additional bool           `json:"additionalProperties"`
}

func Args(each ...string) json.RawMessage {
	s := schema{Type: "object", Properties: map[string]any{}, Required: []string{}}
	for _, arg := range each {
		head, about, _ := strings.Cut(arg, ": ")
		name, kind, _ := strings.Cut(head, " ")
		property := map[string]any{"type": kind, "description": about}
		if of, list := strings.CutSuffix(kind, "s"); list {
			property["type"], property["items"] = "array", map[string]string{"type": of}
		}
		name, optional := strings.CutSuffix(name, "?")
		if s.Properties[name] = property; !optional {
			s.Required = append(s.Required, name)
		}
	}
	raw, _ := json.Marshal(s)
	return raw
}

func joined(a, b json.RawMessage) json.RawMessage {
	var s, more schema
	json.Unmarshal(a, &s)
	json.Unmarshal(b, &more)
	maps.Copy(s.Properties, more.Properties)
	s.Required = append(s.Required, more.Required...)
	raw, _ := json.Marshal(s)
	return raw
}

const (
	Object = "object string: the object's name, from describe_{name}: {objects}, or a custom one like project__c"
	Record = "id integer: the record's id, from find_records or search"
	Values = "values object: the fields to set, by name, as describe_{name} lists them for the object. Money is a whole number of the currency's smallest unit (1250 for 12.50), " +
		"a date is 2026-12-05, a time is 2026-12-05T15:04:05Z, yes or no is true or false, a picklist is one of its values, a lookup is the id of the record it points at, " +
		"a stage is its name, a rich text is Markdown. null empties a field"
)

func (a *App) recordTools(on shared) {
	on.Get("/api/tools", a.As(a.readTools))
	on.Tool("GET /api/tools", kit.Tool{Name: "read_tools", Title: "Read how a few tools are called",
		Description: "The words and the arguments of the tools named, as the whole list of {app}'s tools has them. That list is long: with the names a skill gives, read these in its place. It changes nothing.",
		Input:       Args("names strings: the tools' names")})
	on.Tool("GET /api/describe", kit.Tool{Name: "describe_{name}", Title: "Describe {app}",
		Description: "What {app} holds. With no object: every object the person may read, by name. With an object: its fields (name, label, type, a picklist's values, " +
			"what a lookup points at, whether it is required or read only), its stages if it has them, and the objects whose records look up to it. " +
			"Call it before finding or changing records of an object you have not seen: field names, custom ones included, come from here.",
		Input: Args("object? string: an object's name, for its fields")})
	on.Tool("GET /api/records/{object}", kit.Tool{Name: "find_records", Title: "Find records",
		Description: "A list of an object's records the person may read, 50 at a time, as {records, next}. Each record has its id and the fields asked for; beside a lookup " +
			"or a stage, <field>.name is the name of what it points at. Narrow it with filter, q or scope and ask only for the fields you need: an answer over 32 KB fails. " +
			"With totals, answers how many records there are and the sums of the fields named, not the records.",
		Input: Args(Object,
			"fields? string: the fields to return, separated by commas; a field of a record it looks up to is written owner_id.name. Left out: the object's usual columns",
			`filter? strings: conditions that must all hold, each "field op value": "amount > 100000", "stage_id = New", "created_at = this_month", `+
				`"owner_id = me", "email blank". op is one of = != < <= > >= contains starts in includes blank not_blank. A day may be today, yesterday, tomorrow, this_week, `+
				`last_week, next_week, this_month, last_month, next_month, this_quarter, this_year, last_30_days or next_7_days; a quarter and a year follow the company's fiscal `+
				`year (this_fiscal_quarter says so too), and this_calendar_quarter or last_calendar_year are the calendar's`,
			"q? string: words to look for in the records' names and searchable fields",
			"tag? string: only records with this tag",
			"scope? string: mine for what the person has, my_teams for what their teams have, recent for what they opened lately, worked for what they last made, changed or wrote on, waiting for where someone outside wrote last on a linked thread (each record then says waiting_since; the person's own first, the longest wait next)",
			"sort? string: fields to sort by, separated by commas; a leading - is downwards: -amount,name",
			"after? string: the next value of the answer before, for the records after it",
			"limit? integer: how many, 50 unless set and 200 at most",
			"totals? string: fields to sum, separated by commas, or empty for only the count: answers {count, sums} and no records")})
	on.Tool("GET /api/records/{object}/{id}", kit.Tool{Name: "get_record", Title: "Read a record",
		Description: "One record: every field the person may see, by name, with <field>.name beside each lookup and stage. Fails with a sentence when there is no such " +
			"record or it is not theirs to read.",
		Input: Args(Object, Record, "fields? string: only these fields, separated by commas")})
	on.Tool("GET /api/records/{object}/{id}/related", kit.Tool{Name: "list_related", Title: "List a record's related records",
		Description: "The records that look up to this one, a list for each object and lookup: how many there are and the " +
			"first five of each. For more of one list, use find_records with a filter on that lookup.",
		Input: Args(Object, Record)})
	on.Tool("GET /api/records/{object}/{id}/history", kit.Tool{Name: "read_history", Title: "Read a record's history",
		Description: "What happened to a record, newest first: each change to a tracked field with its old and new value, who made it and when, and through which AI " +
			"connection if one; and when it was deleted, restored or merged.",
		Input: Args(Object, Record)})
	on.Tool("GET /api/search", kit.Tool{Name: "search", Title: "Search {app}",
		Description: "Records of any object whose name or searchable fields have all the words given, best first: each one's id, object and name. A numbered record's number, as 529 or #529, finds it. Use it when you know " +
			"what something is called and not what kind of record it is. With object, only that object's records; with names, only names that start with the words.",
		Input: Args("q string: the words; each may be the start of a word", "object? string: only records of this object", "names? boolean: match names only, as a lookup's type-ahead does")})
	on.Tool("GET /api/bin", kit.Tool{Name: "list_bin", Title: "List the Recycle Bin",
		Description: "What was deleted in the last 30 days and can be restored, newest first: each record's id, object, name, when it was deleted and by whom.",
		Input:       Args("limit? integer: how many, 200 at most; 50 is plenty and keeps the answer small")})

	on.Tool("POST /api/records/{object}", kit.Tool{Name: "create_record", Title: "Create a record",
		Description: "Makes a record of the object, owned by the person unless owner_id says otherwise, and answers it with its id. A refusal is a sentence for each field " +
			"that is wrong or missing. Ask the person before making records they did not ask for.",
		Input: Args(Object, Values)})
	on.Tool("PATCH /api/records/{object}/{id}", kit.Tool{Name: "update_record", Title: "Change a record",
		Description: "Changes the fields given and leaves the rest. Answers the record as it is now. Send was, the values you read for the fields you are changing, and the " +
			"change is refused if someone else changed one of them meanwhile, so nothing is overwritten unseen. Where a flow needs an approval for the change, it is " +
			"not made yet: the answer's held says whom it waits for (tell the person), and the record stays as it was until they approve. Where the change takes the " +
			"record out of the person's sight (handed to someone whose records they may not read), it is made and the answer is out_of_sight true, with no record.",
		Input: Args(Object, Record, Values, "was? object: the values you last read for the fields in values, by name")})
	on.Tool("DELETE /api/records/{object}/{id}", kit.Tool{Name: "delete_record", Title: "Delete a record",
		Description: "Moves a record to the Recycle Bin, with what belongs to it, where restore_record " +
			"brings it back for 30 days. A line that belongs to another record is removed for good. Ask the person first.",
		Input: Args(Object, Record)})
	on.Tool("POST /api/records/{object}/bulk", kit.Tool{Name: "change_records", Title: "Change or delete several records",
		Description: "Makes one change to up to 200 records of an object, or deletes them: all of them or, if one is refused, none, with the sentence that says which and why.",
		Input:       Args(Object, "ids integers: the records' ids", "values? object: the fields to set on every one, as update_record takes them", "delete? boolean: true to delete them instead")})
	on.Tool("POST /api/records/{object}/{id}/merge", kit.Tool{Name: "merge_records", Title: "Merge two records",
		Description: "Folds one record into another of the same object: everything that pointed at the one given as from (notes, files, history in other " +
			"systems) points at the one that stays, values are set on it, and the other is deleted for good. It cannot be undone: ask the person first.",
		Input: Args(Object, "id integer: the record that stays", "from integer: the record that is folded into it and deleted", "values? object: fields to set on the record that stays")})
	on.Tool("POST /api/records/{object}/{id}/view", kit.Tool{Name: "mark_viewed", Title: "Mark a record as viewed",
		Description: "Puts a record at the top of the person's Recently viewed. Use it when you open a record for them to look at; not for records you only read.",
		Input:       Args(Object, Record)})
	on.Tool("POST /api/bin/{id}/restore", kit.Tool{Name: "restore_record", Title: "Restore a record",
		Description: "Brings a record back from the Recycle Bin, with what went with it.", Input: Args("id integer: the record's id, from list_bin")})
	on.Tool("POST /api/views/{object}", kit.Tool{Name: "save_view", Title: "Save a list view",
		Description: "Saves a list of an object's records as a view the person finds again: its name, filters, columns and sort. With id it changes that view. It is the " +
			"person's own (is_mine true) unless they are an Admin saving one for everyone; share says whom else it is for. Answers the view's id.",
		Input: Args(Object, "name string: what the view is called", "is_mine? boolean: true for the person's own view",
			"id? integer: an existing view to change, from describe_{name}", "scope? string: all, mine, my_teams, recent, watched, worked or starred", "columns? strings: field names, in order",
			`filters? objects: each {"field": "amount", "op": ">", "value": 100000}`, "sort? strings: field names, a leading - downwards",
			"layout? string: table or board", "board_field? string: a board's columns: a stage or picklist field",
			"group_field? string: the field its rows are grouped by; a lookup to the object itself puts each record under its parent", sharedWith)})
	on.Tool("PUT /api/views/{id}/columns", kit.Tool{Name: "choose_columns", Title: "Choose a view's columns for yourself",
		Description: "Sets the columns the person sees in a saved view, for them alone. An empty list goes back to the view's own.", Input: Args("id integer: the view's id", "columns strings: field names, in order")})
	on.Tool("DELETE /api/views/{id}", kit.Tool{Name: "delete_view", Title: "Delete a list view",
		Description: "Removes a saved view: one of the person's own, or for an Admin one everyone sees. All, Mine and Recently viewed stay.", Input: Args("id integer: the view's id")})

}
