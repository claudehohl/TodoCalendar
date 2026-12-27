package model

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// clone copies data the way it travels between devices: as JSON.
func clone(t *testing.T, d *Data) *Data {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	c := New()
	if err := json.Unmarshal(b, c); err != nil {
		t.Fatal(err)
	}
	return c
}

func same(t *testing.T, a, b *Data) {
	t.Helper()
	ja, _ := json.Marshal(sorted(a))
	jb, _ := json.Marshal(sorted(b))
	if string(ja) != string(jb) {
		t.Fatalf("sides differ:\n%s\n%s", ja, jb)
	}
}

// sorted orders records by ID: two devices may hold the same records in
// another order, which is no difference.
func sorted(d *Data) *Data {
	c := *d
	c.Todos = append([]*Todo(nil), d.Todos...)
	c.Series = append([]*Series(nil), d.Series...)
	slices.SortFunc(c.Todos, func(a, b *Todo) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(c.Series, func(a, b *Series) int { return strings.Compare(a.ID, b.ID) })
	return &c
}

// sync merges both ways, as a device and the desktop do: the device sends
// its data, the desktop merges it and answers with the result, which the
// device merges into its own copy.
func sync(t *testing.T, phone, pc *Data) {
	t.Helper()
	if _, err := pc.Merge(clone(t, phone)); err != nil {
		t.Fatal(err)
	}
	if _, err := phone.Merge(clone(t, pc)); err != nil {
		t.Fatal(err)
	}
	same(t, phone, pc)
}

func find(d *Data, id string) *Todo {
	for _, t := range d.Todos {
		if t.ID == id {
			return t
		}
	}
	return nil
}

var (
	t1 = t0.Add(time.Hour)
	t2 = t0.Add(2 * time.Hour)
	t3 = t0.Add(3 * time.Hour)
)

func TestMergeNewOnEitherSide(t *testing.T) {
	pc := New()
	pc.Add("vom PC", day("2026-11-28"), t0)
	phone := New()
	phone.Add("vom Handy", day("2026-11-29"), t0)

	sync(t, phone, pc)
	if len(pc.Todos) != 2 {
		t.Fatalf("got %d todos, want 2", len(pc.Todos))
	}
}

func TestMergeLaterEditWins(t *testing.T) {
	pc := New()
	a := pc.Add("Brot", day("2026-11-28"), t0)
	phone := clone(t, pc)

	a.Edit("Brot und Milch", t2)                           // PC, later
	find(phone, a.ID).SetDone(true, day("2026-11-28"), t1) // phone, earlier

	sync(t, phone, pc)
	got := find(phone, a.ID)
	if got.Title != "Brot und Milch" || got.IsDone() {
		t.Fatalf("got %q done=%v, want the PC's later edit whole", got.Title, got.IsDone())
	}
}

func TestMergeDeleteBeatsOlderEdit(t *testing.T) {
	pc := New()
	a := pc.Add("Brot", day("2026-11-28"), t0)
	phone := clone(t, pc)

	a.Edit("Brot!", t1)
	find(phone, a.ID).Delete(t2)

	sync(t, phone, pc)
	if !a.Deleted {
		t.Fatal("the later deletion was lost")
	}
}

func TestMergeEditBeatsOlderDelete(t *testing.T) {
	pc := New()
	a := pc.Add("Brot", day("2026-11-28"), t0)
	phone := clone(t, pc)

	a.Delete(t1)
	find(phone, a.ID).Edit("Brot!", t2)

	sync(t, phone, pc)
	if a.Deleted || a.Title != "Brot!" {
		t.Fatal("the later edit was lost")
	}
}

// Merging keeps the records the interface holds: they are changed in place.
func TestMergeInPlace(t *testing.T) {
	pc := New()
	a := pc.Add("Brot", day("2026-11-28"), t0)
	phone := clone(t, pc)
	find(phone, a.ID).Edit("Brot!", t1)

	if _, err := pc.Merge(phone); err != nil {
		t.Fatal(err)
	}
	if pc.Todos[0] != a || a.Title != "Brot!" {
		t.Fatal("the todo was replaced instead of updated")
	}
}

func TestMergeIdempotent(t *testing.T) {
	pc := New()
	pc.Add("a", day("2026-11-28"), t0)
	phone := New()
	phone.Add("b", day("2026-11-28"), t0)
	sync(t, phone, pc)

	changed, err := pc.Merge(clone(t, phone))
	if err != nil || changed {
		t.Fatalf("second merge changed=%v err=%v, want nothing", changed, err)
	}
}

// Both devices make an instance for the same day of a series; after the
// merge one stays.
func TestMergeDuplicateInstances(t *testing.T) {
	pc := New()
	s := pc.AddSeries("Zähne", Rule{Freq: Daily, Interval: 1}, day("2026-11-27"), "", t0)
	phone := clone(t, pc)

	pc.Generate(day("2026-11-28"), t1)
	phone.Generate(day("2026-11-28"), t2)
	sync(t, phone, pc)

	want(t, pc.On(day("2026-11-28"), day("2026-11-28")), "Zähne <2026-11-27", "Zähne")
	if got := pc.SeriesByID(s.ID).Generated; got != day("2026-11-28") {
		t.Fatalf("generated = %s", got)
	}

	// The next day each makes its own again; still one each.
	pc.Generate(day("2026-11-29"), t3)
	phone.Generate(day("2026-11-29"), t3)
	sync(t, phone, pc)
	want(t, pc.On(day("2026-11-29"), day("2026-11-29")), "Zähne <2026-11-27", "Zähne <2026-11-28", "Zähne")
}

// A day of a series deleted on one device stays deleted, even though the
// other made its own instance of that day.
func TestMergeDeletedInstanceStays(t *testing.T) {
	pc := New()
	pc.AddSeries("Zähne", Rule{Freq: Daily, Interval: 1}, day("2026-11-28"), "", t0)
	phone := clone(t, pc)

	pc.Generate(day("2026-11-28"), t1)
	phone.Generate(day("2026-11-28"), t1)
	for _, x := range phone.Todos {
		x.Delete(t2)
	}
	sync(t, phone, pc)
	want(t, pc.On(day("2026-11-28"), day("2026-11-28")))
}

// A device that was off makes its instances on start; that must not undo a
// change to the series made elsewhere in the meantime.
func TestMergeGenerateIsNoEdit(t *testing.T) {
	pc := New()
	s := pc.AddSeries("Zähne", Rule{Freq: Daily, Interval: 1}, day("2026-11-20"), "", t0)
	phone := clone(t, pc)

	pc.EditSeries(s, "Zähne putzen", s.ParsedRule(), s.Start, "", t1)
	phone.Generate(day("2026-11-28"), t2)
	sync(t, phone, pc)

	if got := phone.SeriesByID(s.ID).Title; got != "Zähne putzen" {
		t.Fatalf("title = %q, want the PC's edit", got)
	}
	if got := pc.SeriesByID(s.ID).Generated; got != day("2026-11-28") {
		t.Fatalf("generated = %s, want the phone's", got)
	}
}

// A device that starts late makes its own instance of a day after the day
// was ticked off or deleted elsewhere. Its fresh instance is no change by
// the user, so it must not win the day back to open.
func TestMergeLateGenerateKeepsChange(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Todo)
		want   []string
	}{
		{"ticked", func(x *Todo) { x.SetDone(true, day("2026-11-28"), t2) }, []string{"Zähne ✓"}},
		{"deleted", func(x *Todo) { x.Delete(t2) }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pc := New()
			pc.AddSeries("Zähne", Rule{Freq: Daily, Interval: 1}, day("2026-11-28"), "", t0)
			phone := clone(t, pc)

			pc.Generate(day("2026-11-28"), t1)
			tc.change(pc.Todos[0])
			phone.Generate(day("2026-11-28"), t3) // the phone is switched on later
			sync(t, phone, pc)

			for _, d := range []*Data{pc, phone} {
				want(t, d.On(day("2026-11-28"), day("2026-11-28")), tc.want...)
			}
			if changed, err := pc.Merge(clone(t, phone)); err != nil || changed {
				t.Fatalf("second merge changed=%v err=%v, want settled", changed, err)
			}
		})
	}
}

func TestMergeNewerVersionRefused(t *testing.T) {
	o := New()
	o.Version = Version + 1
	if _, err := New().Merge(o); err == nil {
		t.Fatal("data of a newer format was merged")
	}
}
