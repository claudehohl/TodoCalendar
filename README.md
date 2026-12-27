# TodoCalendar <img src="assets/logo/icon.svg" width="96" align="right" alt="TodoCalendar logo">

### A todo list that lives in a calendar – and carries along what you did not do

TodoCalendar shows a calendar and, below it, the todos of the day you choose.
**An open todo moves along to today, every day, until you tick it off.** A done
todo stays on the day you did it. The app runs on Linux, Windows and Android.
Phone and PC sync directly with each other, without an account or a cloud.

<img src="media/week.png" alt="A week in the calendar, and below it the list of today. Open todos of earlier days show since when they are open. Urgent todos are red.">

---

## Features

- **Open todos come along** – what you did not do yesterday is on today's list,
  with a note since when.
- **Recurring todos** – daily, weekly, monthly or yearly. Every day that is due
  is a todo of its own, so a missed day is not lost.
- **Drag and drop** – onto a day, within the list, to tomorrow, or away.
- **Sync without a cloud** – the phone talks to your PC over your own network.
  Both work offline and merge later.
- **Urgent is red** – one `!` in the title makes it red, two give it a red band.
- **No duplicates** – while you type, the app shows what is already planned.
- **Undo** – take back the last delete, edit or move.
- **Your data is one JSON file** – easy to read and to back up.
- **In your language** – English and German, and
  [easy to translate](docs/translating.md).

---

## Install

Download the program from the
[latest release](https://github.com/claudehohl/TodoCalendar/releases/latest):

- **Android:** `TodoCalendar.apk`. The app offers new releases by itself on
  Android 10 or later.
- **Linux:** `todocalendar-linux-amd64`. Make it executable with `chmod +x`. It
  needs libGL and libwayland-client.
- **Windows:** `TodoCalendar.exe`. An installation is not necessary. The program
  is not signed. Thus Windows can show a warning at the first start.

To sync, open **TCP port 8765** in the firewall of the PC.

---

## Using It

1. Write a title into the field and press Enter.
2. Tick the box when the todo is done.
3. To move a todo, drag it by its box.
4. To edit a todo, double-click its text.

To sync with your phone, click the button with the screen at the top right. Then
scan the QR code with the phone.

The [user guide](docs/usage.md) explains recurring todos, the sync and the
options.

---

## Building

TodoCalendar is a Go program that uses cgo. The interface uses
[Fyne](https://fyne.io). With Nix, the scripts in `tools/` build every target on
one Linux machine. See [building](docs/building.md).

---

## Translations

Each language is one JSON file in [`translations/`](translations). Pull requests
are welcome. A translation does not have to be complete, because English fills
in what is missing. See [translating](docs/translating.md).

---

## Technical Notes

- **Carrying along is a view, not a change:** The file keeps the planned day.
  The app shows an open todo of a past day on today. Thus there is no background
  job, and the app can stay closed for weeks.
- **Series:** The rules are a subset of the RRULE of RFC 5545 (iCalendar). A
  series makes one todo for each day that is due. The app shows future days, but
  it does not store them.
- **Sync:** The PC is the server and the phone is the client. Each todo is a
  record with a time stamp, and the later change wins. The phone keeps a request
  open. Thus a change on the PC shows on the phone at once.
- **Safe writes:** The app writes a new file and then renames it. Thus a crash
  does not leave half a file. A lock keeps a second instance away.

For more, see [architecture](docs/architecture.md).

---

## License

Licensed under the [GNU General Public License v3.0](LICENSE). Copyright (C)
2026 Claude.

---

## Support

If TodoCalendar carries your todos, you can
[buy me a coffee](https://buymeacoffee.com/claudehohl).
