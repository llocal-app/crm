// Package bundle is the move's file: a zip of manifest.json, objects/<name>.ndjson and
// files/, as docs/IMPORT.md describes it. It reads one, treating every byte as hostile, writes
// one, and reads spreadsheets (CSV, and XLSX with the standard library) into the same shape,
// so every way in is one road.
package bundle

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Version is the bundle's format. A bundle of a later version is refused with a sentence.
// Version 2 added setup/, version 3 a record's history on its own line.
const Version = 3

// Manifest says what a bundle holds: where it came from, its people, its objects with their
// fields, its pipelines, how many records of each, and its automations as words.
type Manifest struct {
	Version     int          `json:"version"`
	Source      string       `json:"source"`         // "salesforce:00D5g0000012345": what its keys start with
	Name        string       `json:"name,omitempty"` // what people call it
	At          string       `json:"exported_at,omitempty"`
	Currency    string       `json:"currency,omitempty"`
	Users       []User       `json:"users"`
	Objects     []Object     `json:"objects"`
	Pipelines   []Pipeline   `json:"pipelines,omitempty"`
	Automations []Automation `json:"automations,omitempty"`
	// Setup are the parts of setup/ the bundle carries, a table each, with how many rows; and
	// KeptBack is how many notes and records whoever took it out may not read, which are not in it.
	KeptBack int64 `json:"kept_back,omitempty"`
	// ConnectAgain what no bundle carries, being secret, to connect again after a move.
	Setup        []SetupPart `json:"setup,omitempty"`
	ConnectAgain []string    `json:"connect_again,omitempty"`
}

// SetupPart is one table of how a CRM is set up, as setup/<table>.ndjson carries it.
type SetupPart struct {
	Table string `json:"table"`
	Count int64  `json:"count"`
}

// User is a person, or a team, of the system the data came from.
type User struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Email string   `json:"email,omitempty"`
	Team  bool     `json:"is_team,omitempty"`
	Teams []string `json:"teams,omitempty"` // the ids of the teams there a person is in
	// System: the system's own user, an automation's or an integration's, never a person to
	// match or hand records to. What it made waits under its name.
	System bool `json:"is_system,omitempty"`
	Left   bool `json:"has_left,omitempty"` // no longer lets themselves in there
}

type Object struct {
	Name    string  `json:"name"` // as the source calls it: "Account", "ticket"
	Label   string  `json:"label,omitempty"`
	Plural  string  `json:"plural_label,omitempty"`
	Count   int64   `json:"count"`
	Becomes string  `json:"becomes,omitempty"` // what it is here, if the source knows: "contact", "activity", "file"
	Custom  bool    `json:"is_custom,omitempty"`
	Fields  []Field `json:"fields"`
	// Formulas are the company's own fields that are worked out: no line holds one.
	Formulas []Formula `json:"formulas,omitempty"`
	// NotRead says why a pull could not read an object it moves, the key lacking its scope.
	NotRead string `json:"not_read,omitempty"`
}

type Field struct {
	Name     string            `json:"name"`
	Label    string            `json:"label,omitempty"`
	Type     string            `json:"type"`             // text, long_text, rich_text, number, currency, percent, date, datetime, checkbox, picklist, multi_picklist, email, phone, url, lookup, stage, multi_lookup, duration, decimal
	Lookup   string            `json:"lookup,omitempty"` // the object a lookup points at, or "*": its value names it, "Account:001"
	Values   []string          `json:"values,omitempty"`
	Under    map[string]string `json:"under,omitempty"`
	Kind     string            `json:"kind,omitempty"` // what an app calls it, where one type has several kinds: rating, radio
	Help     string            `json:"help,omitempty"`
	Looks    map[string]Look   `json:"looks,omitempty"`
	Required bool              `json:"is_required,omitempty"`
	Custom   bool              `json:"is_custom,omitempty"`
	// ID: a sheet's column that holds each row's own id there. It is kept as the row's id
	// whether or not it fills a field.
	ID bool `json:"is_id,omitempty"`
	// Unsure: a sheet's days that may be day first or month first, by every value it has.
	Unsure bool `json:"is_unsure,omitempty"`
	// Empty: a sheet's column with nothing in it.
	Empty bool `json:"is_empty,omitempty"`
}

