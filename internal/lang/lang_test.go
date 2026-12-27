package lang

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"todocalendar/internal/model"
	"todocalendar/translations"
)

// load reads a file as a flat map: a text with plural forms gives one entry
// per form, "drag.todos" becoming "drag.todos#one" and "drag.todos#other".
func load(t *testing.T, code string) map[string]string {
	t.Helper()
	b, err := fs.ReadFile(translations.Files, code+".json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("translations/%s.json is no valid JSON: %v", code, err)
	}
	out := map[string]string{}
	for k, v := range raw {
		switch v := v.(type) {
		case string:
			out[k] = v
		case map[string]any:
			for form, s := range v {
				if !slices.Contains([]string{"zero", "one", "two", "few", "many", "other"}, form) {
					t.Errorf("%s: %q has the unknown plural form %q", code, k, form)
				}
				out[k+"#"+form], _ = s.(string)
			}
			if out[k+"#other"] == "" {
				t.Errorf("%s: %q lacks the plural form \"other\"", code, k)
			}
		default:
			t.Errorf("%s: %q is neither a text nor a set of plural forms", code, k)
		}
	}
	return out
}

var placeholder = regexp.MustCompile(`\{\{\.(\w+)\}\}`)

func placeholders(s string) []string {
	set := map[string]bool{}
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		set[m[1]] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// The dates may use any part, whatever English uses.
var dateParts = []string{"Weekday", "WeekdayShort", "Day", "Month", "MonthShort", "MonthNumber", "Year"}
var weekParts = []string{"FromDay", "FromMonth", "FromYear", "ToDay", "ToMonth", "ToYear"}

// allowed are the placeholders the program fills in for a key.
func allowed(key string, en map[string]string) []string {
	base, _, plural := strings.Cut(key, "#")
	switch {
	case strings.HasPrefix(base, "date.long"), base == "date.short", base == "period.month":
		return dateParts
	case strings.HasPrefix(base, "period.week"):
		return weekParts
	case plural:
		return placeholders(en[base+"#other"])
	}
	return placeholders(en[base])
}

func TestTranslations(t *testing.T) {
	en := load(t, Fallback)
	base := func(k string) string { b, _, _ := strings.Cut(k, "#"); return b }
	known := map[string]bool{}
	for k := range en {
		known[base(k)] = true
	}
	for _, l := range Languages() {
		texts := load(t, l.Code)
		if texts["language.name"] == "" {
			t.Errorf("%s: \"language.name\" is missing: the language's own name for itself", l.Code)
		}
		has := map[string]bool{}
		for k, s := range texts {
			has[base(k)] = true
			if !known[base(k)] {
				t.Errorf("%s: %q does not exist in en.json", l.Code, k)
				continue
			}
			if strings.TrimSpace(s) == "" {
				t.Errorf("%s: %q is empty; leave it out to get the English text", l.Code, k)
			}
			ok := allowed(k, en)
			for _, p := range placeholders(s) {
				if !slices.Contains(ok, p) {
					t.Errorf("%s: %q has the unknown placeholder {{.%s}}; it may use %v", l.Code, k, p, ok)
				}
			}
			if strings.Count(s, "{{") != len(placeholder.FindAllString(s, -1)) {
				t.Errorf("%s: %q has a malformed placeholder: %q", l.Code, k, s)
			}
		}
		// Not an error: English fills in.
		for k := range known {
			if !has[k] {
				t.Logf("%s: %q is not translated yet", l.Code, k)
			}
		}
	}
}

func TestDates(t *testing.T) {
	defer Set(Fallback)
	for _, l := range Languages() {
		Set(l.Code)
		seen := map[string]bool{}
		for _, w := range WeekOrder {
			if n := WeekdayShort(w); seen[n] {
				t.Errorf("%s: two weekdays have the short name %q", l.Code, n)
			} else {
				seen[n] = true
			}
		}
		in := T("date.input")
		for _, p := range []string{"DD", "MM", "YYYY"} {
			if strings.Count(in, p) != 1 {
				t.Errorf("%s: \"date.input\" is %q; it needs DD, MM and YYYY once each", l.Code, in)
			}
		}
		for _, d := range []model.Day{"2026-11-28", "2026-01-02", "2028-02-29"} {
			if got, err := ParseDay(NumericDay(d)); err != nil || got != d {
				t.Errorf("%s: %s shown as %q is read as %s, %v", l.Code, d, NumericDay(d), got, err)
			}
			if got, err := ParseDay(string(d)); err != nil || got != d {
				t.Errorf("%s: %s is read as %s, %v", l.Code, d, got, err)
			}
		}
		if _, err := ParseDay("tomorrow"); err == nil {
			t.Errorf("%s: \"tomorrow\" was taken for a date", l.Code)
		}
	}
}

func TestSet(t *testing.T) {
	defer Set(Fallback)
	for in, want := range map[string]string{
		"de": "de", "de-CH": "de", "de_AT": "de", "en-US": "en", "en": "en",
		"": "en", "C": "en", "tlh": "en",
	} {
		if got := Set(in); got != want {
			t.Errorf("Set(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTexts(t *testing.T) {
	defer Set(Fallback)
	rule := func(s string) model.Rule {
		r, err := model.ParseRule(s)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	const sat model.Day = "2026-11-28"
	texts := func() []string {
		return []string{
			LongDay(sat, sat),
			LongDay(sat, "2027-01-01"),
			ShortDay("2026-11-23"),
			NumericDay("2026-11-03"),
			MonthAndYear(sat),
			Week("2026-11-23", "2026-11-29"),
			Week("2026-11-30", "2026-12-06"),
			Week("2026-12-28", "2027-01-03"),
			DescribeRule(rule("FREQ=DAILY"), sat),
			DescribeRule(rule("FREQ=WEEKLY;BYDAY=MO,TH"), sat),
			DescribeRule(rule("FREQ=WEEKLY;INTERVAL=2"), sat),
			DescribeRule(rule("FREQ=MONTHLY;BYMONTHDAY=-1"), sat),
			DescribeRule(rule("FREQ=MONTHLY;INTERVAL=3"), sat),
			DescribeRule(rule("FREQ=YEARLY"), sat),
			N("drag.todos", 1),
			N("drag.todos", 5),
			T("list.since", "Day", "<Mon>"),
		}
	}
	for code, want := range map[string][]string{
		"en": {"Saturday, 28 November", "Saturday, 28 November 2026", "Mon 23 Nov", "2026-11-03",
			"November 2026", "23–29 November 2026", "30 November – 6 December 2026",
			"28 December 2026 – 3 January 2027", "daily", "every Mon, Thu", "every 2 weeks on Sat",
			"monthly on the last day", "every 3 months on day 28", "yearly on 28 November",
			"1 todo", "5 todos", "since <Mon>"},
		"de": {"Samstag, 28. November", "Samstag, 28. November 2026", "Mo 23.11.", "03.11.2026",
			"November 2026", "23.–29. November 2026", "30. November – 6. Dezember 2026",
			"28. Dezember 2026 – 3. Januar 2027", "täglich", "jeden Mo, Do", "alle 2 Wochen am Sa",
			"monatlich am letzten Tag", "alle 3 Monate am 28.", "jährlich am 28. November",
			"1 Todo", "5 Todos", "seit <Mon>"},
	} {
		Set(code)
		for i, got := range texts() {
			if got != want[i] {
				t.Errorf("%s: got %q, want %q", code, got, want[i])
			}
		}
	}
	Set("de")
	for in, want := range map[string]model.Day{"28.11.2026": sat, "28.11.26": sat, "3.1.2027": "2027-01-03", "2026-11-28": sat} {
		if got, err := ParseDay(in); err != nil || got != want {
			t.Errorf("de: ParseDay(%q) = %s, %v", in, got, err)
		}
	}
	// A key without a text shows itself, rather than nothing.
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key: %q", got)
	}
}

// TestKeysInCode finds a key the code uses and en.json lacks, and one that
// nothing uses any more.
func TestKeysInCode(t *testing.T) {
	en := load(t, Fallback)
	plural := map[string]bool{}
	for k := range en {
		if b, _, ok := strings.Cut(k, "#"); ok {
			plural[b] = true
		}
	}
	call := regexp.MustCompile(`\b(?:lang\.)?(T|N)\("([\w.]+)"`)
	used := map[string]bool{}
	var code strings.Builder
	for _, dir := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			code.Write(b)
			for _, m := range call.FindAllStringSubmatch(string(b), -1) {
				fn, key := m[1], m[2]
				if strings.HasSuffix(key, ".") {
					continue // put together, see below
				}
				used[key] = true
				if _, ok := en[key]; fn == "T" && !ok {
					t.Errorf("%s uses %q, which is no plain text in en.json", p, key)
				}
				if fn == "N" && !plural[key] {
					t.Errorf("%s uses %q, which has no plural forms in en.json", p, key)
				}
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	all := code.String()
	for k := range en {
		b, _, _ := strings.Cut(k, "#")
		// Put together in dates.go or named without T.
		if strings.HasPrefix(b, "weekday.") || strings.HasPrefix(b, "month.") || used[b] {
			continue
		}
		if strings.HasPrefix(b, "rule.") {
			b = strings.TrimSuffix(b, "N")
		}
		if !strings.Contains(all, `"`+b+`"`) {
			t.Errorf("en.json: nothing uses %q", b)
		}
	}
}

func TestEveryDayHasAName(t *testing.T) {
	for w := time.Sunday; w <= time.Saturday; w++ {
		if n := WeekdayShort(w); strings.Contains(n, ".") {
			t.Errorf("no name for %s: %q", w, n)
		}
	}
	for m := time.January; m <= time.December; m++ {
		if n := Month(m); strings.Contains(n, ".") {
			t.Errorf("no name for %s: %q", m, n)
		}
	}
}
