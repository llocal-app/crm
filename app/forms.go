package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// Web forms: a form picks an object and its fields, and is served on an open page, /forms/,
// that llocal.json names as public. A submission makes a record or matches one, the same to
// whoever sent it.

type formField struct {
	Field    string `json:"field"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

type webForm struct {
	ID       int64       `json:"id"`
	Name     string      `json:"name"`
	Slug     string      `json:"slug"`
	Object   string      `json:"object"`
	Fields   []formField `json:"fields"`
	Consent  string      `json:"consent_text"`
	Thanks   string      `json:"thanks_text"`
	Campaign *int64      `json:"campaign_id"`
	Owner    *int64      `json:"owner_id"`      // who gets what it makes, or
	Team     *int64      `json:"owner_team_id"` // a team, in turn
	Active   *bool       `json:"is_active"`
	Link     string      `json:"link"`
	Snippet  string      `json:"snippet"`
}

// formFields are the kinds of field a form can ask for.
var formFields = []string{"text", "long_text", "email", "phone", "url", "number", "currency", "percent", "date", "checkbox", "picklist", "multi_picklist"}

// loadForms reads forms, all of them or those a condition picks, with their fields by name.
func (a *api) loadForms(ctx context.Context, where string, args ...any) ([]webForm, error) {
	c := a.e.Catalog()
	rows, err := a.DB.QueryContext(ctx, `SELECT f.id, f.name, f.slug, o.name, f.fields, f.consent_text, f.thanks_text, f.campaign_id, f.owner_id, f.owner_team_id, f.is_active
		FROM form f JOIN _object o ON o.id = f.object_id WHERE `+where+` ORDER BY f.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forms := []webForm{}
	for rows.Next() {
		var f webForm
		var fields string
		var on bool
		if err := rows.Scan(&f.ID, &f.Name, &f.Slug, &f.Object, &fields, &f.Consent, &f.Thanks, &f.Campaign, &f.Owner, &f.Team, &on); err != nil {
			return nil, err
		}
		var kept []struct {
			Field    int64  `json:"field"`
			Label    string `json:"label"`
			Required bool   `json:"required"`
		}
		if err := json.Unmarshal([]byte(fields), &kept); err != nil {
			return nil, err
		}
		o, err := c.Object(f.Object)
		if err != nil {
			continue
		}
		f.Fields, f.Active = []formField{}, &on
		for _, k := range kept {
			for _, x := range o.Fields {
				if x.ID == k.Field {
					f.Fields = append(f.Fields, formField{x.Name, cmpString(k.Label, base.SentenceCase(x.Label)), k.Required})
				}
			}
		}
		f.Link = strings.TrimSuffix(os.Getenv("LLOCAL_URL"), "/") + "/forms/" + f.Slug
		f.Snippet = fmt.Sprintf(`<iframe src="%s" title="%s" style="width:100%%;height:640px;border:0"></iframe>`, f.Link, template.HTMLEscapeString(f.Name))
		forms = append(forms, f)
	}
	return forms, rows.Err()
}

// formOwner is who gets the next record a form makes: its person, or the member of its team
// whose turn it is (the one after who had the last, counting those here and not away), who is
// then the one who had the last. Nobody when it names neither.
func (a *api) formOwner(ctx context.Context, tx *sql.Tx, f webForm) (int64, error) {
	if f.Team == nil {
		return deref64(f.Owner), nil
	}
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(turn_id, 0) FROM form WHERE id = ?`, f.ID).Scan(&last); err != nil {
		return 0, err
	}
	var next int64
	err := tx.QueryRowContext(ctx, `SELECT u.id FROM _user_group g JOIN _user u ON u.id = g.user_id LEFT JOIN user_setting s ON s.user_id = u.id
		WHERE g.group_id = ? AND u.gone_at IS NULL AND coalesce(s.is_away, 0) = 0 ORDER BY u.id <= ?, u.id LIMIT 1`, *f.Team, last).Scan(&next)
	if err == sql.ErrNoRows {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE form SET turn_id = ? WHERE id = ?`, next, f.ID)
	return next, err
}

