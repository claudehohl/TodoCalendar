package model

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func day(s string) Day {
	d, err := ParseDay(s)
	if err != nil {
		panic(err)
	}
	return d
}

func titles(items []Item) []string {
	var out []string
	for _, it := range items {
		s := it.Title()
		if it.Done() {
			s += " ✓"
		}
		if it.Virtual() {
			s += " ~"
		}
		if !it.Carried.IsZero() {
			s += " <" + string(it.Carried)
		}
		out = append(out, s)
	}
	return out
}

func want(t *testing.T, got []Item, exp ...string) {
	t.Helper()
	if g := titles(got); !slices.Equal(g, exp) {
		t.Fatalf("got %q, want %q", g, exp)
	}
}

func TestDayHelpers(t *testing.T) {
	if got := day("2026-11-28").Monday(); got != "2026-11-23" {
		t.Errorf("Monday of Sat 28.11. = %s", got)
	}
	if got := day("2026-11-23").Monday(); got != "2026-11-23" {
		t.Errorf("Monday of a Monday = %s", got)
	}
	if got := day("2026-11-29").Monday(); got != "2026-11-23" {
		t.Errorf("Monday of a Sunday = %s", got)
	}
	// Across the end of daylight saving (25.10.2026 in Europe) a day stays a day.
	if got := day("2026-10-24").AddDays(2); got != "2026-10-26" {
		t.Errorf("AddDays over DST = %s", got)
	}
	if n := day("2026-02-27").DaysUntil(day("2026-03-02")); n != 3 {
		t.Errorf("DaysUntil = %d", n)
	}
}

