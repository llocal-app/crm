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

// Beyond is the step that uses one of a linked app's tools. This app calls it, with nobody there, so it does what that
// app lets a linked one do.
type Beyond struct {
	App   string  `json:"app,omitempty"`
	Tool  string  `json:"tool,omitempty"`
	Title string  `json:"title,omitempty"`
	Args  []Given `json:"args,omitempty"`
}

// Given is one of the tool's arguments: Type is what its schema says, Value text with fields in it, or JSON of such texts.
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

// lastCall is whether what a call sets off there can call back no more.
func lastCall(cause string) bool {
	this, _ := link.Next(cause)
	_, more := link.Next(this)
	return !more
}

// opened marks what follows has let through already, before the write it is a part of.
type opened struct{}

// follows refuses a flow that starts on what a linked app tells, or acts there, made or switched on by someone who may not open it.
func (e *Engine) follows(ctx context.Context, v *Viewer, spec FlowSpec) error {
	if err := e.owned(&spec); err != nil || ctx.Value(opened{}) != nil {
		return nil
	}
	var apps []string
	if start := e.flowTriggers[spec.Trigger]; start.App != "" {
		if apps = append(apps, start.App); len(spec.Within) > 0 {
			return RefusingOn("trigger", i18n.T("flow.beyond_kept", "Only a flow of the whole company starts on what a linked app tells."))
		}
	}
	eachStep(spec.Steps, func(s *Step) error {
		if own, is := s.Own.(*Beyond); is && own.App != "" {
			apps = append(apps, own.App)
		}
		return nil
	})
	for _, app := range slices.Compact(slices.Sorted(slices.Values(apps))) {
		if err := e.opens(ctx, v, app); err != nil {
			return err
		}
	}
	return nil
}

func (s *Step) beyond() string {
	if own, is := s.Own.(*Beyond); is {
		return fmt.Sprint(own.App, " ", own.Tool)
	}
	return ""
}