func deref64(n *int64) int64 {
	if n == nil {
		return 0
	}
	return *n
}

func (a *api) forms(v *base.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	return a.loadForms(r.Context(), "1")
}

var slugForm = regexp.MustCompile(`[^a-z0-9]+`)

// saveForm makes a form, or with an id changes it: its object, the fields it asks for in
// order, its consent line, its thanks, the campaign whoever sends it joins, and whether it is on.
func (a *api) saveForm(v *base.Viewer, r *http.Request) (any, error) {
	var in webForm
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	o, err := a.e.Catalog().Object(in.Object)
	if err != nil {
		return nil, err
	}
	if o.Kind != "record" {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: o.Plural + " are not made by a form: a form makes a lead, a case, or another record of its own."}
	}
	if strings.TrimSpace(in.Name) == "" || len(in.Fields) == 0 {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "A form has a name and asks for at least one field."}
	}
	type kept struct {
		Field    int64  `json:"field"`
		Label    string `json:"label,omitempty"`
		Required bool   `json:"required"`
	}
	var fields []kept
	for _, ff := range in.Fields {
		f := o.Field(ff.Field)
		if f == nil || f.Column == "" || f.ReadOnly || !slices.Contains(formFields, f.Type) || f.Name == "owner_id" {
			return nil, &base.Error{Status: http.StatusBadRequest, Text: fmt.Sprintf("A form can't ask for %s: it asks for fields people type or pick.", ff.Field)}
		}
		fields = append(fields, kept{f.ID, ff.Label, ff.Required || f.Required})
	}
	for _, f := range o.Fields {
		if f.Required && f.Default == "" && f.Type != "checkbox" && !slices.ContainsFunc(fields, func(k kept) bool { return k.Field == f.ID }) && f.Type != "stage" {
			return nil, &base.Error{Status: http.StatusBadRequest, Text: fmt.Sprintf("%s need %s, so the form asks for it.", o.Plural, f.Label)}
		}
	}
	if in.Campaign != nil {
		if _, err := a.e.Get(r.Context(), v, "campaign", *in.Campaign, []string{"id"}); err != nil {
			return nil, err
		}
	}
	switch {
	case in.Owner != nil && in.Team != nil:
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "What a form makes goes to a person or to a team in turn, not both."}
	case in.Team != nil:
		if err := a.DB.QueryRowContext(r.Context(), `SELECT id FROM _group WHERE id = ?`, *in.Team).Scan(new(int64)); err == sql.ErrNoRows {
			return nil, &base.Error{Status: http.StatusBadRequest, Text: "There's no such team to hand its records to."}
		} else if err != nil {
			return nil, err
		}
	case in.Owner == nil:
		in.Owner = &v.ID
		fallthrough
	default:
		if err := a.DB.QueryRowContext(r.Context(), `SELECT id FROM _user WHERE id = ? AND gone_at IS NULL`, *in.Owner).Scan(new(int64)); err == sql.ErrNoRows {
			return nil, &base.Error{Status: http.StatusBadRequest, Text: "There's nobody here by that number to give its records to."}
		} else if err != nil {
			return nil, err
		}
	}
	// A form's address stands on other sites: one that is changed keeps it unless another is given.
	if in.Slug == "" && r.Method == http.MethodPatch {
		if err := a.DB.QueryRowContext(r.Context(), `SELECT slug FROM form WHERE id = ?`, app.ID(r)).Scan(&in.Slug); base.Ignore(err, sql.ErrNoRows) != nil {
			return nil, err
		}
	}
	slug := strings.Trim(slugForm.ReplaceAllString(strings.ToLower(cmpString(in.Slug, in.Name)), "-"), "-")
	raw, _ := json.Marshal(fields)
	query, args := `INSERT INTO form (name, slug, object_id, fields, consent_text, thanks_text, campaign_id, owner_id, owner_team_id, is_active, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?11) RETURNING id`,
		[]any{in.Name, slug, o.ID, string(raw), in.Consent, in.Thanks, in.Campaign, in.Owner, in.Team, in.Active == nil || *in.Active, a.e.Stamp()}
	if r.Method == http.MethodPatch {
		query, args = `UPDATE form SET name = ?1, slug = ?2, object_id = ?3, fields = ?4, consent_text = ?5, thanks_text = ?6, campaign_id = ?7, owner_id = ?8, owner_team_id = ?9, is_active = ?10,
			updated_at = ?11 WHERE id = ?12 RETURNING id`, append(args, app.ID(r))
	}
	var saved int64
	if err := a.DB.QueryRowContext(r.Context(), query, args...).Scan(&saved); err == sql.ErrNoRows {
		return nil, &base.Error{Status: http.StatusNotFound, Text: "There's no such form."}
	} else if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "Another form has the address " + slug + ": give this one another."}
	} else if err != nil {
		return nil, err
	}
	forms, err := a.loadForms(r.Context(), "f.id = ?", saved)
	if err != nil {
		return nil, err
	}
	return forms[0], nil
}

