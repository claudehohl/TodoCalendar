#!/bin/sh
# Builds dist/TodoCalendar.exe for Windows (amd64) on Linux, with MinGW from
# nixpkgs. Runs from anywhere and enters a nix-shell itself:
#
#   tools/build-exe.sh
#   tools/build-exe.sh -console     keeps a console window for messages
#
# -static puts the MinGW runtime into the program, so it runs on any
# Windows 10 or 11 PC with nothing installed.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
T=x86_64-w64-mingw32

if ! command -v $T-gcc >/dev/null 2>&1; then
	# Quoted for the inner shell: the project's path may have a space.
	exec nix-shell -p go pkgsCross.mingwW64.buildPackages.gcc \
		--run "sh '$ROOT/tools/build-exe.sh' $*"
fi

gui="-H windowsgui"
[ "${1:-}" = "-console" ] && gui=

# The icon goes into the program as a resource: windres makes a .syso
# object, which go build links in by itself. The suffix _windows keeps it
# out of every other build.
cd "$ROOT/cmd/todocalendar"
trap 'rm -f "$ROOT/cmd/todocalendar/todocalendar_windows.syso"' EXIT
$T-windres -i todocalendar.rc -O coff -o todocalendar_windows.syso

mkdir -p "$ROOT/.gotmp" "$ROOT/dist"
cd "$ROOT"
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=$T-gcc GOTMPDIR="$ROOT/.gotmp" \
	go build -trimpath -buildvcs=false \
	-ldflags "$gui -s -w -extldflags=-static" \
	-o dist/TodoCalendar.exe ./cmd/todocalendar
echo "built $ROOT/dist/TodoCalendar.exe"
