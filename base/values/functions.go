package values

import (
	"reflect"
	"slices"
	"strings"
	"time"
)

type function func(given []any) (result any, fits bool)

type unfit struct{}

func fitted(f any) function {
	call := reflect.ValueOf(f)
	return func(given []any) (any, bool) {
		if len(given) != call.Type().NumIn() {
			return nil, false
		}
		in := make([]reflect.Value, len(given))
		for i, value := range given {
			wanted := call.Type().In(i)
			switch v := value.(type) {
			case nil:
				in[i] = reflect.Zero(wanted)
				if wanted.Kind() != reflect.Interface {
					return nil, false
				}
				continue
			case Day:
				if wanted == reflect.TypeFor[time.Time]() {
					value = v.Time
				}
			case float64:
				if wanted.Kind() == reflect.Int {
					value = int(v)
				}
			}
			if in[i] = reflect.ValueOf(value); !in[i].Type().AssignableTo(wanted) {
				return nil, false
			}
		}
		result := call.Call(in)[0].Interface()
		switch v := result.(type) {
		case unfit:
			return nil, false
		case int:
			result = float64(v)
		case time.Time:
			if _, is := given[0].(Day); is && v.Equal(time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, v.Location())) {
				result = Day{v}
			}
		}
		return result, true
	}
}

func (w *Writer) lists() map[string][]any {
	numeric := func(work func([]float64) float64) []any {
		return []any{func(list []any) any {
			all := make([]float64, len(list))
			for i, item := range list {
				n, is := item.(float64)
				if !is {
					return unfit{}
				}
				all[i] = n
			}
			if len(all) == 0 {
				return nil
			}
			return work(all)
		}}
	}
	sum := func(all []float64) (total float64) {
		for _, n := range all {
			total += n
		}
		return total
	}
	same := func(a, b any) bool { return w.text(a) == w.text(b) }
	get := func(list []any, n int) any {
		if n < 0 || n >= len(list) {
			return nil
		}
		return list[n]
	}
	return map[string][]any{
		"isEmpty":    {empty},
		"isNotEmpty": {func(v any) bool { return !empty(v) }},
		"equals":     {same},
		"size":       {func(list []any) int { return len(list) }},
		"get":        {get},
		"first":      {func(list []any) any { return get(list, 0) }},
		"last":       {func(list []any) any { return get(list, len(list)-1) }},
		"contains": {strings.Contains, func(list []any, one any) bool {
			return slices.ContainsFunc(list, func(item any) bool { return same(item, one) })
		}},
		"distinct": {func(list []any) []any {
			var once []any
			had := map[string]bool{}
			for _, item := range list {
				if text := w.text(item); !had[text] {
					had[text], once = true, append(once, item)
				}
			}
			return once
		}},
		"join": {func(list []any, with string) any {
			if !room(weight(list), len(list)*len(with)) {
				return endless{}
			}
			all := make([]string, len(list))
			for i, item := range list {
				all[i] = w.text(item)
			}
			return strings.Join(all, with)
		}},
		"sum":     numeric(sum),
		"average": numeric(func(all []float64) float64 { return sum(all) / float64(len(all)) }),
		"max":     numeric(slices.Max[[]float64]),
		"min":     numeric(slices.Min[[]float64]),
	}
}