// Look is what a choice shows beside its value.
type Look struct {
	Label   string `json:"label,omitempty"`
	Color   string `json:"color,omitempty"`
	Meaning string `json:"meaning,omitempty"`
	Default bool   `json:"is_default,omitempty"`
}

type Formula struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Help    string `json:"help,omitempty"`
	Gives   string `json:"gives"`
	Formula string `json:"formula"`
}

type Pipeline struct {
	Object string  `json:"object"`
	Field  string  `json:"field"`
	Name   string  `json:"name"`
	Stages []Stage `json:"stages"`
}

type Stage struct {
	Name        string `json:"name"`
	Category    string `json:"category"` // open, won or lost
	Probability *int64 `json:"probability,omitempty"`
}

type Automation struct {
	ID     string `json:"id,omitempty"` // its id there, where a rebuild named it
	Name   string `json:"name"`
	Kind   string `json:"kind"`             // flow, rule, approval, report, dashboard, template, ...
	Object string `json:"object,omitempty"` // what it acts on
	Does   string `json:"does"`             // what it does, in words
	Active bool   `json:"is_active,omitempty"`
	Draft  *Draft `json:"draft,omitempty"` // what can be drafted here from it, switched off
	Note   string `json:"note,omitempty"`  // what a rebuild here does otherwise, or why it can't be one
}

// Draft is what a list view, a report or a flow there was, as far as it can be made here:
// its object, columns, grouping and conditions, each field by its name there.
type Draft struct {
	Kind    string           `json:"kind"` // view, report or flow
	Object  string           `json:"object"`
	Columns []string         `json:"columns,omitempty"`
	Group   string           `json:"group,omitempty"`
	Filters []DraftFilter    `json:"filters,omitempty"`
	Trigger string           `json:"trigger,omitempty"` // a flow's: made, changed or made_or_changed
	Body    string           `json:"body,omitempty"`    // a saved reply's words
	Minutes map[string]int64 `json:"minutes,omitempty"` // a response-time policy's first reply, in minutes, by priority
}

type DraftFilter struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"` // =, !=, <, <=, >, >=, contains, starts, includes
	Values []string `json:"values,omitempty"`
}

// Words are a draft's conditions as a person reads them.
func (d *Draft) Words() string {
	var out []string
	for _, f := range d.Filters {
		out = append(out, strings.TrimSpace(f.Field+" "+f.Op+" "+strings.Join(f.Values, " or ")))
	}
	return strings.Join(out, ", and ")
}

// Line is one record: its id there, its fields by their names there, and the ids it points
// at. Times are UTC, 2026-12-05T15:04:05Z; money is in the currency's whole units (12500.5).
type Line struct {
	ID        string            `json:"id"`
	Fields    map[string]any    `json:"fields"`
	Refs      map[string]string `json:"refs,omitempty"`       // a lookup field's name to the id it points at
	Owner     string            `json:"owner,omitempty"`      // a user's id
	Unowned   bool              `json:"unowned,omitempty"`    // nobody has it there, rather than nothing said of who does
	CreatedBy string            `json:"created_by,omitempty"` // a user's id
	CreatedAt string            `json:"created_at,omitempty"`
	UpdatedAt string            `json:"updated_at,omitempty"`
	SameAs    string            `json:"same_as,omitempty"`   // "Contact:003..": the record this one became there (a converted lead)
	Also      []string          `json:"also,omitempty"`      // the other names it is pointed at by there: a key beside an id
	Followers []string          `json:"followers,omitempty"` // users' ids
	History   []Turn            `json:"history,omitempty"`   // what it went through, oldest first
	File      string            `json:"file,omitempty"`      // a file's line: its path in the bundle, under files/
	Address   string            `json:"address,omitempty"`   // a file's line: where it is fetched from, when the bundle has no copy
}

// Turn is one change a record went through: a field by its name there, and what it held before and after, each written
// as the field's own value or ref is.
type Turn struct {
	At      string `json:"at"`
	By      string `json:"by,omitempty"` // a user's id
	Field   string `json:"field,omitempty"`
	Event   string `json:"event,omitempty"` // what happened to the whole record, where it is no field's change
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Through string `json:"through,omitempty"` // what it was done through, where not by hand
}

