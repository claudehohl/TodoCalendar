# Using TodoCalendar

[Todos](#todos) · [Moving todos](#moving-todos) ·
[Recurring todos](#recurring-todos) · [The calendar](#the-calendar) ·
[Sync](#sync-between-phone-and-pc) · [Language](#language) ·
[Android](#android) · [Your data](#your-data) · [Options](#options)

<img src="../media/week.png" alt="The calendar is at the top. The list of the chosen day is below it.">

The calendar is at the top. The list of the chosen day is below it. You can drag
the line between them.

## Todos

**Add:** Write a title into the field and press Enter. The todo goes to the
chosen day, to the top of the list. If you chose a past day, it goes to today.

**Suggestions:** After two letters, the app shows up to five open todos and
series with this text in the title. Thus you see if a todo is already there. Tap
a suggestion to go to its day. This empties the field.

**Tick off:** Tap the box. The todo stays on the day on which you did it.

**Edit:** Double-click the text. For a recurring todo, the series opens.

**Undo:** After you delete, edit or move a todo, the button "Undo" is at the top
right. On the phone, it shows only the arrow. It takes back one step. It goes
away after 30 seconds or with your next change.

**Urgent todos:** The title makes a todo urgent.

| In the title | Result |
|---|---|
| one `!` | red text |
| two or more `!` | black text on a red band |

A done todo is never red.

**Open todos of earlier days** are on the list of today. Each one shows since
when it is open, for example "since Mon 16 Nov".

## Moving todos

Drag a todo **by its box**. If you drag the text, nothing moves. On the phone,
this scrolls the list.

<img src="../media/drag.png" alt="A todo goes to Sunday. Two fields are open over the list.">

| Drag it to | Result |
|---|---|
| a day in the calendar | The todo moves to this day. The day must be today or later. |
| another place in the list | The order changes. A line shows the new place. |
| "Tomorrow" | The todo moves to tomorrow. |
| "Fuck off" | The app deletes the todo and does not ask. |

- Done todos are always at the bottom of the list.
- To mark several todos, hold Shift and click the first and the last one. Then
  drag one of them. All marked todos move.
- To reach a day that you do not see, turn the mouse wheel over the calendar
  while you drag.

## Recurring todos

Click "Recurring …". Choose how often the todo comes back, and a start.

<img src="../media/series.png" width="60%" alt="The form for a recurring todo">

- Each day that is due is a todo of its own. If you miss a daily todo for three
  days, you see it three times.
- Future days are pale in the calendar. You can already move them or tick them
  off.
- If you delete or move one day, the series does not change.
- A monthly todo on day 31 skips the short months. If you want every month, use
  "on the last day of the month".

To change a series, double-click one of its todos. The form can also contain
these buttons:

- "Tick off all … open": This ticks off all open days of the series.
- "End series": The series ends today. Its open todos stay in the list.

## The calendar

| To do this | Desktop | Phone |
|---|---|---|
| Choose a day. | Click it. | Tap it. |
| Go to the next or previous week or month. | Use the arrow buttons or the mouse wheel. | Use the arrow buttons or swipe to the side. |
| Go one day or one week further. | Use the arrow keys. The input field must not have the focus. | – |
| Go back to today. | Click "Today". | Tap "Today". |

If a day has more todos than there is space, it shows for example "+3 more".

## Sync between phone and PC

The PC accepts syncs. The phone connects to the PC. You can change todos on both
without a connection.

1. On the PC, click the button with the screen at the top right. You see a QR
   code.
2. Scan the code with the camera app of the phone. Copy the text.
3. In the app on the phone, tap the same button. Paste the text into the field
   for the address. The app fills in the address and the key.
4. Tap "Save and sync". The button becomes green when the sync works.

The phone syncs at these times:

- half a second after each change
- at the start, and when you come back to the app
- when something changes on the PC while the app is open
- each minute

If you changed the same todo on both devices, the later change wins.

> **The connection is not encrypted.** Use it only in your own network or through
> a VPN, for example Tailscale or WireGuard. The key keeps other people out, but
> it does not hide the data.

| Trouble | What to do |
|---|---|
| The button does not become green. | Tap it. The window shows the reason. |
| The phone cannot reach the PC. | Open TCP port 8765 in the firewall of the PC. On NixOS: `networking.firewall.allowedTCPPorts = [ 8765 ];` |
| The sync works at home, but not away from home. | Use a VPN. The QR code contains all IPv4 addresses of the PC, also the address of the VPN. The phone tries them one after the other. |

You can also write the addresses yourself, with commas between them.

## Language

The app uses the language of your system. If there is no translation for it, the
app is in English.

To choose another language:

1. Click the button with the screen at the top right.
2. Choose the language at "Language". The change is immediate.

Some texts come from Fyne, for example the menu of a text field. They stay in the
language of the system.

Is your language missing? See [translating](translating.md).

## Android

A public test key signs the package. Thus Google Play Protect can show a warning
(see [building](building.md#android)).

**Updates** need Android 10 or later. The app looks for a new release at the
start and when you come back to it, at most once an hour. If there is one, the
button "Install update" is at the bottom of the list. At the first update,
Android asks if TodoCalendar may install apps. Allow it.

To look for an update at once, tap the button with the screen. Then tap "Look for
an update".

## Your data

All todos are in one JSON file:

| System | Place |
|---|---|
| Linux | `~/.local/share/todocalendar/todos.json` |
| Windows | `%LOCALAPPDATA%\todocalendar\todos.json` |
| Android | in the storage of the app |

- To make a backup, copy the file.
- To use another file, start the program with `-data`.
- The file can be a symbolic link. The app then writes to its target.

[Architecture](architecture.md#the-data-file) explains the format.

## Options

| Option | Meaning |
|---|---|
| `-data FILE` | the data file |
| `-today 2026-11-28` | pretends that today is this day, to try things |
| `-listen ADDRESS` | where the PC accepts syncs, by default `:8765`; `""` turns it off |
| `-peer ADDRESS` | syncs with this PC and does not store the address |
| `-key KEY` | the key for this run: with `-peer` the key of the other PC, else the key of this one |