// removeForm switches a form off: its page is gone, and what was sent through it, the proof
// of what each sender agreed to, is kept.
func (a *api) removeForm(v *base.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	_, err := a.DB.ExecContext(r.Context(), `UPDATE form SET is_active = 0 WHERE id = ?`, app.ID(r))
	return nil, err
}

type shownField struct {
	Name, Label, Type, Input, Value string
	Required                        bool
	Values                          []string
}

// render answers a form's page: its fields, with what was sent and what was wrong with it, or
// its thanks.
func (a *api) render(w http.ResponseWriter, r *http.Request, f webForm, sentValues map[string]string, said []string, thanks bool, status int, receipt ...*engine.Receipt) {
	o, _ := a.e.Catalog().Object(f.Object)
	var fields []shownField
	for _, ff := range f.Fields {
		x := o.Field(ff.Field)
		s := shownField{Name: x.Name, Label: ff.Label, Type: x.Type, Required: ff.Required, Value: sentValues[x.Name],
			Input: map[string]string{"email": "email", "phone": "tel", "url": "url", "number": "number", "currency": "number", "percent": "number", "date": "date"}[x.Type]}
		s.Input = cmpString(s.Input, "text")
		for _, v := range x.Values {
			if v.Active {
				s.Values = append(s.Values, v.Value)
			}
		}
		fields = append(fields, s)
	}
	form := &formShown{Name: f.Name, Slug: f.Slug, Fields: fields, Said: said, Consent: f.Consent, Case: f.Object == "case"}
	if form.Case && !thanks {
		var err error
		if form.ByMail, err = a.e.AnswersByMail(r.Context()); err != nil {
			app.Failed(w, r, err, false)
			return
		}
	}
	if thanks {
		form.Thanks = cmpString(f.Thanks, "Thank you. We have it.")
	}
	if len(receipt) > 0 {
		form.Receipt = receipt[0]
	}
	a.draw(w, r, status, "form", shown{Title: f.Name, Form: form})
}

// formShown is a form's page: its fields with what was sent and what was wrong, or its thanks.
type formShown struct {
	Name, Slug, Consent, Thanks string
	Fields                      []shownField
	Said                        []string
	Case                        bool            // a case's form offers articles as its subject is typed, and takes a file
	ByMail                      bool            // a case's answer would come by mail too: a real mailbox is connected
	Receipt                     *engine.Receipt // a case just made: its number and its page
}

func (a *api) activeForm(r *http.Request) (webForm, bool, error) {
	forms, err := a.loadForms(r.Context(), "f.slug = ? AND f.is_active = 1", r.PathValue("slug"))
	if err != nil || len(forms) == 0 {
		return webForm{}, false, err
	}
	return forms[0], true, nil
}

