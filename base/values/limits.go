package values

import "time"

// A function makes nothing longer than Most, unless what it is given is longer already, and no list weighs more than TextMost,
// which is also the most that is written. What is written in one go takes WorkMost at the most, unless it is allowed otherwise.
const (
	Most     = 100_000
	TextMost = 1_000_000
	WorkMost = 20_000_000
	deepest  = 50
)

// Allowance is how much work may go into texts, near enough in tenths of a microsecond, and until when. What several write
// may share one.
type Allowance struct {
	Work  int
	Until time.Time
	Spent bool
}

func (a *Allowance) Take(work int) bool {
	a.Spent = a.Spent || work > a.Work || !a.Until.IsZero() && time.Now().After(a.Until)
	a.Work = max(a.Work-work, 0)
	return !a.Spent
}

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

// takes counts what a function was given and gave, and says whether that is more than may be.
func (w *Writer) takes(given, gave any) bool {
	was, now := weight(given), weight(gave)
	w.Allowed.Take(was + now)
	most := Most
	if _, list := gave.([]any); list {
		most = TextMost
	}
	w.over = w.over || now > max(most, was)
	return !w.over
}
