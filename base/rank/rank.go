package rank

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

const (
	base  = 36
	width = 8
	room  = base * base * base * base * base * base * base * base
	step  = base * base * base
)

func Between(after, before string) string { return Run(after, before, 1)[0] }

func Run(after, before string, n int) []string {
	var keys []string
	switch {
	case after == "" && before == "":
		keys = march(room/2, step, n)
	case before == "":
		keys = march(floor(after), step, n)
	case after == "":
		keys = march(floor(before), -step, n)
		slices.Reverse(keys)
	}
	if keys == nil {
		keys = spread(after, before, n)
	}
	return keys
}

type Pass struct {
	Edge string
	Down bool
}

func Even(first, last string, n int) Pass {
	below, above := floor(first), room-floor(last)
	far := step * (n + 1)
	if above > below {
		return Pass{Edge: key(room - above + min(far, above/2)), Down: true}
	}
	return Pass{Edge: key(below - min(far, below/2))}
}

func (p *Pass) Slice(next string, n int) []string {
	var keys []string
	if p.Down {
		keys = march(floor(p.Edge), -step, n)
		if keys == nil || keys[n-1] <= next {
			keys = spread(next, p.Edge, n)
			slices.Reverse(keys)
		}
	} else {
		keys = march(floor(p.Edge), step, n)
		if keys == nil || next != "" && keys[n-1] >= next {
			keys = spread(p.Edge, next, n)
		}
	}
	p.Edge = keys[n-1]
	return keys
}

// Place is where a run of keys after this one begins, and At the nth of them, so many can be given a few at a time.
func Place(after string) int64 {
	if after == "" {
		return room / 2
	}
	return int64(floor(after))
}

func At(place, n int64) string { return key(int(place + step*n)) }

func march(from, by, n int) []string {
	if last := from + by*n; last <= 0 || last >= room {
		return nil
	}
	keys := make([]string, n)
	for i := range keys {
		keys[i] = key(from + by*(i+1))
	}
	return keys
}

func spread(after, before string, n int) []string {
	if before != "" && after >= before {
		panic(fmt.Sprintf("rank: %q does not come before %q", after, before))
	}
	w := 1
	for w <= min(len(after), len(before)) && after[:w] == before[:w] {
		w++
	}
	for ; ; w++ {
		low, high := number(after, w), number(before, w)
		if before == "" {
			high.Exp(big.NewInt(base), big.NewInt(int64(w)), nil)
		}
		gap := high.Sub(high, low)
		if gap.Cmp(big.NewInt(int64(n))) <= 0 {
			continue
		}
		keys := make([]string, n)
		for i := range keys {
			at := new(big.Int).Mul(gap, big.NewInt(int64(i+1)))
			at.Div(at, big.NewInt(int64(n+1)))
			keys[i] = digits(at.Add(at, low).Text(base), w)
		}
		return keys
	}
}

func number(key string, w int) *big.Int {
	n, ok := new(big.Int).SetString((key + strings.Repeat("0", w))[:w], base)
	if !ok {
		panic(fmt.Sprintf("rank: %q is not a key", key))
	}
	return n
}

func floor(key string) int { return int(number(key, width).Int64()) }

func key(n int) string { return digits(strconv.FormatInt(int64(n), base), width) }

func digits(text string, w int) string {
	return strings.TrimRight(strings.Repeat("0", w-len(text))+text, "0")
}