func (a *api) formPage(w http.ResponseWriter, r *http.Request) {
	f, ok, err := a.activeForm(r)
	switch {
	case err != nil:
		app.Failed(w, r, err, false)
	case !ok:
		a.draw(w, r, http.StatusNotFound, "state", shown{Title: "Not here", State: &state{"gone", "This form isn't here", "It may have been switched off.", "Go to Help", "/help"}})
	default:
		a.render(w, r, f, nil, nil, false, http.StatusOK)
	}
}

// limiter counts what each address sent in the last hour, kept in memory by a hash of the
// address, which is never stored.
type limiter struct {
	sync.Mutex
	sent map[[32]byte][]time.Time
	most int
}

var submissions = &limiter{sent: map[[32]byte][]time.Time{}, most: 10}

func (l *limiter) allow(address string, now time.Time) bool {
	l.Lock()
	defer l.Unlock()
	key := sha256.Sum256([]byte(address))
	for k, times := range l.sent {
		if l.sent[k] = slices.DeleteFunc(times, func(t time.Time) bool { return now.Sub(t) > time.Hour }); len(l.sent[k]) == 0 {
			delete(l.sent, k)
		}
	}
	if len(l.sent[key]) >= l.most {
		return false
	}
	l.sent[key] = append(l.sent[key], now)
	return true
}

// discard undoes a record made only to see whether it could be.
var discard = errors.New("discarded")

