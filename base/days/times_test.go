package days

import (
	"testing"
	"time"
)

func TestTimes(t *testing.T) {
	t.Parallel()
	denver, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 6, 16, 5, 0, 0, denver)
	for line, want := range map[string][2]string{
		"30 7 * * *":         {"Fri 2026-03-06 07:30", "Sat 2026-03-07 07:30"},
		"*/15 9-17 * * *":    {"Fri 2026-03-06 16:00", "Fri 2026-03-06 16:15"},
		"0 9 * * mon-fri":    {"Fri 2026-03-06 09:00", "Mon 2026-03-09 09:00"},
		"0 9 * * 7":          {"Sun 2026-03-01 09:00", "Sun 2026-03-08 09:00"},
		"0 9 1,15 jan,jul *": {"Thu 2026-01-15 09:00", "Wed 2026-07-01 09:00"},
		"0 0 13 * 5":         {"Fri 2026-03-06 00:00", "Fri 2026-03-13 00:00"},
		"0 0 29 2 *":         {"Thu 2024-02-29 00:00", "Tue 2028-02-29 00:00"},
		"30 2 8 3 *":         {"Sat 2025-03-08 02:30", "Sun 2026-03-08 01:30"},
	} {
		times, read := ReadTimes(line)
		if got := [2]string{times.Last(now, denver).Format("Mon 2006-01-02 15:04"), times.Next(now, denver).Format("Mon 2006-01-02 15:04")}; !read || got != want {
			t.Errorf("%s: %v %v, want %v", line, read, got, want)
		}
	}
	for _, line := range []string{"", "* * * *", "60 * * * *", "0 9 31 2 *", "0 9 * * fry", "5-1 * * * *", "*/0 * * * *"} {
		if _, read := ReadTimes(line); read {
			t.Errorf("%q is read", line)
		}
	}
}
