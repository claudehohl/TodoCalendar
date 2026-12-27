package model

import "time"

// Undo holds some records as they were before a change, to put them back.
//
// It keeps only the records the change touches, not the whole data: a sync
// may bring in other changes before the undo, and those must stay.
type Undo struct {
	todos  []Todo
	series []Series
}

// Remember copies the records a change is about to touch.
func Remember(todos []*Todo, series []*Series) *Undo {
	u := &Undo{}
	for _, t := range todos {
		u.todos = append(u.todos, *t)
	}
	for _, s := range series {
		u.series = append(u.series, *s)
	}
	return u
}

// Revert puts the remembered records back as they were. It is a change of
// its own, made now: Updated is now, so a sync carries the undo to the
// other device rather than taking it back. Generated stays where it is,
// since the instances it stands for still exist.
func (d *Data) Revert(u *Undo, now time.Time) {
	for _, old := range u.todos {
		for _, t := range d.Todos {
			if t.ID == old.ID {
				*t = old
				t.Updated = now
				break
			}
		}
	}
	for _, old := range u.series {
		if s := d.SeriesByID(old.ID); s != nil {
			gen := max(s.Generated, old.Generated)
			*s = old
			s.Generated, s.Updated = gen, now
		}
	}
}
