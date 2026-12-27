// Package model holds the data and every rule of the app: where a todo
// shows, how open todos are carried to today, how series make their
// instances. Nothing here knows about Fyne or files, so the rules are tested
// on their own and a later web server can use them unchanged.
package model

import (
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Version is the format version of Data. A file with a higher version was
// written by a newer program and is not touched.
const Version = 1

// Data is everything that is stored: the whole file.
type Data struct {
	Version int       `json:"version"`
	Todos   []*Todo   `json:"todos"`
	Series  []*Series `json:"series"`
}

// Todo is one thing to do on one day.
//
// Date is the day it is planned for. While it is open and Date has passed,
// it shows on today instead: carrying it forward is a rule of the view, not
// a change to the data, so it holds however long the app was closed. Done is
// the day it was ticked off; from then on it stays on that day.
type Todo struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  Day    `json:"date"`
	Done  Day    `json:"done"`

	// Series and Occurrence are set on an instance of a series: the series'
	// ID and the day the rule made it for. Together they are unique, so a
	// series never makes the same instance twice, even after it was moved
	// or deleted.
	Series     *string `json:"series"`
	Occurrence Day     `json:"occurrence"`

	// Deleted todos are kept as tombstones. A series must not make them
	// again, and syncing with another device later has to learn of the
	// deletion.
	Deleted bool `json:"deleted"`

	// Rank orders the open todos of a day: lower first. A todo the user adds
	// gets one less than the lowest, so it goes to the top; a day of a series
	// one more than the highest, so it goes to the bottom. Reorder renumbers
	// a day when a todo is dragged to another place. 0 means "never ranked"
	// (data from before ranks), which keeps the old order: planned day, then
	// creation.
	Rank float64 `json:"rank"`

	Created time.Time `json:"created"`
	// Updated is when the user last changed the todo. It is zero on an
	// instance a series made that nobody has touched (see Generate).
	Updated time.Time `json:"updated"`
}