// The limits a bundle is held to. A legitimate export is far inside every one.
const (
	MostEntries    = 500_000
	MostManifest   = 8 << 20
	MostLine       = 4 << 20
	MostEntry      = 4 << 30
	MostTotal      = 16 << 30
	mostRatio      = 200 // uncompressed to compressed, for an entry over 16 MB
	ratioFrom      = 16 << 20
	MostObjects    = 500
	MostFields     = 2000
	objectFileName = `^[A-Za-z0-9][A-Za-z0-9_. -]{0,79}$`
)

var objectFile = regexp.MustCompile(objectFileName)

// IsObjectName says a file's name can be an object's.
func IsObjectName(name string) bool { return objectFile.MatchString(name) }

// Refusal is what is wrong with a whole bundle, in a sentence for the person who sent it.
type Refusal struct{ Text string }

func (r *Refusal) Error() string { return r.Text }

func refuse(format string, args ...any) error { return &Refusal{fmt.Sprintf(format, args...)} }

// NoManifest refuses a zip that says nothing of what it holds: it is no bundle.
var NoManifest = &Refusal{"The bundle has no manifest.json, which says what it holds."}

// Bundle is a bundle opened for reading.
type Bundle struct {
	Manifest Manifest
	objects  map[string]*zip.File
	files    map[string]*zip.File
	setup    map[string]*zip.File
}

// Read checks a bundle and reads its manifest. Every entry's name, kind and size is checked
// before anything is read: a path that climbs out, a link, a device, a name twice, an entry
// that swells past what it says or past what any export would be, are each refused.
func Read(r io.ReaderAt, size int64) (*Bundle, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, refuse("That isn't a bundle: it isn't a zip. Send the .zip as it was exported.")
	}
	if len(z.File) > MostEntries {
		return nil, refuse("The bundle has %d entries; the most it may have is %d.", len(z.File), MostEntries)
	}
	b := &Bundle{objects: map[string]*zip.File{}, files: map[string]*zip.File{}, setup: map[string]*zip.File{}}
	var manifest *zip.File
	var total uint64
	seen := map[string]bool{}
	for _, f := range z.File {
		name := f.Name
		mode := f.Mode()
		switch {
		case !utf8.ValidString(name) || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != strings.TrimSuffix(name, "/") ||
			name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, "/../"):
			return nil, refuse("The bundle has an entry named %q, which points outside it. Nothing was read.", name)
		case mode.Type()&^fs.ModeDir != 0:
			return nil, refuse("The bundle has %q, which is a link or a device, not a file. Nothing was read.", name)
		case seen[strings.ToLower(name)]:
			return nil, refuse("The bundle has %q twice. Nothing was read.", name)
		case f.UncompressedSize64 > MostEntry:
			return nil, refuse("%s says it is larger than any export would be. Nothing was read.", name)
		case f.UncompressedSize64 > ratioFrom && f.UncompressedSize64 > f.CompressedSize64*mostRatio:
			return nil, refuse("%s swells to %d times its size, which no export does. Nothing was read.", name, f.UncompressedSize64/max(f.CompressedSize64, 1))
		}
		seen[strings.ToLower(name)] = true
		total += f.UncompressedSize64
		if total > MostTotal {
			return nil, refuse("The bundle unpacks to more than 16 GB. Split it, or leave the files out.")
		}
		switch {
		case strings.HasSuffix(name, "/"):
		case name == "manifest.json":
			manifest = f
		case strings.HasPrefix(name, "objects/") && strings.HasSuffix(name, ".ndjson"):
			object := strings.TrimSuffix(strings.TrimPrefix(name, "objects/"), ".ndjson")
			if !objectFile.MatchString(object) {
				return nil, refuse("objects/%s.ndjson has a name no object can have: letters, digits, _ . - and spaces, up to 80.", object)
			}
			b.objects[object] = f
		case strings.HasPrefix(name, "files/"):
			b.files[name] = f
		case strings.HasPrefix(name, "setup/") && strings.HasSuffix(name, ".ndjson"):
			b.setup[strings.TrimSuffix(strings.TrimPrefix(name, "setup/"), ".ndjson")] = f
		}
	}
	if manifest == nil {
		return nil, NoManifest
	}
	raw, err := readAll(manifest, MostManifest)
	if err != nil {
		return nil, err
	}
	if err := strict(raw, &b.Manifest); err != nil {
		return nil, refuse("manifest.json can't be read: %s.", tidy(err))
	}
	return b, b.check()
}

