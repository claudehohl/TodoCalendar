package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// Day is a calendar date as "2006-01-02", with no time and no zone.
//
// A todo belongs to a day the way a page belongs to a diary, not to an
// instant: "Saturday" on the PC and "Saturday" on a phone in another time
// zone are the same Saturday. Storing timestamps would make the day depend on
// where it is read. As text the format also sorts and compares correctly, so
// plain string comparison orders days.
//
// The zero value "" means "no day" and is written to JSON as null.
type Day string

const dayLayout = "2006-01-02"

// ParseDay checks and normalises a day.
func ParseDay(s string) (Day, error) {
	t, err := time.ParseInLocation(dayLayout, s, time.UTC)
	if err != nil {
		return "", fmt.Errorf("invalid day %q: %w", s, err)
	}
	return DayOf(t), nil
}

// DayOf is the day a time falls on in that time's own location.
func DayOf(t time.Time) Day {
	return Day(t.Format(dayLayout))
}

// Today is the local day now.
func Today() Day {
	return DayOf(time.Now())
}

// Time is midnight UTC of the day. Day arithmetic happens in UTC so that
// daylight saving changes never make a day 23 or 25 hours long.
func (d Day) Time() time.Time {
	t, err := time.ParseInLocation(dayLayout, string(d), time.UTC)
	if err != nil {
		panic(fmt.Sprintf("model: invalid day %q", string(d)))
	}
	return t
}

func (d Day) IsZero() bool { return d == "" }

func (d Day) AddDays(n int) Day { return DayOf(d.Time().AddDate(0, 0, n)) }

func (d Day) Weekday() time.Weekday { return d.Time().Weekday() }

// Before and After compare days; the text format makes this a string
// comparison.
func (d Day) Before(o Day) bool { return d < o }
func (d Day) After(o Day) bool  { return d > o }

// DaysUntil counts the days from d to o (negative if o is earlier).
func (d Day) DaysUntil(o Day) int {
	return int(o.Time().Sub(d.Time()).Hours() / 24)
}

// Monday is the Monday of d's week. Weeks start on Monday, as in RFC 5545's
// default WKST and in German calendars.
func (d Day) Monday() Day {
	back := (int(d.Weekday()) + 6) % 7
	return d.AddDays(-back)
}

func maxDay(a, b Day) Day {
	if a > b {
		return a
	}
	return b
}

func (d Day) MarshalJSON() ([]byte, error) {
	if d == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(d))
}

func (d *Day) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*d = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "" {
		*d = ""
		return nil
	}
	p, err := ParseDay(s)
	if err != nil {
		return err
	}
	*d = p
	return nil
}
