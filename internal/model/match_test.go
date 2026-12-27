package model

import (
	"testing"
	"time"
)

func TestMatches(t *testing.T) {
	today := day("2026-11-28")
	d := New()
	d.Add("Brot kaufen", day("2026-12-02"), t0)
	d.Add("brot backen", day("2026-11-20"), t0) // carried: shows today
	done := d.Add("Brot essen", today, t0)
	done.SetDone(true, today, t0)
	gone := d.Add("Brotkasten", today, t0)
	gone.Delete(t0)
	d.Add("Milch", today, t0)
	d.AddSeries("Brot holen", Rule{Freq: Weekly, Interval: 1, ByDay: []time.Weekday{time.Wednesday}}, day("2026-11-25"), "", t0) // Wednesdays
	d.Generate(today, t0)

	got := d.Matches("BROT", today, 10)
	// The series' instance of 25 November is open and carried, so its next
	// day is today.
	want := []Match{
		{Title: "brot backen", Day: today},
		{Title: "Brot kaufen", Day: day("2026-12-02")},
		{Title: "Brot holen", Day: today, Series: true},
	}
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			t.Errorf("missing %+v in %+v", w, got)
		}
	}
	if got := d.Matches("brot", today, 1); len(got) != 1 {
		t.Errorf("limit: got %d", len(got))
	}
	if got := d.Matches("  ", today, 5); got != nil {
		t.Errorf("empty query: got %+v", got)
	}
}

// A series without an open instance offers the next day its rule makes.
func TestMatchesSeriesNextDay(t *testing.T) {
	today := day("2026-11-28") // a Saturday
	d := New()
	d.AddSeries("Sport", Rule{Freq: Weekly, Interval: 1, ByDay: []time.Weekday{time.Monday}}, day("2026-11-30"), "", t0) // Mondays from 30 Nov
	d.Generate(today, t0)
	got := d.Matches("sport", today, 5)
	if len(got) != 1 || got[0].Day != day("2026-11-30") {
		t.Fatalf("got %+v", got)
	}
}