// check holds the manifest to what the bundle can be: its version, names, types and the
// objects it says it has. Counts are not trusted; the check compares them with what came.
func (b *Bundle) check() error {
	m := &b.Manifest
	switch {
	case m.Version == 0:
		return refuse("manifest.json says no version. Version %d is the one read here.", Version)
	case m.Version > Version:
		return refuse("The bundle is version %d, and version %d is the newest read here. Update, or export again as version %d.", m.Version, Version, Version)
	case strings.TrimSpace(m.Source) == "" || len(m.Source) > 200 || strings.ContainsAny(m.Source, "\x00\n"):
		return refuse("manifest.json needs a source, like salesforce:00D5g0000012345: it is how a second run finds the first's records.")
	case len(m.Objects) > MostObjects:
		return refuse("manifest.json names %d objects; the most is %d.", len(m.Objects), MostObjects)
	}
	names := map[string]bool{}
	for _, o := range m.Objects {
		switch {
		case !objectFile.MatchString(o.Name):
			return refuse("manifest.json names an object %q, which no object can be called: letters, digits, _ . - and spaces, up to 80.", o.Name)
		case names[o.Name]:
			return refuse("manifest.json names %s twice.", o.Name)
		case len(o.Fields) > MostFields:
			return refuse("%s has %d fields; the most is %d.", o.Name, len(o.Fields), MostFields)
		case o.Count < 0:
			return refuse("manifest.json says %s has %d records.", o.Name, o.Count)
		}
		names[o.Name] = true
		fields := map[string]bool{}
		for _, f := range o.Fields {
			switch {
			case f.Name == "" || len(f.Name) > 200:
				return refuse("%s has a field with no name, or one over 200 characters.", o.Name)
			case fields[f.Name]:
				return refuse("%s names the field %s twice.", o.Name, f.Name)
			case !Types[f.Type]:
				return refuse("%s.%s is of the type %q; docs/IMPORT.md lists the types a bundle may use.", o.Name, f.Name, f.Type)
			}
			fields[f.Name] = true
		}
	}
	for name := range b.objects {
		if !names[name] {
			return refuse("objects/%s.ndjson is in the bundle, and manifest.json doesn't say what it is.", name)
		}
	}
	for table := range b.setup {
		if !slices.ContainsFunc(m.Setup, func(p SetupPart) bool { return p.Table == table }) {
			return refuse("setup/%s.ndjson is in the bundle, and manifest.json doesn't say it is.", table)
		}
	}
	return nil
}

// Types are the types a bundle's field may have.
var Types = map[string]bool{"text": true, "long_text": true, "rich_text": true, "number": true, "currency": true, "percent": true, "date": true, "datetime": true,
	"checkbox": true, "picklist": true, "multi_picklist": true, "email": true, "phone": true, "url": true, "lookup": true, "stage": true,
	"multi_lookup": true, "duration": true, "decimal": true}

// Has says the bundle has a file of records for the object.
func (b *Bundle) Has(object string) bool { return b.objects[object] != nil }

// Lines reads an object's records from line from on (the first is 1), handing each to each
// with its number, or what is wrong with it: a line that is no record is that line's
// problem, never the file's. each stops it by answering an error.
func (b *Bundle) Lines(object string, from int64, each func(n int64, l Line, err error) error) error {
	f := b.objects[object]
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return refuse("objects/%s.ndjson can't be opened: %s.", object, tidy(err))
	}
	defer rc.Close()
	in := bufio.NewReaderSize(io.LimitReader(rc, int64(f.UncompressedSize64)+1), 64<<10)
	return lines(in, from, func(n int64, raw []byte, err error) error {
		if err != nil {
			return each(n, Line{}, err)
		}
		var l Line
		if err := strict(raw, &l); err != nil {
			return each(n, l, fmt.Errorf("line %d isn't a record: %s", n, tidy(err)))
		}
		switch {
		case strings.TrimSpace(l.ID) == "":
			return each(n, l, fmt.Errorf("line %d has no id", n))
		case len(l.ID) > 255:
			return each(n, l, fmt.Errorf("line %d has an id over 255 characters", n))
		}
		return each(n, l, nil)
	})
}

