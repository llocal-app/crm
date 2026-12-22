package rank

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

type row struct {
	id  int
	key string
}

type table []row

func (t *table) place(id int, key string) {
	*t = slices.DeleteFunc(*t, func(r row) bool { return r.id == id })
	at, taken := slices.BinarySearchFunc(*t, key, func(r row, key string) int { return strings.Compare(r.key, key) })
	if taken {
		panic("two rows hold " + key)
	}
	*t = slices.Insert(*t, at, row{id, key})
}

func (t table) near(id, side int) string {
	at := slices.IndexFunc(t, func(r row) bool { return r.id == id }) + side
	if at < 0 || at >= len(t) {
		return ""
	}
	return t[at].key
}

func (t table) ids() []int {
	ids := make([]int, len(t))
	for i, r := range t {
		ids[i] = r.id
	}
	return ids
}

func (t *table) even(p *Pass, n int) bool {
	left := slices.DeleteFunc(slices.Clone(*t), func(r row) bool { return p.Down == (r.key >= p.Edge) || r.key == p.Edge })
	if p.Down {
		slices.Reverse(left)
	}
	if len(left) == 0 {
		return false
	}
	next := ""
	if len(left) > n {
		next, left = left[n].key, left[:n]
	}
	*t = slices.DeleteFunc(*t, func(r row) bool { return slices.Contains(left, r) })
	for i, key := range p.Slice(next, len(left)) {
		t.place(left[i].id, key)
	}
	return true
}

func TestTheOrderIsTheModels(t *testing.T) {
	t.Parallel()
	const rows, moves = 300, 10_000
	r := rand.New(rand.NewPCG(1, 2))
	var kept table
	var model []int
	for i, key := range Run("", "", rows) {
		kept, model = append(kept, row{i, key}), append(model, i)
	}
	seen := [2][]int{model, model}
	var pass *Pass
	passes, longest := 0, 0
	for i := range moves {
		writer := i % 2
		if r.IntN(5) == 0 {
			seen[writer] = slices.Clone(model)
		}
		view := seen[writer]
		at := r.IntN(rows)
		if i%3 == 0 {
			at = min(r.IntN(rows), r.IntN(3))
		}
		id, beside, after := view[r.IntN(rows)], view[at], r.IntN(2)
		if id == beside {
			continue
		}
		kept = slices.DeleteFunc(kept, func(r row) bool { return r.id == id })
		if after == 1 {
			kept.place(id, Between(kept.near(beside, 0), kept.near(beside, 1)))
		} else {
			kept.place(id, Between(kept.near(beside, -1), kept.near(beside, 0)))
		}
		model = slices.DeleteFunc(slices.Clone(model), func(m int) bool { return m == id })
		model = slices.Insert(model, slices.Index(model, beside)+after, id)

		if i%1500 == 700 {
			p := Even(kept[0].key, kept[len(kept)-1].key, rows)
			pass = &p
		}
		if pass != nil && i%10 == 0 && !kept.even(pass, 40) {
			pass = nil
			passes++
		}
		if !slices.Equal(kept.ids(), model) {
			t.Fatalf("move %d: the order is not the model's", i)
		}
		for _, r := range kept {
			longest = max(longest, len(r.key))
		}
	}
	if passes < 5 || longest > 12 {
		t.Errorf("%d passes ended, and the longest key had %d characters", passes, longest)
	}
}

func TestKeysStayShort(t *testing.T) {
	t.Parallel()
	first, last := Between("", ""), Between("", "")
	for range 200_000 {
		first, last = Between("", first), Between(last, "")
	}
	run := Run("i001", "i002", 5000)
	if !slices.IsSorted(run) || run[0] <= "i001" || run[4999] >= "i002" {
		t.Error("a run leaves its neighbours")
	}
	for _, key := range append(run, first, last) {
		if len(key) > 8 {
			t.Errorf("%s is long", key)
		}
	}
}
