package bundle

import (
	"archive/zip"
	"cmp"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
)

// Export is Salesforce's own Data Export, read as a bundle: a zip of CSV files, one an object
// (Account.csv), each header a field's API name, custom ones ending __c, each column's type
// judged from its values. An id's first three characters say which object it is of, so a
// column of ids is a lookup to that object. Attachments and files ride in folders of their
// own, each body named by its record's id. For an export without the API.
type Export struct {
	s        *Spreadsheet
	files    map[string]*zip.File
	lookups  map[string]map[string]string // an object's lookup fields, and the object each points at ("*": its ids say)
	prefixes map[string]string            // the three characters an object's ids start with, and the object
}

// exportAny are the columns whose ids may be of any object: each id says which.
var exportAny = map[string]bool{"WhatId": true, "WhoId": true, "ParentId": true, "RelatedToId": true, "LinkedEntityId": true}

var sfID = regexp.MustCompile(`^[a-zA-Z0-9]{15}([a-zA-Z0-9]{3})?$`)

// exportOwners are the columns that name a user, read as who owns, made or changed a record.
var exportOwners = map[string]bool{"OwnerId": true, "CreatedById": true, "LastModifiedById": true}

// exportActivities are the objects whose records are items on timelines here, or files, or a
// task, which keeps whether it was done and whose it is.
var exportActivities = map[string]string{"Task": "task", "Event": "activity", "EmailMessage": "activity", "CaseComment": "activity", "Note": "activity",
	"Attachment": "file", "ContentVersion": "file"}

// SalesforceExport reads a Data Export zip. It is refused when the zip is a bundle, or has no CSV.
func SalesforceExport(r io.ReaderAt, size int64) (*Export, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, refuse("That isn't a zip.")
	}
	x := &Export{s: &Spreadsheet{m: Manifest{Version: Version, Source: "salesforce:export", Name: "Salesforce (Data Export)"}, sheets: map[string]*sheet{}},
		files: map[string]*zip.File{}, lookups: map[string]map[string]string{}}
	var csvs []*zip.File
	for _, f := range z.File {
		name := f.Name
		switch {
		case name == "manifest.json":
			return nil, refuse("It is a bundle.")
		case !strings.HasPrefix(name, "/") && !strings.Contains(name, "..") && !strings.Contains(name, "\\") && f.Mode().IsRegular() && f.UncompressedSize64 <= MostEntry:
			if !strings.Contains(name, "/") && strings.HasSuffix(strings.ToLower(name), ".csv") && objectFile.MatchString(strings.TrimSuffix(name, path.Ext(name))) {
				csvs = append(csvs, f)
			} else if strings.Contains(name, "/") {
				x.files[name] = f
			}
		}
	}
	if len(csvs) == 0 {
		return nil, refuse("It has no CSV files.")
	}
	prefixes := map[string]string{}
	x.prefixes = prefixes
	var users *zip.File
	for _, f := range csvs {
		name := strings.TrimSuffix(f.Name, path.Ext(f.Name))
		open := func(each func(int64, []string) error) error {
			rc, err := f.Open()
			if err != nil {
				return refuse("%s can't be opened: %s.", f.Name, tidy(err))
			}
			defer rc.Close()
			return readCSV(io.LimitReader(rc, int64(f.UncompressedSize64)+1), each)
		}
		if name == "User" {
			users = f
			continue
		}
		// Organization.csv is the org the export is of: it names the source, and is no records.
		if name == "Organization" {
			cols := map[string]int{}
			if err := open(func(_ int64, cells []string) error {
				if len(cols) == 0 {
					for i, h := range headers(cells) {
						cols[h] = i
					}
				} else if i, ok := cols["Id"]; ok && i < len(cells) && sfID.MatchString(strings.TrimSpace(cells[i])) && x.s.m.Source == "salesforce:export" {
					x.s.m.Source = "salesforce:" + strings.TrimSpace(cells[i])
				}
				return nil
			}); err != nil {
				return nil, err
			}
			continue
		}
		if err := x.s.add(name, open); err != nil {
			return nil, err
		}
		// The first id says which three characters this object's ids start with.
		sh := x.s.sheets[name]
		if sh == nil || sh.id < 0 {
			continue
		}
		stop := errors.New("first")
		rows := 0
		sh.rows(func(_ int64, cells []string) error {
			if rows++; rows == 2 && sh.id < len(cells) && sfID.MatchString(cells[sh.id]) {
				prefixes[cells[sh.id][:3]] = name
			}
			if rows >= 2 {
				return stop
			}
			return nil
		})
	}
	if users != nil {
		if err := x.users(users); err != nil {
			return nil, err
		}
	}
	m := &x.s.m
	for i := range m.Objects {
		o := &m.Objects[i]
		o.Custom, o.Becomes = strings.HasSuffix(o.Name, "__c"), exportActivities[o.Name]
		x.lookups[o.Name] = map[string]string{}
		for j := range o.Fields {
			f := &o.Fields[j]
			f.Custom = strings.HasSuffix(f.Name, "__c")
			if f.Name == "Id" || exportOwners[f.Name] || !strings.HasSuffix(f.Name, "Id") && !strings.HasSuffix(f.Name, "__c") {
				continue
			}
			if exportAny[f.Name] {
				f.Type, f.Lookup = "lookup", "*"
				x.lookups[o.Name][f.Name] = "*"
			} else if to := x.pointsAt(o.Name, f.Name, prefixes); to != "" {
				f.Type, f.Lookup = "lookup", to
				x.lookups[o.Name][f.Name] = to
			}
		}
		if o.Name == "Opportunity" {
			x.stages(o)
		}
	}
	return x, nil
}