// lines splits a stream into lines of MostLine at most, numbered as they stand in the file,
// skipping blank ones. A longer line is that line's problem: the rest of it is passed over.
func lines(in *bufio.Reader, from int64, each func(n int64, raw []byte, err error) error) error {
	var buf []byte
	long := false
	for n := int64(1); ; n++ {
		chunk, err := in.ReadSlice('\n')
		for {
			if !long && len(buf)+len(chunk) > MostLine {
				long, buf = true, buf[:0]
			} else if !long {
				buf = append(buf, chunk...)
			}
			if err != bufio.ErrBufferFull {
				break
			}
			chunk, err = in.ReadSlice('\n')
		}
		if err != nil && err != io.EOF {
			return refuse("A file in the bundle can't be read to its end: %s.", tidy(err))
		}
		var problem error
		if long {
			problem = fmt.Errorf("line %d is over 4 MB", n)
		}
		if line := bytes.TrimSpace(buf); n >= from && (long || len(line) > 0) {
			if err := each(n, line, problem); err != nil {
				return err
			}
		}
		buf, long = buf[:0], false
		if err == io.EOF {
			return nil
		}
	}
}

// SetupRows reads setup/<table>.ndjson from row from on (the first is 1), each a JSON object
// of the table's columns. A row that can't be read stops it: setup is the CRM's own writing.
func (b *Bundle) SetupRows(table string, from int64, each func(n int64, row map[string]any) error) error {
	f := b.setup[table]
	if f == nil {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return refuse("setup/%s.ndjson can't be opened: %s.", table, tidy(err))
	}
	defer rc.Close()
	return lines(bufio.NewReaderSize(io.LimitReader(rc, int64(f.UncompressedSize64)+1), 64<<10), from, func(n int64, raw []byte, err error) error {
		if err != nil {
			return refuse("setup/%s.ndjson line %d: %s.", table, n, tidy(err))
		}
		row := map[string]any{}
		if err := strict(raw, &row); err != nil {
			return refuse("setup/%s.ndjson line %d isn't a row: %s.", table, n, tidy(err))
		}
		return each(n, row)
	})
}

// File opens a file the bundle carries, by its path under files/.
func (b *Bundle) File(name string) (io.ReadCloser, int64, error) {
	f := b.files[name]
	if f == nil {
		return nil, 0, errors.New("the bundle has no " + name)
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

// Unpacked is what the bundle's records take unpacked: what staging them will take, about.
func (b *Bundle) Unpacked() int64 {
	var n uint64
	for _, f := range b.objects {
		n += f.UncompressedSize64
	}
	return int64(n)
}

// Files is what the files it carries take unpacked.
func (b *Bundle) Files() int64 {
	var n uint64
	for _, f := range b.files {
		n += f.UncompressedSize64
	}
	return int64(n)
}

func readAll(f *zip.File, most int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(most) {
		return nil, refuse("%s is larger than %d MB.", f.Name, most>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, refuse("%s can't be opened: %s.", f.Name, tidy(err))
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, most+1))
	if err != nil {
		return nil, refuse("%s can't be read: %s.", f.Name, tidy(err))
	}
	if int64(len(raw)) > most {
		return nil, refuse("%s is larger than %d MB.", f.Name, most>>20)
	}
	return raw, nil
}

// strict decodes one JSON value, keeping every digit of a number, and refuses anything after it.
func strict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("something follows the record on the same line")
	}
	return nil
}

// tidy is an error as a person reads it, without Go's prefixes.
func tidy(err error) string {
	s := err.Error()
	for _, p := range []string{"json: ", "zip: ", "flate: ", "xml: "} {
		s = strings.TrimPrefix(s, p)
	}
	return s
}
