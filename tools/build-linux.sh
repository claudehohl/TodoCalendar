#!/bin/sh
# Builds dist/todocalendar-linux-amd64, which runs on Linux desktops with glibc
# 2.31 or newer. Runs from anywhere and enters a nix-shell itself.
#
# It uses Zig as the C compiler (through tools/zigcc) and a Debian sysroot
# (tools/linux-sysroot.sh) rather than the compiler of the machine: a
# program linked on NixOS asks for the loader and the glibc of the Nix
# store and runs on no other distribution.
#
# What it keeps lies in deps/linux-amd64 (ignored by git), so only the first
# build is slow.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)

if ! command -v zig >/dev/null 2>&1; then
	exec nix-shell -p go zig pkg-config curl xz --run "sh '$ROOT/tools/build-linux.sh'"
fi

W="$ROOT/deps/linux-amd64"
mkdir -p "$W/bin" "$W/pc" "$ROOT/.gotmp" "$ROOT/dist"
ZIG=$(command -v zig)
SYSROOT="$W/sysroot"
export ZIG SYSROOT
# Zig's cache would go to ~/.cache, where not every machine allows programs.
export ZIG_GLOBAL_CACHE_DIR="$W/zig" ZIG_LOCAL_CACHE_DIR="$W/zig"
export GOTMPDIR="$ROOT/.gotmp"

cd "$ROOT"
CGO_ENABLED=0 go build -buildvcs=false -o "$W/bin/zigcc" ./tools/zigcc
PATH="$W/bin:$PATH"

sh "$ROOT/tools/linux-sysroot.sh" "$SYSROOT"

# cgo asks pkg-config for GL and Wayland. Debian's own files name paths
# under /usr that are not here, and zigcc searches the sysroot anyway, so
# only the link flags need an answer.
for p in gl:GL egl:EGL wayland-client:wayland-client wayland-cursor:wayland-cursor \
	wayland-egl:wayland-egl xkbcommon:xkbcommon; do
	printf 'Name: %s\nDescription: %s\nVersion: 1.0\nLibs: -l%s\nCflags:\n' \
		"${p%%:*}" "${p%%:*}" "${p#*:}" >"$W/pc/${p%%:*}.pc"
done

# PKG_CONFIG_LIBDIR replaces the default search path. nixpkgs' wrapper swaps
# PKG_CONFIG_PATH for a variable named after the platform, so both are empty.
GOOS=linux GOARCH=amd64 CGO_ENABLED=1 CC=zigcc \
	PKG_CONFIG_LIBDIR="$W/pc" PKG_CONFIG_PATH= PKG_CONFIG_PATH_x86_64_unknown_linux_gnu= \
	go build -trimpath -buildvcs=false -ldflags "-s -w" \
	-o dist/todocalendar-linux-amd64 ./cmd/todocalendar
echo "built $ROOT/dist/todocalendar-linux-amd64"
