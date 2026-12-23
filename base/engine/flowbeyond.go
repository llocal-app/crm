package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"llocal.app/kit/link"

	"github.com/llocal-app/crm/base/i18n"
)

type Beyond struct {
	App   string  `json:"app,omitempty"`
	Tool  string  `json:"tool,omitempty"`
	Title string  `json:"title,omitempty"`
	Args  []Given `json:"args,omitempty"`
}

type Given struct {
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
	Value string `json:"value"`
}

func checkBeyond(k *Checking) {
	own := k.st.Own.(*Beyond)
	if k.e.sibling(own.App) == nil {
		k.Bad("app", Refusing(400, i18n.T("flow.beyond_app", "Choose an app that is linked to {app}.")))
	}
	if own.Tool == "" {
		k.Bad("tool", Refusing(400, i18n.T("flow.beyond_tool", "Choose what to do there.")))
	}
	for _, g := range own.Args {
		at := "args." + g.Name
		switch text := strings.TrimSpace(g.Value); {
		case text == "":
		case g.Type == "array" && !strings.HasPrefix(text, "["):
			var all []any
			for _, one := range strings.Split(text, ",") {
				all = append(all, k.Message(at, strings.TrimSpace(one)))
			}
			k.st.values[g.Name] = all
		case g.Type == "array" || g.Type == "object":
			var shape any
			if decode(text, &shape) != nil {
				k.Bad(at, Refusing(400, i18n.T("flow.beyond_json", "{name} is written as JSON, its fields inside the quotes.", "name", g.Name)))
			}
			k.st.values[g.Name] = k.leaves(at, shape)
		default:
			k.st.values[g.Name] = k.Message(at, text)
		}
	}
}

// leaves reads each text in some JSON for fields, so that what a field holds can never become a part of the JSON.
func (k *Checking) leaves(at string, shape any) any {
	switch v := shape.(type) {
	case string:
		return k.Message(at, v)
	case []any:
		for i := range v {
			v[i] = k.leaves(at, v[i])
		}
	case map[string]any:
		for name := range v {
			v[name] = k.leaves(at, v[name])
		}
	}
	return shape
}

func (d *Doing) grown(shape any) (out any, err error) {
	switch v := shape.(type) {
	case []MergePart:
		return d.Render(v)
	case []any:
		all := make([]any, len(v))
		for i := range v {
			if all[i], err = d.grown(v[i]); err != nil {
				return nil, err
			}
		}
		return all, nil
	case map[string]any:
		all := map[string]any{}
		for name := range v {
			if all[name], err = d.grown(v[name]); err != nil {
				return nil, err
			}
		}
		return all, nil
	}
	return shape, nil
}

func (d *Doing) given(own *Beyond) (map[string]any, error) {
	args := map[string]any{}
	for _, g := range own.Args {
		value, err := d.grown(d.st.values[g.Name])
		if err != nil {
			return nil, err
		}
		text, is := value.(string)
		switch text = strings.TrimSpace(text); {
		case value == nil || is && text == "":
			continue
		case is && (g.Type == "integer" || g.Type == "number"):
			if _, err := json.Number(text).Float64(); err != nil {
				return nil, Refusing(400, i18n.T("flow.beyond_number", "{name} came to “{value}”, which is no number.", "name", g.Name, "value", text))
			}
			value = json.Number(text)
		case is && g.Type == "boolean":
			value = slices.Contains([]string{"true", "yes", "1"}, strings.ToLower(text))
		}
		args[g.Name] = value
	}
	return args, nil
}

func reachBeyond(d *Doing) (string, error) {
	own := d.st.Own.(*Beyond)
	args, err := d.given(own)
	if err != nil {
		return "", err
	}
	if d.e.Siblings == nil {
		return "", notLinked()
	}
	_, err = d.e.Siblings.AsUs(d.Ctx, own.App, own.Tool, args)
	var no *Error
	if errors.As(err, &no) && no.Status == http.StatusTooManyRequests {
		return "", &RateLimited{After: time.Minute}
	} else if err != nil && no == nil {
		err = Refusing(http.StatusBadGateway, i18n.T("flow.beyond_silent", "{name} didn’t answer: {why}.", "name", own.App, "why", err.Error()))
	}
	return "", err
}

