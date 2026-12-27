#!/bin/sh
# Builds the Android package dist/TodoCalendar.apk (arm64): the same program
# as on the desktop, packed by `fyne package`. Runs from anywhere and enters
# android.nix itself.
#
# The app needs its own manifest (deploy/android/AndroidManifest.xml: the
# permission to install its updates). Fyne copies such a manifest as it
# is, so version and build number go in here, from FyneApp.toml, just
# before the build. fyne package then counts Build up, so the toml always
# holds the next one.
#
# The APK is signed with gomobile's test key (docs/building.md).
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)

if [ -z "${ANDROID_NDK_HOME:-}" ]; then
	exec nix-shell "$ROOT/android.nix" --run "sh '$ROOT/tools/build-android.sh'"
fi

toml="$ROOT/cmd/todocalendar/FyneApp.toml"
manifest="$ROOT/cmd/todocalendar/AndroidManifest.xml"
version=$(sed -n 's/^Version *= *"\(.*\)"/\1/p' "$toml")
build=$(sed -n 's/^Build *= *\([0-9]*\)/\1/p' "$toml")
[ -n "$version" ] && [ -n "$build" ] || { echo "Version or Build is missing in $toml" >&2; exit 1; }
echo "== version $version, build $build"

trap 'rm -f "$manifest"' EXIT
sed "s/@VERSION@/$version/; s/@BUILD@/$build/" "$ROOT/deploy/android/AndroidManifest.xml" >"$manifest"

mkdir -p "$ROOT/.gotmp" "$ROOT/dist"
cd "$ROOT/cmd/todocalendar"
# -trimpath: without it, the package names folders of the machine it was
# built on. fyne has no option for it and hands GOFLAGS on.
GOFLAGS=-trimpath GOTMPDIR="$ROOT/.gotmp" fyne package -os android/arm64
mv TodoCalendar.apk "$ROOT/dist/TodoCalendar.apk"
echo "built $ROOT/dist/TodoCalendar.apk"
