# CLAUDE.md

TodoCalendar is a todo list that lives in a calendar. It uses Go and Fyne, with
one program for the desktop and an APK for Android from the same code. The
desktop app is the sync server and the phone is the client.

## Where things are explained

* `docs/architecture.md`: the layout of the code, the rules for todos and series,
  the sync, the languages, and the Fyne pitfalls met so far. **Before you change
  an area, read its section and the comments in the files that it names.** Most
  rules come from real bugs, and the reasons are in the code.
* `docs/building.md`: every build script, the tests, the screenshots and the
  release.
* `docs/translating.md`: the format of the translations.
* `docs/usage.md`: for users.
* `CLAUDE.local.md`: notes on the developer's own machine. It is not in git and
  can be missing.

When you change behaviour, update the matching doc in the same change.

## Conventions

* Write code, comments, identifiers, logs and docs in English.
* Write docs in ASD-STE100 (Simplified Technical English). The feature list in the
  README is an exception.
* Explain the *why* in comments.
* Put every text of the interface into `translations/en.json` and
  `translations/de.json`. Never write it into the code.
* The user wants the interface minimal: no notes, no row menus.
* The user commits. Never commit on your own.
* Never put todos, keys or passwords into the repository. Use made-up todos in
  tests and pictures (`tools/screenshots/demo.sh`).

## Commands

Fyne needs cgo. Run everything that uses it inside `nix-shell`.

```sh
nix-shell --run 'go test ./...'
nix-shell --run 'go build -o bin/todocalendar ./cmd/todocalendar'
deploy/desktop/install.sh
```

To look at the interface, do not use the desktop of the user:

1. Start a virtual X server on TCP (Xvfb, `-nolisten unix -listen tcp -ac`).
2. Start the app with
   `DISPLAY=127.0.0.1:N bin/todocalendar -data ./dev.json -today 2026-11-28 -listen ""`.
   Set `XDG_CONFIG_HOME` to an empty folder.
3. Control the app with `xdotool`. There is no window manager, so click into a
   field before you type.
4. Take screenshots with ImageMagick's `import -window root`.
5. Stop only the PID that you started.

`tools/screenshots/make.sh` is an example.
