package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// Merge folds another device's data into d, so that both can change their
// copy while apart and agree once they meet again.
//
// Every todo and series is one record, matched by ID. The side that changed
// a record last wins it whole; a deletion is a change like any other
// (tombstone), so it reaches the other side and beats older edits. Merge is
// symmetric and idempotent: merging a into b gives the same records as b
// into a, and merging twice changes nothing more. That is why a device can
// send its data, get the merged result back and merge that into its own
// copy again, even if it changed in the meantime.
//
// Records are updated in place, so pointers the interface holds stay valid.
// Merge reports whether d changed.
func (d *Data) Merge(o *Data) (bool, error) {
	if o.Version > Version {
		return false, fmt.Errorf("other side has format version %d, this program knows up to %d", o.Version, Version)
	}
	changed := false

	todos := make(map[string]*Todo, len(d.Todos))
	for _, t := range d.Todos {
		todos[t.ID] = t
	}
	for _, ot := range o.Todos {
		t, ok := todos[ot.ID]
		switch {
		case !ok:
			c := *ot
			if ot.Series != nil {
				s := *ot.Series
				c.Series = &s
			}
			d.Todos = append(d.Todos, &c)
			todos[c.ID] = &c
			changed = true
		case newer(ot, t, ot.Updated, t.Updated):
			series := t.Series
			*t = *ot
			if ot.Series != nil {
				// Keep our own string, not one shared with o.
				if series == nil || *series != *ot.Series {
					s := *ot.Series
					series = &s
				}
				t.Series = series
			}
			changed = true
		}
	}

	series := make(map[string]*Series, len(d.Series))
	for _, s := range d.Series {
		series[s.ID] = s
	}
	for _, x := range o.Series {
		s, ok := series[x.ID]
		switch {
		case !ok:
			c := *x
			d.Series = append(d.Series, &c)
			series[c.ID] = &c
			changed = true
		default:
			// Generated is how far instances were made, not an edit: it only
			// grows, whichever side won the record.
			gen := max(s.Generated, x.Generated)
			if newer(x, s, x.Updated, s.Updated) {
				*s = *x
				changed = true
			}
			if s.Generated != gen {
				s.Generated = gen
				changed = true
			}
		}
	}

	if d.dedupe() {
		changed = true
	}
	return changed, nil
}

// newer says whether record a should replace b: a was changed later. Equal
// times with different content (two devices in the same instant, or a
// hand-edited file) are settled by the content itself, so both sides still
// pick the same one.
func newer(a, b any, at, bt time.Time) bool {
	if !at.Equal(bt) {
		return at.After(bt)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Compare(ja, jb) > 0
}

// dedupe settles days of a series that have more than one instance. Each
// device makes the instances for the days it sees, each with an ID of its
// own, so after a merge a day can have two. The one changed last stays (a
// deletion counts: it is what the user did last); the others become
// tombstones. The choice depends only on the records, so both devices make
// the same one.
func (d *Data) dedupe() bool {
	type key struct {
		series string
		occ    Day
	}
	groups := map[key][]*Todo{}
	for _, t := range d.Todos {
		if t.Series != nil {
			k := key{*t.Series, t.Occurrence}
			groups[k] = append(groups[k], t)
		}
	}
	changed := false
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		keep := slices.MaxFunc(g, func(a, b *Todo) int {
			if c := a.Updated.Compare(b.Updated); c != 0 {
				return c
			}
			// A loser takes the winner's time below, so the next merge sees
			// a tie between them; the one still alive must win it again,
			// or the day would lose both.
			if a.Deleted != b.Deleted {
				if b.Deleted {
					return 1
				}
				return -1
			}
			if a.ID < b.ID { // the lower ID wins a tie
				return 1
			}
			return -1
		})
		for _, t := range g {
			if t == keep || t.Deleted {
				continue
			}
			t.Deleted = true
			// As late as the one kept, so that an older copy of the loser
			// from elsewhere does not bring it back.
			if t.Updated.Before(keep.Updated) {
				t.Updated = keep.Updated
			}
			changed = true
		}
	}
	return changed
}