// submit takes what a form sent. Only the form's own fields are read. A filled trap field is
// thanked and dropped. A record whose email is already an open one's is matched, not made;
// either way what is sent is checked as if made, and the sender is told the same.
func (a *api) submit(w http.ResponseWriter, r *http.Request) {
	f, ok, err := a.activeForm(r)
	if err != nil {
		app.Failed(w, r, err, false)
		return
	} else if !ok {
		a.draw(w, r, http.StatusNotFound, "state", shown{Title: "Not here", State: &state{"gone", "This form isn't here", "It may have been switched off.", "Go to Help", "/help"}})
		return
	}
	address := r.Header.Get("X-Real-IP")
	if address == "" {
		address, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	if !submissions.allow(address, time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: f.Name})
		return
	}
	// A case's form takes one file with it: what fits the largest file the CRM keeps, and the words.
	most := int64(64 << 10)
	if f.Object == "case" {
		most += base.FileMost + 1<<20
	}
	r.Body = http.MaxBytesReader(w, r.Body, most)
	if f.Object == "case" && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		err = r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		a.render(w, r, f, nil, []string{"That is more than the form takes: a file is 25 MB at most."}, false, http.StatusRequestEntityTooLarge)
		return
	}
	var files []engine.Attachment
	if r.MultipartForm != nil {
		for _, h := range r.MultipartForm.File["file"][:min(1, len(r.MultipartForm.File["file"]))] {
			if h.Size > 0 {
				files = append(files, engine.Attachment{Name: h.Filename, Size: h.Size, Open: func() (io.ReadCloser, error) { return h.Open() }})
			}
		}
	}
	if r.PostForm.Get("homepage") != "" {
		a.render(w, r, f, nil, nil, true, http.StatusOK)
		return
	}
	o, _ := a.e.Catalog().Object(f.Object)
	answers, values, said := map[string]string{}, map[string]any{}, []string{}
	for _, ff := range f.Fields {
		value := strings.TrimSpace(r.PostForm.Get(ff.Field))
		if x := o.Field(ff.Field); x.Type == "multi_picklist" {
			value = strings.Join(r.PostForm[ff.Field], ";")
		}
		if value == "" && ff.Required {
			said = append(said, ff.Label+" is needed.")
		}
		if value != "" {
			answers[ff.Field], values[ff.Field] = value, value
		}
	}
	if len(said) > 0 {
		a.render(w, r, f, answers, said, false, http.StatusBadRequest)
		return
	}
	var consent any
	if f.Consent != "" && r.PostForm.Get("consent") == "true" {
		consent = f.Consent
	}
	if src := o.Field("source"); src != nil && values["source"] == nil && slices.ContainsFunc(src.Values, func(v base.Value) bool { return v.Value == "Web" && v.Active }) {
		values["source"] = "Web"
	}
	ctx, form := r.Context(), &base.Viewer{Admin: true, Through: "form"}
	var matched, contact, opened int64
	if o.Field("email") != nil && values["email"] != nil {
		email := strings.ToLower(values["email"].(string))
		filters := []base.Filter{{Field: "email", Op: "=", Value: email}}
		if o.Field("converted_at") != nil {
			filters = append(filters, base.Filter{Field: "converted_at", Op: "blank"})
		}
		found, err := a.e.List(ctx, form, base.Query{Object: o.Name, Fields: []string{"id"}, Filters: filters, Sort: []string{"id"}, Limit: 1})
		if err != nil {
			app.Failed(w, r, err, false)
			return
		}
		if len(found.Records) == 1 {
			matched = found.Records[0]["id"].(int64)
		}
		if o.Field("contact_id") != nil {
			known, err := a.e.List(ctx, form, base.Query{Object: "contact", Fields: []string{"id"}, Filters: filters[:1], Sort: []string{"id"}, Limit: 1})
			if err != nil {
				app.Failed(w, r, err, false)
				return
			}
			if len(known.Records) == 1 {
				contact = known.Records[0]["id"].(int64)
			}
		}
	}
	err = a.e.Atomic(ctx, form, func(ctx context.Context, tx *sql.Tx) error {
		made := setting(ctx, map[string]any{"contact_id": map[bool]any{true: contact, false: nil}[contact != 0]})
		record := matched
		if matched == 0 {
			if f.Team != nil && o.Name == "case" && slices.Contains(o.Teams, *f.Team) {
				// Its team's, given out there by routing once the case is whole.
				values["owner_team_id"] = *f.Team
			} else if owner, err := a.formOwner(ctx, tx, f); err != nil {
				return err
			} else if owner != 0 && o.Field("owner_id") != nil {
				values["owner_id"] = owner
			}
			var err error
			if record, err = a.e.Create(made, form, o.Name, values); err != nil {
				return err
			}
		} else if err := a.e.Atomic(made, form, func(ctx context.Context, _ *sql.Tx) error {
			if _, err := a.e.Create(ctx, form, o.Name, values); err != nil {
				return err
			}
			return discard
		}); err != discard {
			return err
		}
		if o.Name == "case" && matched == 0 {
			if err := a.e.CameFromTheWeb(ctx, form, record, files...); err != nil {
				return err
			}
			opened = record
		}
		if f.Campaign != nil {
			var refusal *base.Error
			if _, err := a.e.Create(ctx, form, "campaign_member", map[string]any{"campaign_id": *f.Campaign, "person_id": record}); err != nil && !errors.As(err, &refusal) {
				return err
			}
		}
		raw, _ := json.Marshal(answers)
		if _, err := tx.ExecContext(ctx, `INSERT INTO form_submission (form_id, record_id, answers, consent_text, submitted_at) VALUES (?, ?, ?, ?, ?)`,
			f.ID, record, string(raw), consent, a.e.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
		return a.e.Submitted(ctx, f.ID, record)
	})
	var refusal *base.Error
	switch {
	case errors.As(err, &refusal):
		a.render(w, r, f, answers, strings.Split(refusal.Error(), "\n"), false, http.StatusBadRequest)
	case err != nil:
		app.Failed(w, r, err, false)
	case opened != 0:
		receipt, err := a.e.Receipt(ctx, opened)
		if err != nil {
			app.Failed(w, r, err, false)
			return
		}
		a.render(w, r, f, nil, nil, true, http.StatusOK, receipt)
	default:
		a.render(w, r, f, nil, nil, true, http.StatusOK)
	}
}