// Series is a recurring todo: a rule and the days it runs.
type Series struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Rule  string `json:"rule"` // RRULE syntax, see Rule
	Start Day    `json:"start"`
	Until Day    `json:"until"` // last possible day, "" for open-ended

	// Generated is the last day for which instances were made. Days up to
	// it are real todos; later days are only shown, see Data.On.
	Generated Day `json:"generated"`

	Deleted bool      `json:"deleted"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

func New() *Data { return &Data{Version: Version} }

// NewID makes a random UUID (version 4). Random IDs need no counter, so two
// devices can create todos at the same time without clashing.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Check makes sure loaded data can be used: a known version, parseable
// rules. It also fills in what an older or hand-edited file may lack.
func (d *Data) Check() error {
	if d.Version > Version {
		return fmt.Errorf("data has format version %d, this program knows up to %d", d.Version, Version)
	}
	d.Version = Version
	for _, s := range d.Series {
		if _, err := ParseRule(s.Rule); err != nil {
			return fmt.Errorf("series %q: %w", s.Title, err)
		}
		if s.Start.IsZero() {
			return fmt.Errorf("series %q has no start day", s.Title)
		}
	}
	for _, t := range d.Todos {
		if t.Date.IsZero() {
			return fmt.Errorf("todo %q has no day", t.Title)
		}
	}
	return nil
}

// --- todos ----------------------------------------------------------------

func (d *Data) Add(title string, day Day, now time.Time) *Todo {
	t := &Todo{ID: NewID(), Title: title, Date: day, Rank: d.topRank(), Created: now, Updated: now}
	d.Todos = append(d.Todos, t)
	return t
}

// SetDone ticks a todo off today, or opens it again. Opened again, it is
// carried forward like any open todo.
func (t *Todo) SetDone(done bool, today Day, now time.Time) {
	if done {
		t.Done = today
	} else {
		t.Done = ""
	}
	t.Updated = now
}

var ErrPast = errors.New("a todo can only be moved to today or later")

// Move plans an open todo for another day. A day in the past is refused:
// the todo would be carried straight back to today.
func (t *Todo) Move(to, today Day, now time.Time) error {
	if to < today {
		return ErrPast
	}
	t.Date = to
	t.Updated = now
	return nil
}

func (t *Todo) Edit(title string, now time.Time) {
	t.Title, t.Updated = title, now
}

func (t *Todo) Delete(now time.Time) {
	t.Deleted, t.Updated = true, now
}

func (t *Todo) IsDone() bool { return !t.Done.IsZero() }

// ShowsOn is the day the todo appears on: the day it was done, else its
// planned day, but never before today.
func (t *Todo) ShowsOn(today Day) Day {
	if t.IsDone() {
		return t.Done
	}
	return maxDay(t.Date, today)
}

// --- series ---------------------------------------------------------------

func (d *Data) AddSeries(title string, rule Rule, start Day, until Day, now time.Time) *Series {
	s := &Series{ID: NewID(), Title: title, Rule: rule.String(),
		Start: start, Until: until, Generated: start.AddDays(-1), Created: now, Updated: now}
	d.Series = append(d.Series, s)
	return s
}

func (s *Series) ParsedRule() Rule {
	r, err := ParseRule(s.Rule)
	if err != nil {
		// Check refuses data with bad rules, and the app writes only good
		// ones, so this is a programming error.
		panic(err)
	}
	return r
}

// Occurs says whether the series falls due on a day, start and end included.
func (s *Series) Occurs(day Day) bool {
	if s.Deleted || (!s.Until.IsZero() && day > s.Until) {
		return false
	}
	return s.ParsedRule().Occurs(s.Start, day)
}

// SeriesByID finds a series, nil if there is none.
func (d *Data) SeriesByID(id string) *Series {
	for _, s := range d.Series {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (d *Data) instance(s *Series, occ Day) *Todo {
	for _, t := range d.Todos {
		if t.Series != nil && *t.Series == s.ID && t.Occurrence == occ {
			return t
		}
	}
	return nil
}

// Materialize turns a day of a series into a real todo, or returns the one
// that is already there. Used for each due day up to today, and for a future
// day the moment it is ticked off or moved.
func (d *Data) Materialize(s *Series, occ Day, now time.Time) *Todo {
	if t := d.instance(s, occ); t != nil {
		return t
	}
	id := s.ID
	t := &Todo{ID: NewID(), Title: s.Title, Date: occ, Rank: d.nextRank(),
		Series: &id, Occurrence: occ, Created: now, Updated: now}
	d.Todos = append(d.Todos, t)
	return t
}

// Generate makes an instance for every due day of every series up to today
// that has none yet, and reports how many it made. Each missed day gets its
// own instance: a daily todo left for three days stands there three times.
func (d *Data) Generate(today Day, now time.Time) int {
	n := 0
	for _, s := range d.Series {
		if s.Deleted || s.Generated >= today {
			continue
		}
		last := today
		if !s.Until.IsZero() && s.Until < last {
			last = s.Until
		}
		from := maxDay(s.Start, s.Generated.AddDays(1))
		for _, occ := range s.ParsedRule().Between(s.Start, from, last) {
			if d.instance(s, occ) == nil {
				// No change by the user: zero Updated, so that any real
				// change to this day wins over it. Each device makes its
				// own instance; one switched on after the day was ticked
				// off elsewhere would otherwise win it back to open
				// (dedupe keeps the later one).
				d.Materialize(s, occ, now).Updated = time.Time{}
				n++
			}
		}
		// Not an edit, so Updated stays: a device that was off for a week
		// would otherwise win the series over a real change made elsewhere
		// meanwhile. Merge takes the larger Generated on its own.
		s.Generated = today
	}
	return n
}

// EditSeries changes a series. Its open instances take the new title and
// along, done ones keep what they were done as. A new rule applies to
// days not yet generated.
func (d *Data) EditSeries(s *Series, title string, rule Rule, start, until Day, now time.Time) {
	for _, t := range d.Todos {
		if t.Series != nil && *t.Series == s.ID && !t.IsDone() && !t.Deleted {
			t.Title, t.Updated = title, now
		}
	}
	// Days already generated stay as they are, even if the new start or rule
	// would not have made them: nothing done is taken away, and nothing is
	// made up for days that have passed.
	s.Title, s.Rule, s.Start, s.Until, s.Updated = title, rule.String(), start, until, now
}

// EndSeries stops a series after today. Instances already made stay.
func (s *Series) End(today Day, now time.Time) {
	s.Until, s.Updated = today, now
}

// DoneAll ticks off every open instance of a series and reports how many.
func (d *Data) DoneAll(s *Series, today Day, now time.Time) int {
	n := 0
	for _, t := range d.Todos {
		if t.Series != nil && *t.Series == s.ID && !t.IsDone() && !t.Deleted && t.Date <= today {
			t.SetDone(true, today, now)
			n++
		}
	}
	return n
}

// --- the view -------------------------------------------------------------

// Item is one line on a day: a real todo, or a future day of a series that
// is not stored yet (Todo is nil, Series and Occurrence say which).
type Item struct {
	Todo       *Todo
	Series     *Series
	Occurrence Day

	// Carried is the planned day of an open todo shown on today because
	// that day has passed; "" otherwise.
	Carried Day
}

func (it Item) Virtual() bool { return it.Todo == nil }

func (it Item) Title() string {
	if it.Todo != nil {
		return it.Todo.Title
	}
	return it.Series.Title
}

func (it Item) Done() bool { return it.Todo != nil && it.Todo.IsDone() }

// Urgency is how loudly an open todo is shown: 0 normal, 1 with one "!"
// in its title, 2 with two or more. A done todo is no longer urgent.
func (it Item) Urgency() int {
	if it.Done() {
		return 0
	}
	return min(strings.Count(it.Title(), "!"), 2)
}

// On lists what shows on a day: todos done that day, open todos planned for
// it (on today also every open todo from earlier days), and on days after
// today the days of series that are not stored yet.
//
// Open ones come first, by rank and then by planned day, then the done ones
// in the order they were ticked.
func (d *Data) On(day, today Day) []Item {
	var items []Item
	for _, t := range d.Todos {
		if t.Deleted || t.ShowsOn(today) != day {
			continue
		}
		it := Item{Todo: t, Occurrence: t.Occurrence}
		if t.Series != nil {
			it.Series = d.SeriesByID(*t.Series)
		}
		if !t.IsDone() && t.Date < today {
			it.Carried = t.Date
		}
		items = append(items, it)
	}
	if day > today {
		for _, s := range d.Series {
			if day > s.Generated && s.Occurs(day) && d.instance(s, day) == nil {
				items = append(items, Item{Series: s, Occurrence: day})
			}
		}
	}
	slices.SortStableFunc(items, func(a, b Item) int {
		if a.Done() != b.Done() {
			if a.Done() {
				return 1
			}
			return -1
		}
		if a.Done() {
			return a.Todo.Updated.Compare(b.Todo.Updated)
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(planned(a), planned(b)), created(a).Compare(created(b)))
	})
	return items
}

// rank of an item; a future day of a series not stored yet comes after
// everything ranked.
func rank(it Item) float64 {
	if it.Todo != nil {
		return it.Todo.Rank
	}
	return math.MaxFloat64
}

// topRank puts a new todo above all others: what comes to mind is often what
// is done next. It is always below 0, so 0 keeps meaning "never ranked".
func (d *Data) topRank() float64 {
	r := 0.0
	for _, t := range d.Todos {
		r = min(r, t.Rank)
	}
	return r - 1
}

// nextRank puts a day of a series below all others: at the top, the daily
// ones would push down every morning what the user has put in order.
func (d *Data) nextRank() float64 {
	r := 0.0
	for _, t := range d.Todos {
		r = max(r, t.Rank)
	}
	return r + 1
}

// Reorder puts open todos at position to among the other open todos shown
// on day (0 is the top; counted without the todos being moved) and numbers
// them all 1, 2, 3... in the new order. The moved todos keep their order
// among themselves. Only todos whose rank changes are touched. Days of a
// series not stored yet are left out: they are not real todos and sort
// after all others anyway.
func (d *Data) Reorder(day, today Day, moved []*Todo, to int, now time.Time) {
	var order []*Todo
	for _, it := range d.On(day, today) {
		if it.Todo != nil && !it.Done() && !slices.Contains(moved, it.Todo) {
			order = append(order, it.Todo)
		}
	}
	to = max(0, min(to, len(order)))
	order = slices.Insert(order, to, moved...)
	for i, x := range order {
		if r := float64(i + 1); x.Rank != r {
			x.Rank, x.Updated = r, now
		}
	}
}

func planned(it Item) Day {
	if it.Todo != nil {
		return it.Todo.Date
	}
	return it.Occurrence
}

func created(it Item) time.Time {
	if it.Todo != nil {
		return it.Todo.Created
	}
	return it.Series.Created
}

// Real returns the todo behind an item, making it first if the item is a
// future day of a series.
func (d *Data) Real(it Item, now time.Time) *Todo {
	if it.Todo != nil {
		return it.Todo
	}
	return d.Materialize(it.Series, it.Occurrence, now)
}
