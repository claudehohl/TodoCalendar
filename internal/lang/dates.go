package lang

import (
	"errors"
	"strings"
	"time"

	"todocalendar/internal/model"
)

// Go's time package knows only English names, and languages also order a
// date differently. So names and patterns are both texts of the
// translation.

var weekdayKeys = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
var monthKeys = [13]string{"", "january", "february", "march", "april", "may", "june", "july",
	"august", "september", "october", "november", "december"}

// WeekOrder is time.Weekday from Monday on, for headers and check boxes. The
// week starts on Monday in every language: the calendar's weeks do
// (model.Day.Monday).
var WeekOrder = [7]time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday,
	time.Friday, time.Saturday, time.Sunday}

// WeekdayShort is "Mon". The names of a language are all different (a test
// checks it): the series dialog tells its check boxes apart by them.
func WeekdayShort(w time.Weekday) string { return T("weekday." + weekdayKeys[w] + ".short") }

// Month is "November".
func Month(m time.Month) string { return T("month." + monthKeys[m]) }

// day fills one of the date patterns. Each gets every part of the date, so a
// translation may use what is usual in its language.
func day(key string, d model.Day) string {
	t := d.Time()
	return T(key,
		"Weekday", T("weekday."+weekdayKeys[t.Weekday()]),
		"WeekdayShort", WeekdayShort(t.Weekday()),
		"Day", t.Day(),
		"Month", Month(t.Month()),
		"MonthShort", T("month."+monthKeys[t.Month()]+".short"),
		"MonthNumber", int(t.Month()),
		"Year", t.Year())
}

// LongDay is "Saturday, 28 November", with the year only if it is not the
// current one.
func LongDay(d, today model.Day) string {
	if d.Time().Year() != today.Time().Year() {
		return day("date.longYear", d)
	}
	return day("date.long", d)
}

// ShortDay is "Mon 23 Nov".
func ShortDay(d model.Day) string { return day("date.short", d) }

// MonthAndYear is "November 2026".
func MonthAndYear(d model.Day) string { return day("period.month", d) }

// Week is "23–29 November 2026", with both months or years where the week
// has two.
func Week(first, last model.Day) string {
	f, l := first.Time(), last.Time()
	key := "period.week"
	switch {
	case f.Year() != l.Year():
		key = "period.weekTwoYears"
	case f.Month() != l.Month():
		key = "period.weekTwoMonths"
	}
	return T(key,
		"FromDay", f.Day(), "FromMonth", Month(f.Month()), "FromYear", f.Year(),
		"ToDay", l.Day(), "ToMonth", Month(l.Month()), "ToYear", l.Year())
}

// layout turns the translation's DD, MM and YYYY into a layout of Go's time
// package.
func layout(dd, mm, yyyy string) string {
	return strings.NewReplacer("DD", dd, "MM", mm, "YYYY", yyyy).Replace(T("date.input"))
}

// NumericDay is a day as the date fields show and accept it.
func NumericDay(d model.Day) string { return d.Time().Format(layout("02", "01", "2006")) }

// ParseDay reads a date field: the language's own format, with or without
// leading zeros, and "2026-11-28" in every language.
func ParseDay(s string) (model.Day, error) {
	s = strings.TrimSpace(s)
	if d, err := model.ParseDay(s); err == nil {
		return d, nil
	}
	layouts := []string{layout("2", "1", "2006")}
	// Two digits for the year only where it stands last: "26-11-28" could
	// be meant either way round.
	if strings.HasSuffix(T("date.input"), "YYYY") {
		layouts = append(layouts, layout("2", "1", "06"))
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return model.DayOf(t), nil
		}
	}
	return "", errors.New(T("date.invalid", "Text", s, "Format", T("date.inputHint")))
}

// DescribeRule says what a rule does: "every Mon, Thu", "every 2 weeks on
// Mon", "monthly on the last day".
//
// An interval of 1 has texts of its own rather than the plural form "one":
// in some languages that form also stands for 21 or 31.
func DescribeRule(r model.Rule, start model.Day) string {
	say := func(key string, args ...any) string {
		if r.Interval == 1 {
			return T(key, args...)
		}
		return N(key+"N", r.Interval, args...)
	}
	t := start.Time()
	switch r.Freq {
	case model.Daily:
		return say("rule.daily")
	case model.Weekly:
		days := r.ByDay
		if len(days) == 0 {
			days = []time.Weekday{start.Weekday()}
		}
		var names []string
		for _, w := range WeekOrder {
			for _, d := range days {
				if d == w {
					names = append(names, WeekdayShort(w))
				}
			}
		}
		return say("rule.weekly", "Days", strings.Join(names, ", "))
	case model.Monthly:
		switch {
		case r.ByMonthDay == -1:
			return say("rule.monthlyLast")
		case r.ByMonthDay > 0:
			return say("rule.monthly", "Day", r.ByMonthDay)
		}
		return say("rule.monthly", "Day", t.Day())
	case model.Yearly:
		return say("rule.yearly", "Day", t.Day(), "Month", Month(t.Month()))
	}
	return r.String()
}