// pointsAt is the object a column of ids points at, from the first id in it.
func (x *Export) pointsAt(object, field string, prefixes map[string]string) string {
	sh := x.s.sheets[object]
	col := -1
	for i, h := range sh.headers {
		if h == field {
			col = i
		}
	}
	to, rows, stop := "", 0, errors.New("found")
	sh.rows(func(_ int64, cells []string) error {
		if rows++; rows == 1 || col >= len(cells) {
			return nil
		}
		v := strings.TrimSpace(cells[col])
		if v == "" {
			return nil
		}
		if sfID.MatchString(v) {
			to = prefixes[v[:3]]
		}
		if v[:3] == "005" {
			to = "User"
		}
		return stop
	})
	if to == "User" {
		return ""
	}
	return to
}

// users reads User.csv into the manifest's people.
func (x *Export) users(f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return refuse("User.csv can't be opened: %s.", tidy(err))
	}
	defer rc.Close()
	var cols map[string]int
	return readCSV(io.LimitReader(rc, int64(f.UncompressedSize64)+1), func(_ int64, cells []string) error {
		if cols == nil {
			cols = map[string]int{}
			for i, h := range headers(cells) {
				cols[h] = i
			}
			return nil
		}
		at := func(h string) string {
			if i, ok := cols[h]; ok && i < len(cells) {
				return strings.TrimSpace(cells[i])
			}
			return ""
		}
		name := at("Name")
		if name == "" {
			name = strings.TrimSpace(at("FirstName") + " " + at("LastName"))
		}
		if at("Id") != "" {
			x.s.m.Users = append(x.s.m.Users, User{ID: at("Id"), Name: name, Email: at("Email")})
		}
		return nil
	})
}

// stages makes StageName a stage, and the pipeline from what each stage's rows say of it.
func (x *Export) stages(o *Object) {
	sh := x.s.sheets[o.Name]
	col := map[string]int{}
	for i, h := range sh.headers {
		col[h] = i
	}
	stage, ok := col["StageName"]
	if !ok {
		return
	}
	p := Pipeline{Object: o.Name, Field: "StageName", Name: "Sales"}
	seen := map[string]bool{}
	first := true
	sh.rows(func(_ int64, cells []string) error {
		if first || stage >= len(cells) || strings.TrimSpace(cells[stage]) == "" {
			first = false
			return nil
		}
		name := strings.TrimSpace(cells[stage])
		if seen[name] {
			return nil
		}
		seen[name] = true
		is := func(h string) bool {
			i, ok := col[h]
			return ok && i < len(cells) && strings.EqualFold(cells[i], "true")
		}
		category := "open"
		if is("IsWon") {
			category = "won"
		} else if is("IsClosed") {
			category = "lost"
		}
		p.Stages = append(p.Stages, Stage{Name: name, Category: category})
		return nil
	})
	for i := range o.Fields {
		if o.Fields[i].Name == "StageName" {
			o.Fields[i].Type = "stage"
		}
	}
	x.s.m.Pipelines = append(x.s.m.Pipelines, p)
}

func (x *Export) About() *Manifest { return &x.s.m }

// Lines hands each row on as a record: its owner and who made it, its times, its lookups as
// references, a converted lead as the contact it became, and a file's body by its id.
func (x *Export) Lines(object string, from int64, each func(n int64, l Line, err error) error) error {
	return x.s.Lines(object, from, func(n int64, l Line, err error) error {
		if err != nil {
			return each(n, l, err)
		}
		take := func(name string) string {
			v, _ := l.Fields[name].(string)
			delete(l.Fields, name)
			return v
		}
		l.Owner, l.CreatedBy = take("OwnerId"), take("CreatedById")
		delete(l.Fields, "LastModifiedById")
		l.CreatedAt, _ = l.Fields["CreatedDate"].(string)
		l.UpdatedAt, _ = l.Fields["LastModifiedDate"].(string)
		for field, to := range x.lookups[object] {
			if v, ok := l.Fields[field].(string); ok {
				if l.Refs == nil {
					l.Refs = map[string]string{}
				}
				if to == "*" && len(v) >= 3 && x.prefixes[v[:3]] != "" {
					v = x.prefixes[v[:3]] + ":" + v
				}
				l.Refs[field] = v
				delete(l.Fields, field)
			}
		}
		if contact := cmp.Or(l.Refs["ConvertedContactId"], textField(l, "ConvertedContactId")); object == "Lead" && strings.EqualFold(textField(l, "IsConverted"), "true") && contact != "" {
			l.SameAs = "Contact:" + contact
		}
		for _, dir := range []string{object + "s/", object + "/"} {
			if x.files[dir+l.ID] != nil {
				l.File = dir + l.ID
			}
		}
		return each(n, l, nil)
	})
}

func textField(l Line, name string) string {
	v, _ := l.Fields[name].(string)
	return v
}

// File opens a body the export carries, by its path in the zip.
func (x *Export) File(name string) (io.ReadCloser, int64, error) {
	f := x.files[name]
	if f == nil {
		return nil, 0, errors.New("the export has no " + name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, 0, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(rc, int64(f.UncompressedSize64)), rc}, int64(f.UncompressedSize64), nil
}
