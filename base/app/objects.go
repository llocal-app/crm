package app

import (
	"errors"
	"net/http"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// describe is the catalog as an agent takes it in: the objects by name, or with object one
// of them with its fields.
func (a *App) describe(v *engine.Viewer, r *http.Request) (any, error) {
	type field struct {
		Name   string   `json:"name"`
		Label  string   `json:"label"`
		Type   string   `json:"type"`
		Lookup string   `json:"lookup,omitempty"`
		Values []string `json:"values,omitempty"`
		// DependsOn is the picklist that says which values are offered: each in When only while it holds one of those.
		DependsOn string              `json:"depends_on,omitempty"`
		When      map[string][]string `json:"when,omitempty"`
		Required  bool                `json:"required,omitempty"`
		ReadOnly  bool                `json:"read_only,omitempty"`
		Help      string              `json:"help,omitempty"`
	}
	type object struct {
		Name    string           `json:"name"`
		Label   string           `json:"label"`
		Plural  string           `json:"plural_label"`
		Belongs string           `json:"belongs_to,omitempty"`
		Fields  []field          `json:"fields,omitempty"`
		Stages  []string         `json:"stages,omitempty"`
		Related []engine.Related `json:"related,omitempty"`
		Rules   []*engine.Rule   `json:"rules,omitempty"`
	}
	c := a.E.For(v)
	objects := []object{}
	for _, o := range c.Objects {
		one := object{Name: o.Name, Label: o.Label, Plural: o.Plural, Belongs: o.Parent}
		if o.Name == r.URL.Query().Get("object") {
			for _, f := range o.Fields {
				d := field{Name: f.Name, Label: f.Label, Type: f.Type, Lookup: f.Lookup, DependsOn: f.Controlling, Required: f.Required, ReadOnly: f.ReadOnly || f.Type == "formula", Help: f.Help}
				for _, value := range f.Values {
					if !value.Active {
						continue
					}
					d.Values = append(d.Values, value.Value)
					if len(value.When) > 0 && f.Controlling != "" {
						if d.When == nil {
							d.When = map[string][]string{}
						}
						d.When[value.Value] = value.When
					}
				}
				one.Fields = append(one.Fields, d)
			}
			for _, p := range c.Pipelines {
				for _, s := range p.Stages {
					if p.Object == o.Name && s.Active {
						one.Stages = append(one.Stages, s.Name)
					}
				}
			}
			one.Related, one.Rules = o.Related, o.Rules
			return one, nil
		}
		objects = append(objects, one)
	}
	if r.URL.Query().Get("object") != "" {
		return nil, engine.Refusing(404, i18n.T("describe.none", "There's no object called {name}. Leave object out to list them.", "name", r.URL.Query().Get("object")))
	}
	return objects, nil
}

func (a *App) makeObject(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.ObjectSpec
		Fields []engine.FieldSpec `json:"fields"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.E.MakeObject(r.Context(), v, in.ObjectSpec)
	if err != nil {
		return nil, err
	}
	for _, f := range in.Fields {
		f.Object = o.Name
		if _, err := a.E.MakeField(r.Context(), v, f); err != nil {
			var refusal *engine.Error
			if errors.As(err, &refusal) {
				return nil, engine.Refusing(refusal.Status, i18n.T("object.short", "{object} was made, as {name}, without the field {field}: {why}", "object", o.Label, "name", o.Name, "field", f.Label, "why", refusal.Error()))
			}
			return nil, err
		}
	}
	return a.E.Catalog().Object(o.Name)
}

func (a *App) changeObject(v *engine.Viewer, r *http.Request) (any, error) {
	var in map[string]string
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.ChangeObject(r.Context(), v, r.PathValue("object"), in)
}

func (a *App) removeObject(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RemoveObject(r.Context(), v, r.PathValue("object"))
}

func (a *App) restoreObject(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RestoreObject(r.Context(), v, r.PathValue("object"))
}

func (a *App) makeField(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FieldSpec
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return a.E.MakeField(r.Context(), v, in)
}

func (a *App) changeField(v *engine.Viewer, r *http.Request) (any, error) {
	var in map[string]any
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.ChangeField(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in)
}

func (a *App) removeField(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RemoveField(r.Context(), v, r.PathValue("object"), r.PathValue("field"))
}

func (a *App) restoreField(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RestoreField(r.Context(), v, ID(r))
}

// saveRule makes a validation rule, or with id changes it. A rule is active unless is_active
// says false.
func (a *App) saveRule(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.Rule
		Active *bool `json:"is_active"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	in.Rule.Active = in.Active == nil || *in.Active
	saved, err := a.E.SaveRule(r.Context(), v, r.PathValue("object"), in.Rule)
	return map[string]int64{"id": saved}, err
}

func (a *App) removeRule(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RemoveRule(r.Context(), v, ID(r))
}

// checkFormula reads a formula as it is typed (a read: nothing is saved). Formula is the
// text; gives what a formula field must come to, or rule for a validation rule's criteria.
func (a *App) checkFormula(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Object  string `json:"object"`
		Formula string `json:"formula"`
		Gives   string `json:"gives"`
		Rule    bool   `json:"rule"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	checked, err := a.E.CheckFormula(v, in.Object, in.Formula, in.Gives, in.Rule)
	if err == nil && !in.Rule {
		err = a.E.Sample(r.Context(), v, in.Object, in.Formula, checked)
	}
	return checked, err
}

// tryRule says whether criteria would refuse a save of the record id as it is now.
func (a *App) tryRule(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Criteria string `json:"criteria"`
		ID       int64  `json:"id"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	refuses, err := a.E.TryRule(r.Context(), v, r.PathValue("object"), in.Criteria, in.ID)
	return map[string]bool{"refuses": refuses}, err
}

// conversion is what changing a field's type to ?to= would do.
func (a *App) conversion(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Conversion(r.Context(), v, r.PathValue("object"), r.PathValue("field"), engine.FieldSpec{Type: r.URL.Query().Get("to")})
}

func (a *App) changeType(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FieldSpec
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.ChangeType(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in); err != nil {
		return nil, err
	}
	o, err := a.E.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	return o.Field(r.PathValue("field")), nil
}

// addValues adds values to the end of a picklist's own list; a value it has already, active
// or retired, is left as it is.
func (a *App) addValues(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Values []engine.Value `json:"values"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.E.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := o.Field(r.PathValue("field"))
	if f == nil {
		return nil, engine.Refusing(http.StatusNotFound, i18n.T("field.none", "{plural} have no field called {name}.", "plural", o.Plural, "name", r.PathValue("field")))
	}
	all := append([]engine.Value{}, f.Values...)
	for _, value := range in.Values {
		value.Value = strings.TrimSpace(value.Value)
		known := false
		for _, had := range all {
			known = known || strings.EqualFold(had.Value, value.Value)
		}
		if !known {
			all = append(all, value)
		}
	}
	if err := a.E.ChangeField(r.Context(), v, o.Name, f.Name, map[string]any{"values": all}); err != nil {
		return nil, err
	}
	o, err = a.E.Catalog().Object(o.Name)
	if err != nil {
		return nil, err
	}
	return o.Field(f.Name), nil
}

func (a *App) saveSections(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Sections []engine.Section `json:"sections"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.SaveSections(r.Context(), v, r.PathValue("object"), in.Sections)
}
