package engine

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// A flow's step or trigger holds the fields every app has, and in Own those of a kind an app
// registered: a struct of the kind's, or what came in JSON until the kind reads it.

func (s Step) MarshalJSON() ([]byte, error) {
	type plain Step
	return spliced(plain(s), s.Own)
}

func (s *Step) UnmarshalJSON(raw []byte) error {
	type plain Step
	return parted(raw, (*plain)(s), &s.Own)
}

func (d Detail) MarshalJSON() ([]byte, error) {
	type plain Detail
	return spliced(plain(d), d.Own)
}

func (d *Detail) UnmarshalJSON(raw []byte) error {
	type plain Detail
	return parted(raw, (*plain)(d), &d.Own)
}

func spliced(v, own any) ([]byte, error) {
	out, err := json.Marshal(v)
	if err != nil || own == nil {
		return out, err
	}
	more, err := json.Marshal(own)
	switch {
	case err != nil:
		return nil, err
	case len(more) == 2:
		return out, nil
	case len(out) == 2:
		return more, nil
	}
	return append(append(out[:len(out)-1], ','), more[1:]...), nil
}

func parted(raw []byte, into any, own *any) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return err
	}
	var rest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rest); err != nil {
		return err
	}
	t := reflect.TypeOf(into).Elem()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		delete(rest, name)
	}
	if *own = nil; len(rest) > 0 {
		*own = rest
	}
	return nil
}

func ownOf(own any, of func() any) (any, error) {
	if of == nil {
		return nil, nil
	}
	raw, err := json.Marshal(own)
	if err != nil {
		return nil, err
	}
	into := of()
	return into, json.NewDecoder(bytes.NewReader(raw)).Decode(into)
}