func doBeyond(d *Doing) error {
	own := d.st.Own.(*Beyond)
	name := own.App
	if s := d.e.sibling(own.App); s != nil {
		name = s.Name
	}
	if d.Dry {
		d.Tells(i18n.T("flow.would.beyond", "Would do “{what}” in {name}", "what", own.Title, "name", name))
		return nil
	}
	var no *Error
	switch {
	case errors.As(d.ahead.err, &no) && no.Status == http.StatusLoopDetected:
		d.r.kept.Looped = true
		d.Tells(i18n.T("flow.did.beyond_not", "Didn’t do “{what}” in {name}: the two had set each other off {n} times", "what", own.Title, "name", name, "n", link.Deepest))
		return nil
	case d.ahead.err != nil:
		return d.ahead.err
	case lastCall(d.r.came.Cause):
		d.r.kept.Looped = true
		d.Tells(i18n.T("flow.did.beyond_last", "Did “{what}” in {name}, the last of {n} times the two set each other off", "what", own.Title, "name", name, "n", link.Deepest))
		return nil
	}
	d.Tells(i18n.T("flow.did.beyond", "Did “{what}” in {name}", "what", own.Title, "name", name))
	return nil
}

func lastCall(cause string) bool {
	this, _ := link.Next(cause)
	_, more := link.Next(this)
	return !more
}

// opened marks what follows has let through already, before the write it is a part of.
type opened struct{}

// follows holds an Admin to the apps they may open themselves; letOut holds whoever keeps a place's flows to an Admin's steps.
func (e *Engine) follows(ctx context.Context, v *Viewer, spec FlowSpec) error {
	if err := e.owned(&spec); err != nil || ctx.Value(opened{}) != nil {
		return nil
	}
	var apps []string
	if start := e.flowTriggers[spec.Trigger]; start.App != "" {
		if apps = append(apps, start.App); len(spec.Within) > 0 || !v.Admin {
			return RefusingOn("trigger", i18n.T("flow.beyond_kept", "Only a flow of the whole company starts on what a linked app tells."))
		}
	}
	if !v.Admin {
		return nil
	}
	type across struct {
		n    int
		kind *StepKind
		own  any
	}
	var steps []across
	n := -1
	eachStep(spec.Steps, func(s *Step) error {
		n++
		if kind := e.stepKinds.of[s.Do]; kind != nil && kind.Across != nil && kind.Across(s.Own) != "" {
			apps, steps = append(apps, kind.Across(s.Own)), append(steps, across{n, kind, s.Own})
		}
		return nil
	})
	for _, app := range slices.Compact(slices.Sorted(slices.Values(apps))) {
		if err := e.opens(ctx, v, app); err != nil {
			return err
		}
	}
	var wrong []FieldError
	for _, s := range steps {
		if s.kind.Fits == nil {
			continue
		}
		all, err := s.kind.Fits(ctx, v, s.own)
		if err != nil {
			return err
		}
		for _, one := range all {
			one.Field = strings.TrimSuffix(fmt.Sprintf("steps.%d.%s", s.n, one.Field), ".")
			wrong = append(wrong, one)
		}
	}
	if len(wrong) > 0 {
		return AllWrong(wrong)
	}
	return nil
}

// fitsBeyond asks the other app what the tool needs, so that a step is never saved without it.
func (e *Engine) fitsBeyond(ctx context.Context, v *Viewer, of any) (wrong []FieldError, err error) {
	own := of.(*Beyond)
	if own.Tool == "" {
		return nil, nil
	}
	tools, err := e.ToolsThere(ctx, v, own.App, own.Tool)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tools, func(t ToolThere) bool { return t.Name == own.Tool })
	if i < 0 {
		return []FieldError{WrongAs("tool", Refusing(400, i18n.T("flow.beyond_no_tool", "That app doesn’t let a flow do this any more: choose another.")))}, nil
	}
	for _, arg := range tools[i].Args {
		if arg.Needed && !slices.ContainsFunc(own.Args, func(g Given) bool { return g.Name == arg.Name && strings.TrimSpace(g.Value) != "" }) {
			wrong = append(wrong, WrongAs("args."+arg.Name, Refusing(400, i18n.T("flow.beyond_needed", "Fill this in: it can’t be done without."))))
		}
	}
	return wrong, nil
}
