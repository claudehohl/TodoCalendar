# Building TodoCalendar

TodoCalendar is one Go program with a [Fyne](https://fyne.io) interface. Fyne
needs cgo, because it uses OpenGL, X11 and Wayland.

You can build every target on one Linux machine. The scripts use Nix. Each script
starts the shell that it needs.

| Target | How | Result |
|---|---|---|
| this machine, for development | see [below](#for-development) | `bin/todocalendar` |
| Linux desktop (amd64) | `tools/build-linux.sh` | `dist/todocalendar-linux-amd64` |
| Windows (amd64) | `tools/build-exe.sh` | `dist/TodoCalendar.exe` |
| Android (arm64) | `tools/build-android.sh` | `dist/TodoCalendar.apk` |

The first Fyne build takes minutes, because GLFW is one large C file. Later
builds take seconds.

## For development

```sh
nix-shell --run 'go build -o bin/todocalendar ./cmd/todocalendar'
deploy/desktop/install.sh
```

`install.sh` puts the program into `~/.local/bin` and makes a menu entry. To use
another folder, set `BIN`.

Without Nix, install Go, a C compiler and the packages that
[Fyne needs](https://docs.fyne.io/started/) on your system. Then use the same
`go build`.

Some machines do not allow programs in `/tmp`. Then set `GOTMPDIR` to a folder in
the project. Git ignores `.gotmp`:

```sh
mkdir -p .gotmp
nix-shell --run 'GOTMPDIR=$PWD/.gotmp go test ./...'
```

## Tests

```sh
nix-shell --run 'go test ./...'
```

The packages `model`, `lang`, `store`, `peer` and `update` need no cgo. You can
test them without Nix.

To try the app, use another data file and a pretended date. Thus your real todos
are safe:

```sh
bin/todocalendar -data ./dev.json -today 2026-11-28 -listen ""
```

To try the sync, start two instances on one machine:

```sh
bin/todocalendar -data ./dev-a.json -listen 127.0.0.1:18765 -key k
bin/todocalendar -data ./dev-b.json -listen "" -peer 127.0.0.1:18765 -key k
```

Git ignores the files `dev*`.

## Linux

`tools/build-linux.sh` uses the C compiler of [Zig](https://ziglang.org) and the
libraries of Debian 11. Thus the program runs on each distribution with glibc
2.31 or later. The normal compiler of NixOS makes programs that run only on
NixOS.

The first build downloads the Debian packages and checks their SHA-256 sums. It
unpacks them into `deps/linux-amd64`. Git ignores this folder.

## Windows

`tools/build-exe.sh` uses MinGW and links it statically. With the option
`-console`, the program keeps a console window for its messages.

## Android

`tools/build-android.sh` does these steps:

1. It enters `android.nix`. This shell contains the Android SDK and NDK (several
   GB).
2. It writes the manifest from `deploy/android/`. This is Fyne's own manifest
   with one more permission: to install updates.
3. It packs the program with `fyne package` in `cmd/todocalendar`. Fyne reads
   `FyneApp.toml` there and increases `Build` in it after every package.

**The signature:** The test key of gomobile signs the APK. This key is public.
Thus the signature does not show who built an APK. Get the app only from the
releases of this repository. The key cannot change without a new installation,
because Android refuses an update with a different key.

**The ID** of the app is `ch.todocalendar`. Do not change it. With another ID,
Android installs a second app without the todos.

## Icons

The drawing is `assets/logo/icon.svg`. After a change, run `tools/make-icon.sh`.
It makes `Icon.png` and `todocalendar.ico` in `cmd/todocalendar`.

## Screenshots

`tools/screenshots/make.sh` takes the pictures in `media/` again. It starts the
app with made-up todos on a virtual X server. Thus it does not touch your desktop
or your todos.

1. Build `bin/todocalendar`.
2. Take the pictures. `WORK` is a folder for them.

   ```sh
   nix-shell -p xorg-server xdotool imagemagick \
     --run "sh tools/screenshots/make.sh WORK"
   ```

3. Look at the pictures. Copy the good ones into `media/`.

## Release

`tools/release.sh TAG` publishes the files in `dist/` as a GitHub release. It does
not build them. The release contains these files:

- the APK
- the Linux and Windows programs
- `version.json`, which the Android app reads to offer an update

The script needs `gh`. Log in to GitHub with `gh` before you start.

1. Select the release number. Its format is `vMAJOR.MINOR.PATCH`.
2. Write the same number without the `v` into `Version` in
   `cmd/todocalendar/FyneApp.toml`.
3. Build the programs.

   ```sh
   tools/build-android.sh && tools/build-linux.sh && tools/build-exe.sh
   ```

4. Make the commit and the tag. Push both to GitHub.

   ```sh
   git tag -a v1.0.0 -m "TodoCalendar 1.0.0" && git push origin main v1.0.0
   ```

5. Write the release notes into a file in `dist/`. Git ignores this folder. This
   step is optional. Without notes, GitHub lists the commits since the last
   release.
6. Publish the release.

   ```sh
   tools/release.sh v1.0.0 dist/RELEASE-NOTES.md
   ```

The script stops if the tag is not on GitHub or if the APK has another version.

Android shows `Version`, but the app compares only `Build`. The Linux and Windows
programs do not update themselves.
