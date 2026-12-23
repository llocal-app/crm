package days

import (
	"math/rand"
	"testing"
	"time"
)

// A working day found by reckoning is the one that counting them off comes to, however far away it is.
func TestTheNthWorkingDay(t *testing.T) {
	t.Parallel()
	denver, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	at := func(y, m, d int) time.Time { return time.Date(y, time.Month(m), d, 12, 30, 0, 0, denver) }
	r := rand.New(rand.NewSource(1))
	for _, working := range [][]time.Weekday{{1, 2, 3, 4, 5}, {0, 3}, {6}, {0, 1, 2, 3, 4, 5, 6}} {
		off := []time.Time{at(2026, 12, 25), at(2026, 12, 24), at(1890, 1, 6)}
		for range 40 {
			off = append(off, at(2026, 1, 1+r.Intn(365)))
		}
		c := New(denver, time.Monday, working, off)
		for range 300 {
			from, n := at([]int{1885, 1899, 2025, 2026}[r.Intn(4)], 1, 1+r.Intn(700)), r.Intn(400)-200
			want, step := from, 1
			if n < 0 {
				step = -1
			}
			for left := n * step; left > 0; {
				if want = want.AddDate(0, 0, step); c.Works(want) {
					left--
				}
			}
			if got := c.Add(from, n); !got.Equal(want) {
				t.Fatalf("%d working days of %v from %s: %s, want %s", n, working, from, got, want)
			}
		}
		for _, n := range []int{1 << 40, -1 << 40} {
			if got := c.Add(at(2026, 6, 1), n); !c.Works(got) || n > 0 && c.before(c.number(got)+1)-c.before(c.number(at(2026, 6, 1))+1) != n {
				t.Errorf("%d working days on it is %s", n, got)
			}
		}
	}
}
