package values

// A function makes nothing longer than Most, unless what it is given is longer already, and no list weighs more than TextMost,
// which is also the most that is written. What is written in one go works through workMost at the most.
const (
	Most     = 100_000
	TextMost = 1_000_000
	workMost = 20_000_000
	deepest  = 50
)

// endless is what a function gives that would make something too long.
type endless struct{}

func room(was, now int) bool { return now <= max(Most, was) }

func weight(value any) (n int) {
	switch v := value.(type) {
	case string:
		return len(v)
	case Said:
		return weight(v.Value)
	case []any:
		for _, item := range v {
			n += 8 + weight(item)
		}
		return n
	}
	return 1
}

// takes counts what a function was given and gave, and says whether it is more than may be.
func (w *Writer) takes(given, gave any) bool {
	was, now := weight(given), weight(gave)
	w.worked += was + now
	most := Most
	if _, list := gave.([]any); list {
		most = TextMost
	}
	w.over = w.over || now > max(most, was) || w.worked > workMost
	return !w.over
}
