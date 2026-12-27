package model

import (
	"cmp"
	"slices"
	"strings"
)

// Match is something already planned whose title contains what the user
// is typing: an open todo, or a running series with its next day.
type Match struct {
	Title  string
	Day    Day // where it shows: an open todo's day (today if carried), a series' next day
	Series bool
}

// matchHorizon bounds the search for a series' next day: a yearly series
// falls due within it.
const matchHorizon = 400

// Matches finds what is already planned from today on and contains q
// (case does not matter), so a new todo need not be a duplicate. Done and
// deleted todos are left out, and so are the instances of a series: the
// series stands for them. Sorted by day, at most limit.
func (d *Data) Matches(q string, today Day, limit int) []Match {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	has := func(title string) bool { return strings.Contains(strings.ToLower(title), q) }
	var out []Match
	for _, t := range d.Todos {
		if t.Deleted || t.IsDone() || t.Series != nil || !has(t.Title) {
			continue
		}
		out = append(out, Match{Title: t.Title, Day: t.ShowsOn(today)})
	}
	for _, s := range d.Series {
		if s.Deleted || !has(s.Title) || (!s.Until.IsZero() && s.Until < today) {
			continue
		}
		// The next day still open: an instance not yet done, or the next
		// day the rule makes.
		next := Day("")
		for _, t := range d.Todos {
			if t.Series != nil && *t.Series == s.ID && !t.Deleted && !t.IsDone() {
				if day := t.ShowsOn(today); next == "" || day < next {
					next = day
				}
			}
		}
		if next == "" {
			last := today.AddDays(matchHorizon)
			if !s.Until.IsZero() && s.Until < last {
				last = s.Until
			}
			from := max(today, s.Generated.AddDays(1), s.Start)
			if days := s.ParsedRule().Between(s.Start, from, last); len(days) > 0 {
				next = days[0]
			}
		}
		if next != "" {
			out = append(out, Match{Title: s.Title, Day: next, Series: true})
		}
	}
	slices.SortStableFunc(out, func(a, b Match) int {
		return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Title, b.Title))
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
