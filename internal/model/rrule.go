package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Rule says on which days a series falls due. It is stored in the
// RECUR syntax of RFC 5545 (iCalendar's RRULE), so a later web client, or any
// calendar library, reads the same rules. Only a subset is understood:
//
//	FREQ=DAILY[;INTERVAL=n]
//	FREQ=WEEKLY[;INTERVAL=n][;BYDAY=MO,TU,...]
//	FREQ=MONTHLY[;INTERVAL=n][;BYMONTHDAY=d]   d in 1..31 or -1 (last day)
//	FREQ=YEARLY[;INTERVAL=n]
//
// Start and end are not part of the rule; they live on the series (DTSTART
// and UNTIL would carry times, which a day-based app has no use for).
// Without BYDAY or BYMONTHDAY the start day supplies them, as RFC 5545 says.
type Rule struct {
	Freq       Freq
	Interval   int            // 1 or more
	ByDay      []time.Weekday // weekly only, empty: the start's weekday
	ByMonthDay int            // monthly only, 0: the start's day, -1: last day
}

type Freq int

const (
	Daily Freq = iota
	Weekly
	Monthly
	Yearly
)

var freqNames = map[Freq]string{Daily: "DAILY", Weekly: "WEEKLY", Monthly: "MONTHLY", Yearly: "YEARLY"}

var dayNames = []string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"} // time.Weekday order

func ParseRule(s string) (Rule, error) {
	r := Rule{Interval: 1}
	haveFreq := false
	for part := range strings.SplitSeq(strings.TrimPrefix(strings.TrimSpace(s), "RRULE:"), ";") {
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return Rule{}, fmt.Errorf("rule %q: %q is not KEY=VALUE", s, part)
		}
		switch strings.ToUpper(k) {
		case "FREQ":
			found := false
			for f, name := range freqNames {
				if strings.EqualFold(v, name) {
					r.Freq, found = f, true
				}
			}
			if !found {
				return Rule{}, fmt.Errorf("rule %q: unsupported FREQ %q", s, v)
			}
			haveFreq = true
		case "INTERVAL":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return Rule{}, fmt.Errorf("rule %q: bad INTERVAL %q", s, v)
			}
			r.Interval = n
		case "BYDAY":
			for d := range strings.SplitSeq(v, ",") {
				i := slices.Index(dayNames, strings.ToUpper(d))
				if i < 0 {
					return Rule{}, fmt.Errorf("rule %q: bad BYDAY %q", s, d)
				}
				if !slices.Contains(r.ByDay, time.Weekday(i)) {
					r.ByDay = append(r.ByDay, time.Weekday(i))
				}
			}
		case "BYMONTHDAY":
			n, err := strconv.Atoi(v)
			if err != nil || n == 0 || n > 31 || n < -1 {
				return Rule{}, fmt.Errorf("rule %q: unsupported BYMONTHDAY %q", s, v)
			}
			r.ByMonthDay = n
		default:
			return Rule{}, fmt.Errorf("rule %q: unsupported part %q", s, k)
		}
	}
	if !haveFreq {
		return Rule{}, fmt.Errorf("rule %q: no FREQ", s)
	}
	if len(r.ByDay) > 0 && r.Freq != Weekly {
		return Rule{}, fmt.Errorf("rule %q: BYDAY only with FREQ=WEEKLY", s)
	}
	if r.ByMonthDay != 0 && r.Freq != Monthly {
		return Rule{}, fmt.Errorf("rule %q: BYMONTHDAY only with FREQ=MONTHLY", s)
	}
	slices.Sort(r.ByDay)
	return r, nil
}

// String writes the rule back in RRULE syntax, parts in a fixed order.
func (r Rule) String() string {
	var b strings.Builder
	b.WriteString("FREQ=" + freqNames[r.Freq])
	if r.Interval > 1 {
		b.WriteString(";INTERVAL=" + strconv.Itoa(r.Interval))
	}
	if r.Freq == Weekly && len(r.ByDay) > 0 {
		days := slices.Clone(r.ByDay)
		// Monday first reads better and matches what calendars write.
		slices.SortFunc(days, func(a, b time.Weekday) int { return (int(a)+6)%7 - (int(b)+6)%7 })
		names := make([]string, len(days))
		for i, d := range days {
			names[i] = dayNames[d]
		}
		b.WriteString(";BYDAY=" + strings.Join(names, ","))
	}
	if r.Freq == Monthly && r.ByMonthDay != 0 {
		b.WriteString(";BYMONTHDAY=" + strconv.Itoa(r.ByMonthDay))
	}
	return b.String()
}

// Occurs says whether a series with this rule that starts on start falls due
// on day. Days before the start never do.
func (r Rule) Occurs(start, day Day) bool {
	if day < start {
		return false
	}
	iv := max(r.Interval, 1)
	st, dt := start.Time(), day.Time()
	switch r.Freq {
	case Daily:
		return start.DaysUntil(day)%iv == 0
	case Weekly:
		days := r.ByDay
		if len(days) == 0 {
			days = []time.Weekday{st.Weekday()}
		}
		if !slices.Contains(days, dt.Weekday()) {
			return false
		}
		weeks := start.Monday().DaysUntil(day.Monday()) / 7
		return weeks%iv == 0
	case Monthly:
		months := (dt.Year()-st.Year())*12 + int(dt.Month()-st.Month())
		if months%iv != 0 {
			return false
		}
		want := r.ByMonthDay
		if want == 0 {
			want = st.Day()
		}
		if want == -1 {
			return dt.AddDate(0, 0, 1).Day() == 1
		}
		// A 31st in a 30-day month simply does not happen, as in RFC 5545.
		return dt.Day() == want
	case Yearly:
		years := dt.Year() - st.Year()
		// 29 February only comes back in leap years, as in RFC 5545.
		return years%iv == 0 && dt.Month() == st.Month() && dt.Day() == st.Day()
	}
	return false
}

// Between lists the days from first to last (both included) on which the
// rule falls due.
func (r Rule) Between(start, first, last Day) []Day {
	var out []Day
	for d := maxDay(first, start); d <= last; d = d.AddDays(1) {
		if r.Occurs(start, d) {
			out = append(out, d)
		}
	}
	return out
}
