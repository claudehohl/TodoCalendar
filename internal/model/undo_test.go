package model

import "testing"

func TestRevertDelete(t *testing.T) {
	d := New()
	a := d.Add("Brot", day("2026-11-28"), t0)
	u := Remember([]*Todo{a}, nil)
	a.Delete(t1)

	d.Revert(u, t2)
	if a.Deleted || !a.Updated.Equal(t2) {
		t.Fatalf("deleted=%v updated=%v, want back and updated now", a.Deleted, a.Updated)
	}
}

func TestRevertEditLeavesOthers(t *testing.T) {
	d := New()
	a := d.Add("Brot", day("2026-11-28"), t0)
	b := d.Add("Milch", day("2026-11-28"), t0)
	u := Remember([]*Todo{a}, nil)
	a.Edit("Brot!", t1)
	b.Edit("Milch!", t1) // say, from a sync meanwhile

	d.Revert(u, t2)
	if a.Title != "Brot" || b.Title != "Milch!" {
		t.Fatalf("got %q and %q", a.Title, b.Title)
	}
}

// The undo of an edit to a series reaches the other device: it is newer.
func TestRevertSyncs(t *testing.T) {
	pc := New()
	s := pc.AddSeries("Zähne", Rule{Freq: Daily, Interval: 1}, day("2026-11-28"), "", t0)
	pc.Generate(day("2026-11-28"), t0)
	phone := clone(t, pc)

	var inst []*Todo
	for _, x := range pc.Todos {
		inst = append(inst, x)
	}
	u := Remember(inst, []*Series{s})
	pc.EditSeries(s, "Zähne putzen", s.ParsedRule(), s.Start, "", t1)
	sync(t, phone, pc)
	pc.Revert(u, t2)
	sync(t, phone, pc)

	if got := phone.SeriesByID(s.ID).Title; got != "Zähne" {
		t.Fatalf("phone has %q, want the undo", got)
	}
	want(t, phone.On(day("2026-11-28"), day("2026-11-28")), "Zähne")
}
