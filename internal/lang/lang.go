// Package lang gives the texts of the interface in the chosen language.
// The texts are in translations/, one JSON file per language.
//
// Fyne has a package for this too, but it always follows the system's
// language and offers no way to choose another. This one reads the same file
// format with the same library (go-i18n), which also knows the plural forms
// of every language. It has no Fyne in it, so its tests need no cgo.
package lang

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"

	"todocalendar/translations"
)

// Fallback is the language every text exists in. It fills in where another
// one lacks a text, so a new translation is of use before it is complete.
const Fallback = "en"

// Language is one of the languages on offer.
type Language struct {
	Code string // the file's name without .json
	Name string // what its speakers call it
}

var (
	bundle    = i18n.NewBundle(language.Make(Fallback))
	languages []Language // the fallback first, then by name
	tags      []language.Tag

	english *i18n.Localizer
	// current changes when the user picks another language, and texts are
	// also made on other goroutines (errors of the update).
	current atomic.Pointer[i18n.Localizer]
)

func init() {
	bundle.RegisterUnmarshalFunc("json", json.Unmarshal)
	files, err := fs.Glob(translations.Files, "*.json")
	if err != nil {
		panic(err)
	}
	for _, f := range files {
		// The files are part of the program, and a test loads each of
		// them: a bad one never gets as far as a user.
		if _, err := bundle.LoadMessageFileFS(translations.Files, f); err != nil {
			panic(fmt.Sprintf("translations/%s: %v", f, err))
		}
		code := strings.TrimSuffix(path.Base(f), ".json")
		name, err := i18n.NewLocalizer(bundle, code).Localize(&i18n.LocalizeConfig{MessageID: "language.name"})
		if err != nil {
			name = code
		}
		languages = append(languages, Language{Code: code, Name: name})
	}
	slices.SortFunc(languages, func(a, b Language) int {
		if (a.Code == Fallback) != (b.Code == Fallback) {
			if a.Code == Fallback {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, l := range languages {
		tags = append(tags, language.Make(l.Code))
	}
	english = i18n.NewLocalizer(bundle, Fallback)
	current.Store(english)
}

// Languages lists what there is to choose from.
func Languages() []Language { return slices.Clone(languages) }

// Set switches to the language that fits code best ("de" for "de-CH"), or
// to the fallback if none does. It returns the code of the one in use.
func Set(code string) string {
	// The matcher takes its first language when nothing fits.
	_, i, conf := language.NewMatcher(tags).Match(language.Make(code))
	if conf == language.No {
		i = 0
	}
	current.Store(i18n.NewLocalizer(bundle, languages[i].Code))
	return languages[i].Code
}

// T is the text for key. The arguments fill its placeholders, as pairs of
// name and value: T("list.since", "Day", d) for "since {{.Day}}".
func T(key string, args ...any) string {
	return text(&i18n.LocalizeConfig{MessageID: key, TemplateData: pairs(args)})
}

// N is T for a text with plural forms: n picks the form and is there as
// {{.Count}}.
func N(key string, n int, args ...any) string {
	data := pairs(args)
	data["Count"] = n
	return text(&i18n.LocalizeConfig{MessageID: key, PluralCount: n, TemplateData: data})
}

func text(c *i18n.LocalizeConfig) string {
	// An error with a text beside it means the library fell back to
	// English by itself.
	if s, _ := current.Load().Localize(c); s != "" {
		return s
	}
	if s, _ := english.Localize(c); s != "" {
		return s
	}
	return c.MessageID // no such text; the tests look for these
}

func pairs(args []any) map[string]any {
	m := make(map[string]any, len(args)/2+1)
	for i := 0; i+1 < len(args); i += 2 {
		m[args[i].(string)] = args[i+1]
	}
	return m
}
