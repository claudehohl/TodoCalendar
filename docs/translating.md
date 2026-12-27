# Translating TodoCalendar

Each language is one file in [`translations/`](../translations). The program
finds a new file by itself. You do not have to change the code.

## Add a language

1. Copy `translations/en.json` to a file with the code of your language. For
   example, use `fr.json` for French or `pt-BR.json` for Brazilian Portuguese.
2. Set `language.name` to the name of the language in the language itself, for
   example `Français`.
3. Translate the texts on the right side. Do not change the keys on the left
   side.
4. Test your file (see [below](#test-your-file)).
5. Send a pull request.

You do not have to translate everything. Remove the lines that you do not
translate. The app shows these texts in English.

## Placeholders

A text can contain placeholders in double braces. The app replaces them:

```json
"list.counts": "{{.Open}} open, {{.Done}} done"
```

- Do not translate the name of a placeholder.
- You can change the order of the placeholders.
- Use only the placeholders that the English text uses. The dates are an
  exception (see [below](#dates)).

`\n` is a line break.

## Plural forms

A text that depends on a number has one entry for each plural form:

```json
"drag.todos": {
  "one": "{{.Count}} todo",
  "other": "{{.Count}} todos"
}
```

The possible forms are `zero`, `one`, `two`, `few`, `many` and `other`. The form
`other` is always necessary. Use the forms that the
[Unicode rules](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html)
give for your language.

The recurring rules have a key of their own for an interval of 1. For example,
`rule.daily` is "daily", and `rule.dailyN` is "every 3 days".

## Dates

Write the dates as usual in your language.

| Key | English | German |
|---|---|---|
| `date.long` | Saturday, 28 November | Samstag, 28. November |
| `date.longYear` | Saturday, 28 November 2026 | Samstag, 28. November 2026 |
| `date.short` | Sat 28 Nov | Sa 28.11. |

These texts can use each part of the date:

| Placeholder | Example |
|---|---|
| `{{.Weekday}}`, `{{.WeekdayShort}}` | Saturday, Sat |
| `{{.Day}}` | 28 |
| `{{.Month}}`, `{{.MonthShort}}`, `{{.MonthNumber}}` | November, Nov, 11 |
| `{{.Year}}` | 2026 |

The texts `period.week…` are the title above the calendar. They can use
`{{.FromDay}}`, `{{.FromMonth}}`, `{{.FromYear}}`, `{{.ToDay}}`, `{{.ToMonth}}`
and `{{.ToYear}}`.

The date fields use two keys:

- `date.input` is the format. It must contain `DD`, `MM` and `YYYY`, for example
  `DD.MM.YYYY`. Do not translate these letters.
- `date.inputHint` is the same format for the user. Translate it, for example
  `TT.MM.JJJJ` in German.

Use short names for `weekday.….short`, because the calendar is narrow on a phone.
Each name must be different.

## Characters

Do not use symbols such as arrows or check marks. The font of the app does not
have them, and a phone then shows a replacement character.

## Test your file

The test needs only [Go](https://go.dev):

```sh
go test ./internal/lang
```

It finds these errors:

- The file is not valid JSON.
- A key does not exist in English.
- A placeholder has the wrong name.
- Two weekdays have the same short name.
- The app cannot read a date that it shows.

To see which texts are not translated yet:

```sh
go test -v -run TestTranslations ./internal/lang
```

To see your texts in the app:

1. Build the app (see [building](building.md)).
2. Choose the language in the app (see [usage](usage.md#language)).

## Correct a text

Do you see an error in a translation? Change the text in the JSON file and send a
pull request.