func TestDayJSON(t *testing.T) {
	var v struct{ A, B Day }
	if err := json.Unmarshal([]byte(`{"A":"2026-11-28","B":null}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "2026-11-28" || v.B != "" {
		t.Fatalf("%+v", v)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"A":"2026-11-28","B":null}` {
		t.Fatalf("%s", b)
	}
	if err := json.Unmarshal([]byte(`{"A":"28.11.2026"}`), &v); err == nil {
		t.Fatal("bad day accepted")
	}
}

func TestCarryForward(t *testing.T) {
	d := New()
	d.Add("old", day("2026-11-24"), t0)
	d.Add("today", day("2026-11-28"), t0.Add(time.Second))
	d.Add("future", day("2026-12-01"), t0)
	today := day("2026-11-28")

	want(t, d.On(today, today), "today", "old <2026-11-24")
	want(t, d.On(day("2026-11-24"), today)) // its own day is empty now
	want(t, d.On(day("2026-12-01"), today), "future")

	// Opened a week later: everything still open stands on that day.
	later := day("2026-12-05")
	want(t, d.On(later, later), "future <2026-12-01", "today <2026-11-28", "old <2026-11-24")
}

func TestDoneStays(t *testing.T) {
	d := New()
	a := d.Add("a", day("2026-11-20"), t0)
	b := d.Add("b", day("2026-11-28"), t0)
	today := day("2026-11-28")
	a.SetDone(true, today, t0)

	// a was planned for the 20th but done on the 28th: it is on the 28th.
	want(t, d.On(today, today), "b", "a ✓")
	want(t, d.On(day("2026-11-20"), today))

	next := day("2026-11-29")
	want(t, d.On(next, next), "b <2026-11-28")
	want(t, d.On(today, next), "a ✓")

	b.SetDone(true, next, t0)
	a.SetDone(false, next, t0) // opened again: carried like any open todo
	want(t, d.On(next, next), "a <2026-11-20", "b ✓")
}

func TestMove(t *testing.T) {
	d := New()
	a := d.Add("a", day("2026-11-25"), t0)
	today := day("2026-11-28")
	if err := a.Move(day("2026-11-27"), today, t0); err != ErrPast {
		t.Fatalf("move into the past: %v", err)
	}
	if err := a.Move(day("2026-12-03"), today, t0); err != nil {
		t.Fatal(err)
	}
	want(t, d.On(today, today))
	want(t, d.On(day("2026-12-03"), today), "a")
}

func TestDeleted(t *testing.T) {
	d := New()
	a := d.Add("a", day("2026-11-28"), t0)
	a.Delete(t0)
	want(t, d.On(day("2026-11-28"), day("2026-11-28")))
}

func TestSeriesEachMissedDayStays(t *testing.T) {
	d := New()
	r, _ := ParseRule("FREQ=DAILY")
	s := d.AddSeries("water", r, day("2026-11-25"), "", t0)

	today := day("2026-11-28")
	if n := d.Generate(today, t0); n != 4 {
		t.Fatalf("generated %d, want 4", n)
	}
	want(t, d.On(today, today),
		"water <2026-11-25", "water <2026-11-26", "water <2026-11-27", "water")
	// Generating again the same day makes nothing new.
	if n := d.Generate(today, t0); n != 0 {
		t.Fatalf("second run made %d", n)
	}
	// Future days show without being stored.
	want(t, d.On(day("2026-11-30"), today), "water ~")

	// Tick two off, delete one, then two days pass.
	items := d.On(today, today)
	items[0].Todo.SetDone(true, today, t0)
	items[3].Todo.SetDone(true, today, t0)
	items[1].Todo.Delete(t0)
	later := day("2026-11-30")
	if n := d.Generate(later, t0); n != 2 {
		t.Fatalf("generated %d, want 2", n)
	}
	want(t, d.On(later, later), "water <2026-11-27", "water <2026-11-29", "water")
	want(t, d.On(today, later), "water ✓", "water ✓")

	// Ending the series stops it after that day.
	s.End(later, t0)
	want(t, d.On(day("2026-12-01"), later))
	if n := d.Generate(day("2026-12-04"), t0); n != 0 {
		t.Fatalf("ended series made %d", n)
	}
}

func TestSeriesFutureDayMaterialized(t *testing.T) {
	d := New()
	r, _ := ParseRule("FREQ=WEEKLY;BYDAY=MO")
	d.AddSeries("bins", r, day("2026-11-01"), "", t0)
	today := day("2026-11-28")
	d.Generate(today, t0)
	want(t, d.On(today, today), "bins <2026-11-02", "bins <2026-11-09", "bins <2026-11-16", "bins <2026-11-23")

	mon := day("2026-11-30")
	items := d.On(mon, today)
	want(t, items, "bins ~")
	// Moving a future day of a series makes it real, and the series does
	// not make that day a second time when it comes.
	todo := d.Real(items[0], t0)
	if err := todo.Move(day("2026-12-02"), today, t0); err != nil {
		t.Fatal(err)
	}
	want(t, d.On(mon, today))
	want(t, d.On(day("2026-12-02"), today), "bins")
	if n := d.Generate(day("2026-12-01"), t0); n != 0 {
		t.Fatalf("made %d, want 0", n)
	}

	// Ticked off ahead of time: it shows on the day it was done.
	todo.SetDone(true, today, t0)
	want(t, d.On(day("2026-12-02"), today))
}

func TestDoneAllAndEditSeries(t *testing.T) {
	d := New()
	r, _ := ParseRule("FREQ=DAILY")
	s := d.AddSeries("x", r, day("2026-11-26"), "", t0)
	today := day("2026-11-28")
	d.Generate(today, t0)
	d.On(today, today)[0].Todo.SetDone(true, today, t0)
	d.EditSeries(s, "y", r, s.Start, "", t0)
	want(t, d.On(today, today), "y <2026-11-27", "y", "x ✓")
	if n := d.DoneAll(s, today, t0); n != 2 {
		t.Fatalf("DoneAll = %d", n)
	}
	want(t, d.On(today, today), "x ✓", "y ✓", "y ✓")
}

func TestRuleParseString(t *testing.T) {
	for in, out := range map[string]string{
		"FREQ=DAILY":                            "FREQ=DAILY",
		"RRULE:FREQ=DAILY;INTERVAL=1":           "FREQ=DAILY",
		"freq=weekly;byday=th,mo":               "FREQ=WEEKLY;BYDAY=MO,TH",
		"FREQ=WEEKLY;BYDAY=SU,MO":               "FREQ=WEEKLY;BYDAY=MO,SU",
		"FREQ=MONTHLY;BYMONTHDAY=-1":            "FREQ=MONTHLY;BYMONTHDAY=-1",
		"FREQ=YEARLY;INTERVAL=2":                "FREQ=YEARLY;INTERVAL=2",
		"FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=15": "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=15",
	} {
		r, err := ParseRule(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if r.String() != out {
			t.Errorf("%s -> %s, want %s", in, r.String(), out)
		}
	}
	for _, bad := range []string{"", "FREQ=HOURLY", "FREQ=DAILY;INTERVAL=0", "FREQ=DAILY;BYDAY=MO",
		"FREQ=WEEKLY;BYDAY=XX", "FREQ=MONTHLY;BYMONTHDAY=32", "FREQ=DAILY;COUNT=3", "INTERVAL=2"} {
		if _, err := ParseRule(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func occurrences(t *testing.T, rule, start, first, last string) string {
	t.Helper()
	r, err := ParseRule(rule)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range r.Between(day(start), day(first), day(last)) {
		out = append(out, string(d)[5:])
	}
	return strings.Join(out, " ")
}

func TestRuleOccurrences(t *testing.T) {
	cases := []struct{ rule, start, first, last, want string }{
		{"FREQ=DAILY;INTERVAL=3", "2026-11-28", "2026-11-01", "2026-12-06", "11-28 12-01 12-04"},
		// Without BYDAY the start's weekday (Saturday).
		{"FREQ=WEEKLY", "2026-11-28", "2026-11-28", "2026-12-13", "11-28 12-05 12-12"},
		// Every second week, counted from the start's week, Monday first.
		{"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,SU", "2026-11-25", "2026-11-23", "2026-12-14",
			"11-29 12-07 12-13"},
		// The 31st skips short months, as in RFC 5545.
		{"FREQ=MONTHLY", "2026-01-31", "2026-01-01", "2026-05-31", "01-31 03-31 05-31"},
		{"FREQ=MONTHLY;BYMONTHDAY=-1", "2028-01-10", "2028-01-01", "2028-04-30", "01-31 02-29 03-31 04-30"},
		{"FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=5", "2026-11-28", "2026-11-01", "2027-03-31", "01-05 03-05"},
		{"FREQ=YEARLY", "2026-03-01", "2026-01-01", "2028-12-31", "03-01 03-01 03-01"},
	}
	for _, c := range cases {
		if got := occurrences(t, c.rule, c.start, c.first, c.last); got != c.want {
			t.Errorf("%s from %s: got %q, want %q", c.rule, c.start, got, c.want)
		}
	}
	// 29 February comes back only in leap years.
	r, _ := ParseRule("FREQ=YEARLY")
	got := r.Between(day("2028-02-29"), day("2028-01-01"), day("2032-12-31"))
	if !slices.Equal(got, []Day{"2028-02-29", "2032-02-29"}) {
		t.Errorf("leap day: %v", got)
	}
}

func TestCheck(t *testing.T) {
	d := &Data{Version: 2}
	if err := d.Check(); err == nil {
		t.Error("newer version accepted")
	}
	d = &Data{Series: []*Series{{Title: "s", Rule: "FREQ=SOMETIMES", Start: "2026-11-01"}}}
	if err := d.Check(); err == nil {
		t.Error("bad rule accepted")
	}
	d = &Data{}
	if err := d.Check(); err != nil || d.Version != Version {
		t.Errorf("empty data: %v, version %d", err, d.Version)
	}
}

func TestNewID(t *testing.T) {
	a, b := NewID(), NewID()
	if a == b || len(a) != 36 || a[14] != '4' {
		t.Errorf("ids %s %s", a, b)
	}
}

func TestReorder(t *testing.T) {
	d := New()
	today := day("2026-11-28")
	c := d.Add("c", today, t0)
	b := d.Add("b", today, t0)
	a := d.Add("a", day("2026-11-27"), t0)
	want(t, d.On(today, today), "a <2026-11-27", "b", "c")

	d.Reorder(today, today, []*Todo{c}, 0, t0)
	want(t, d.On(today, today), "c", "a <2026-11-27", "b")
	d.Reorder(today, today, []*Todo{c}, 99, t0) // past the end: to the bottom
	want(t, d.On(today, today), "a <2026-11-27", "b", "c")
	d.Reorder(today, today, []*Todo{a}, 1, t0)
	want(t, d.On(today, today), "b", "a <2026-11-27", "c")

	// A new todo goes to the top; done ones stay below the open ones.
	d.Add("new", today, t0)
	b.SetDone(true, today, t0)
	want(t, d.On(today, today), "new", "a <2026-11-27", "c", "b ✓")
}

func TestNewTodoOnTop(t *testing.T) {
	d := New()
	today, next := day("2026-11-28"), day("2026-11-29")
	r, _ := ParseRule("FREQ=DAILY")
	d.AddSeries("water", r, today, "", t0)
	d.Generate(today, t0)
	d.Add("unranked", today, t0).Rank = 0
	d.Add("first", today, t0)
	d.Add("second", today, t0) // the latest one stands above the earlier
	want(t, d.On(today, today), "second", "first", "unranked", "water")

	// The days a series makes later go to the bottom.
	d.Generate(next, t0)
	want(t, d.On(next, next), "second <2026-11-28", "first <2026-11-28", "unranked <2026-11-28",
		"water <2026-11-28", "water")
}

func TestUnrankedKeepsOldOrder(t *testing.T) {
	// Data from before ranks: everything 0, ordered by planned day.
	d := New()
	today := day("2026-11-28")
	x := d.Add("x", today, t0)
	y := d.Add("y", day("2026-11-25"), t0)
	x.Rank, y.Rank = 0, 0
	want(t, d.On(today, today), "y <2026-11-25", "x")
}

func TestReorderGroup(t *testing.T) {
	d := New()
	today := day("2026-11-28")
	var ts []*Todo
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		ts = append(ts, d.Add(n, today, t0))
	}
	d.Reorder(today, today, ts, 0, t0)
	// b and d to the top, keeping their order.
	d.Reorder(today, today, []*Todo{ts[1], ts[3]}, 0, t0)
	want(t, d.On(today, today), "b", "d", "a", "c", "e")
	// Both after c: three others remain (a, c, e), so position 2.
	d.Reorder(today, today, []*Todo{ts[1], ts[3]}, 2, t0)
	want(t, d.On(today, today), "a", "c", "b", "d", "e")
}

func TestUrgency(t *testing.T) {
	d := New()
	for title, u := range map[string]int{"Brot": 0, "Brot!": 1, "!Steuern": 1, "Steuern!!": 2, "A! B! C!": 2} {
		it := Item{Todo: d.Add(title, day("2026-11-28"), t0)}
		if got := it.Urgency(); got != u {
			t.Errorf("%q: urgency %d, want %d", title, got, u)
		}
	}
	done := d.Add("Steuern!!", day("2026-11-28"), t0)
	done.SetDone(true, day("2026-11-28"), t0)
	if got := (Item{Todo: done}).Urgency(); got != 0 {
		t.Errorf("done todo: urgency %d, want 0", got)
	}
}
