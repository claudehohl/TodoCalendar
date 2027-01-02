# How TodoCalendar works

This guide is for contributors. It explains how the parts fit together. The lists
contain the rules that you must keep when you change something. The reasons are
comments in the code. Each section names its files. **Read the comments in these
files before you change that area.**

See also: [building](building.md), [usage](usage.md) for the interface, and
[translating](translating.md).

[Code layout](#code-layout) · [Todos and days](#todos-and-days) ·
[Order](#order) · [Series](#series) · [The data file](#the-data-file) ·
[Sync](#sync) · [Languages](#languages) · [Interface](#the-interface) ·
[Fyne](#fyne-pitfalls) · [Android](#android) · [Windows](#windows)

## Code layout

| Path | Content |
|---|---|
| `cmd/todocalendar` | the entry point and the options |
| `internal/model` | the data types and every rule |
| `internal/store` | the JSON file: atomic writes, the lock, writes in a goroutine |
| `internal/peer` | the sync over HTTP, and the text of the QR code |
| `internal/lang` | the texts in the chosen language, dates and rules in words |
| `internal/update` | the update of the Android app |
| `internal/ui` | the Fyne window |
| `translations` | one JSON file for each language |
| `deploy` | the menu entry for the desktop, the manifest for Android |
| `tools` | the build scripts, the release and the screenshots |

Only `cmd/todocalendar` and `internal/ui` need Fyne on every system.
`internal/update` needs it on Android. The other packages have tests that need no
cgo.

## Todos and days

Files: `internal/model/model.go`, `day.go`

- A todo has a planned day (`date`). When you tick it off, it also gets a day in
  `done`.
- **Carrying along is a rule of the view.** It does not change the data. An open
  todo of a past day shows on today (`Todo.ShowsOn`, `Data.On`). Thus there is no
  background job, and the rule holds after any time.
- A done todo stays on the day on which it was done.
- You cannot move a todo to a past day. It would come back to today at once.
- A day is a string `YYYY-MM-DD` (`model.Day`). Strings in this format compare
  correctly. The arithmetic uses UTC, so daylight saving time does not make a day
  shorter.

## Order

- Open todos sort by `rank`, then by planned day, then by creation. Done todos
  follow in the order in which they were done.
- A new todo gets a rank below all others. Thus it goes to the top. The rank can
  be negative.
- A day of a series gets a rank above all others. Thus it goes to the bottom.
- When you drag a todo within the list, `Data.Reorder` numbers the open todos of
  this day again from 1.
- Rank 0 means "never sorted". Only old data has it.

## Series

Files: `internal/model/rrule.go`, `model.go`

The rules are a subset of the RRULE of RFC 5545: `DAILY`, `WEEKLY` with `BYDAY`,
`MONTHLY` with `BYMONTHDAY` (1–31 or -1), and `YEARLY`, each with `INTERVAL`. The
series stores the start and the end.

- `Data.Generate` makes one todo for each due day up to today. It runs at the
  start and at midnight.
- Each missed day keeps a todo of its own.
- The pair of `series` and `occurrence` is unique. Thus no day is made twice, also
  after you moved or deleted it.
- Days after `generated` are visible, but they are not in the file. When you move
  or tick off one of them, `Data.Real` stores it.
- As in RFC 5545, day 31 skips the short months, and 29 February skips the years
  without this day.

## The data file

File: `internal/store/store.go`

```json
{
  "version": 1,
  "todos": [
    { "id": "…uuid…", "title": "Call the dentist",
      "date": "2026-11-28", "done": null,
      "series": null, "occurrence": null, "deleted": false, "rank": 3,
      "created": "2026-11-28T16:05:00+01:00", "updated": "…" }
  ],
  "series": [
    { "id": "…uuid…", "title": "Water the plants",
      "rule": "FREQ=WEEKLY;BYDAY=MO,TH", "start": "2026-11-01", "until": null,
      "generated": "2026-11-28", "deleted": false,
      "created": "…", "updated": "…" }
  ]
}
```

- A deleted record stays in the file with `"deleted": true`. Without it, a series
  would make the day again, and the other device would bring the todo back.
- A write makes a new file and renames it. If the path is a symbolic link, the
  link stays and its target changes.
- Only one instance can use the file. The lock is on `todos.json.lock`. The system
  releases it when the program ends, also after a crash.

## Sync

Files: `internal/model/merge.go`, `internal/peer/peer.go`, `internal/ui/sync.go`

The PC is the server and the phone is the client.

1. The phone sends all its data to `POST /sync`, with the key as a bearer token.
2. The PC merges the data into its own and answers with the result.
3. The phone merges the answer into its data again, because the data can be
   different by now.

`GET /watch` is a long poll. It answers when the count of changes on the PC moves.
Then the phone syncs at once.

- Each todo and each series is a record. The later `updated` wins the whole
  record. A deleted record is a record too.
- `Generate` must not change `updated`. Otherwise a device that was off for a
  week would win against real changes.
- For the same reason, a todo that `Generate` makes has a zero `updated`.
- Each device makes the days of a series by itself. `dedupe` keeps one of two
  todos for the same day.
- A merge gives the same result in both directions, and a second merge changes
  nothing. It works in place, because the interface holds pointers to the
  records.
- An undo is a change like any other. `Data.Revert` writes the old values with a
  new `updated`.

The connection is not encrypted. The key only keeps other people out.

The pairing is in `sync.json`, not in the preferences of Fyne. Fyne empties its
file before it writes it. If Android stops the app at that moment, the content is
lost. Only values that may get lost are in the preferences: the view, the divider,
the place of the window and the language.

## Languages

Files: `internal/lang`, `translations`, `internal/ui/settings.go`

- Every text of the interface has a key. `lang.T` gives the text, and `lang.N`
  gives it with a plural form.
- `en.json` must contain every key. If another language does not have a text,
  English fills in.
- A test compares the keys in the code with `en.json`. Write the key directly into
  the call, so that the test finds it.
- Fyne has a similar package, but it always follows the system. Thus this program
  has its own, with the same library (go-i18n) and the same file format.
- When the user changes the language, `App.build` makes the content of the window
  again. Do not keep translated texts in fields that live longer than the window.
- Errors for developers and the log are in English only.

## The interface

Files: `internal/ui`

| File | Content |
|---|---|
| `app.go` | the content of the window and the actions |
| `window.go`, `window_desktop.go` | the place and the size of the window |
| `calendar.go` | the week and the month |
| `list.go` | the list of the day, marking and suggestions |
| `dnd.go` | dragging |
| `flick.go` | scrolling with a finger |
| `juice.go` | the effects when you tick off a todo |
| `dialogs.go` | the forms for a todo and a series |
| `keyboard.go` | the keyboard of the phone |
| `sync.go`, `syncconf.go` | the sync and its window |
| `settings.go` | the language |
| `update.go` | the button for an update |
| `undo.go` | one step back |

The interface is small on purpose. There are no notes and no menus in the rows.

**Goroutines:** The data belongs to the goroutine of the interface. Use `fyne.Do`
for each change from another goroutine. The sync uses `fyne.DoAndWait` to read and
merge the data.

**During a drag,** do not build the list again, because this drops the dragged
row. If data arrives, `App.stale` is set, and the list is built after the drag.

**Undo:** An action calls `remember` with the records that it will change.
`changed` then offers the undo.

## Fyne pitfalls

- Fyne has no drag and drop between widgets. The box of a todo (`grip`) reports
  its drag to `dragLayer`. This layer asks the zones, the list and the days.
- Only the box picks up a todo. When the text also did this, a scroll on the phone
  moved todos by mistake.
- Do not use `DoubleTapped` on an object that also needs `Tapped`. Fyne then
  delays every click by 300 ms.
- Do not use symbols except `•` and `…` in a text. The fonts of Fyne do not have
  them, and a phone shows a replacement character. Use an icon.
- Fyne does not clip. A day shows only the lines that fit (`fitLines`).
- A `widget.Form` cannot hide a row. `showRow` hides the widget and empties the
  label.
- On Android, Fyne continues a drag by itself after the finger lifts. `flick`
  stops this and uses its own friction. The comments in `flick.go` explain how.
- On a phone, Fyne hides the keyboard when a finger touches a button. The window
  then grows, and the button moves away before the finger lifts. `keepKeyboard`
  hides the keyboard only after the tap.
- A single-line entry gets the key "Done", and Android hides the keyboard after
  it. An entry that must keep the keyboard is a `todoEntry`.
- The standard dialogs of Fyne use the language of the system. Use `showError` and
  `showInfo`.
- The app keeps the place of its window in the preference `window`, but not on a
  phone. These are the rules:
  - Fyne can set the position of a window, but it cannot tell it. Thus `frame`
    reads the GLFW window from a private field of Fyne. `TestFrameFindsGLFW`
    fails if a new version of Fyne changes this field.
  - The place counts only after the window is at rest. The place directly after
    the start is not a change. Without this rule, the window can move a little at
    each start.
  - If the screen of the window is not there any more, the window opens in the
    middle of the main screen.
- Fyne makes a window only on the main goroutine. A test that calls `NewWindow`
  of the real driver waits for ever. Thus `TestMain` makes this window.

## Android

Files: `internal/update`, `deploy/android`

- The data is in the storage of the app. If the app cannot start, it shows the
  error in the window.
- `update.Latest` reads `version.json` of the latest GitHub release and compares
  the build numbers.
- `Install` loads the APK into the folder "Downloads" with the MediaStore and
  starts the installer of Android. `Cleanup` deletes the file at the next start.
- The names of these files start with `TodoCalendar-`. Do not change this.
  `Cleanup` finds the files by it.

## Windows

- `lock_windows.go` opens the lock file without sharing. A second instance cannot
  open it.
- The program has no console. If it cannot start, it shows the error in a window.
