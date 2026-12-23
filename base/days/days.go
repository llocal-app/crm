package days

import (
	"slices"
	"sort"
	"time"
)

type Calendar struct {
	Zone  *time.Location
	First time.Weekday
	works [7]bool
	until [8]int
	off   []int
}

type Unit byte

const (
	Day Unit = iota
	Week
	Month
	Quarter
	Year
)

func New(zone *time.Location, first time.Weekday, working []time.Weekday, off []time.Time) Calendar {
	if len(working) == 0 {
		panic("days: a calendar needs a working day")
	}
	c := Calendar{Zone: zone, First: first}
	for _, day := range working {
		c.works[day] = true
	}
	for day, works := range c.works {
		c.until[day+1] = c.until[day]
		if works {
			c.until[day+1]++
		}
	}
	for _, t := range off {
		if _, day := week(c.number(t)); c.works[day] {
			c.off = append(c.off, c.number(t))
		}
	}
	slices.Sort(c.off)
	c.off = slices.Compact(c.off)
	return c
}

func (c Calendar) Start(t time.Time, unit Unit) time.Time {
	y, m, d := t.In(c.Zone).Date()
	switch unit {
	case Week:
		d -= (int(t.In(c.Zone).Weekday()-c.First) + 7) % 7
	case Month:
		d = 1
	case Quarter:
		m, d = m-(m-1)%3, 1
	case Year:
		m, d = 1, 1
	}
	return time.Date(y, m, d, 0, 0, 0, 0, c.Zone)
}

func (c Calendar) Split(from, until time.Time, unit Unit) []time.Time {
	at := []time.Time{from}
	for t := c.next(c.Start(from, unit), unit); t.Before(until); t = c.next(t, unit) {
		at = append(at, t)
	}
	return append(at, until)
}

func (c Calendar) next(t time.Time, unit Unit) time.Time {
	switch unit {
	case Week:
		return t.AddDate(0, 0, 7)
	case Month:
		return t.AddDate(0, 1, 0)
	case Quarter:
		return t.AddDate(0, 3, 0)
	case Year:
		return t.AddDate(1, 0, 0)
	}
	return t.AddDate(0, 0, 1)
}

func (c Calendar) Works(t time.Time) bool { return c.open(c.number(t)) }

// Add is the nth working day after a time, or before it.
func (c Calendar) Add(t time.Time, n int) time.Time {
	t = t.In(c.Zone)
	from, at := c.number(t), 0
	switch most := (max(n, -n)+len(c.off))/c.until[7]*7 + 14; {
	case n > 0:
		goal := c.before(from+1) + n
		at = 1 + sort.Search(most, func(d int) bool { return c.before(from+2+d) >= goal })
	case n < 0:
		goal := c.before(from) + n
		at = -1 - sort.Search(most, func(d int) bool { return c.before(from-1-d) <= goal })
	}
	return t.AddDate(0, 0, at)
}

func (c Calendar) Between(from, until time.Time) float64 { return c.worked(until) - c.worked(from) }

func AddMonths(t time.Time, n int) time.Time {
	moved := t.AddDate(0, n, 0)
	if moved.Day() != t.Day() {
		moved = moved.AddDate(0, 0, -moved.Day())
	}
	return moved
}

func (c Calendar) number(t time.Time) int {
	y, m, d := t.In(c.Zone).Date()
	return int((time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() - sunday.Unix()) / 86400)
}

// week is which week a day is in, and which day of it.
func week(n int) (int, int) {
	day := (n%7 + 7) % 7
	return (n - day) / 7, day
}

// before is how many days before one are worked.
func (c Calendar) before(n int) int {
	weeks, day := week(n)
	off, _ := slices.BinarySearch(c.off, n)
	return weeks*c.until[7] + c.until[day] - off
}

var sunday = time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)

func (c Calendar) open(n int) bool {
	_, off := slices.BinarySearch(c.off, n)
	_, day := week(n)
	return c.works[day] && !off
}

func (c Calendar) worked(t time.Time) float64 {
	n := c.number(t)
	total := float64(c.before(n))
	if c.open(n) {
		h, m, s := t.In(c.Zone).Clock()
		total += float64(h*3600+m*60+s) / 86400
	}
	return total
}
