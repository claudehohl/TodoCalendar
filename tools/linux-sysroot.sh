#!/bin/sh
# Builds the sysroot for tools/build-linux.sh: the headers and shared
# libraries Fyne links against (GLFW: X11, Wayland, GL). They come from
# Debian 11, whose glibc 2.31 is the oldest the program should run on.
#
#   tools/linux-sysroot.sh SYSROOT
#
# Needs curl, xz and zig (named in ZIG). Does nothing if it is there already.
set -eu
SYSROOT=$(mkdir -p "${1:?usage: linux-sysroot.sh SYSROOT}" && cd "$1" && pwd)
[ -f "$SYSROOT/.complete" ] && exit 0

MIRROR=https://deb.debian.org/debian
DL="$SYSROOT/.debs"
mkdir -p "$DL"
cd "$DL"
: >list.txt

# want RELEASE PACKAGE...: looks the packages up in that Debian release and
# adds their files, with their checksums, to list.txt.
want() {
	rel=$1
	shift
	[ -f "Packages.$rel" ] || {
		curl -fsSL -o "Packages.$rel.xz" "$MIRROR/dists/$rel/main/binary-amd64/Packages.xz"
		xz -dk "Packages.$rel.xz"
	}
	for p in "$@"; do
		f=$(awk -v p="$p" 'BEGIN { RS = ""; FS = "\n" }
			$1 == "Package: " p {
				for (i = 1; i <= NF; i++) {
					if ($i ~ /^Filename: /) file = substr($i, 11)
					if ($i ~ /^SHA256: /) sum = substr($i, 9)
				}
				print sum, file
				exit
			}' "Packages.$rel")
		[ -n "$f" ] || { echo "no such package in Debian $rel: $p" >&2; exit 1; }
		echo "$f" >>list.txt
	done
}

want bullseye libx11-6 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 \
	libxext6 libxrender1 libxfixes3 libxcb1 libxau6 libxdmcp6 libgl1 libglx0 \
	libglvnd0 libegl1 libxkbcommon0 libbsd0 libmd0 \
	libx11-dev x11proto-dev libxcursor-dev libxrandr-dev libxinerama-dev \
	libxi-dev libxxf86vm-dev libxext-dev libxrender-dev libxfixes-dev \
	libxcb1-dev libxau-dev libxdmcp-dev libxkbcommon-dev \
	libgl-dev libglx-dev libegl-dev libglvnd-dev

# Wayland from Debian 12: the protocol headers GLFW ships are generated for
# libwayland 1.20 or newer (WL_MARSHAL_FLAG_DESTROY), which Debian 11 lacks.
# The program then needs that libwayland at run time, which every desktop of
# the last few years has.
want bookworm libwayland-client0 libwayland-cursor0 libwayland-egl1 \
	libwayland-server0 libwayland-dev libffi8

cut -d' ' -f2 list.txt | xargs -P8 -I{} curl -fsSL -O "$MIRROR/{}"
while read -r sum file; do
	echo "$sum  ${file##*/}"
done <list.txt | sha256sum -c --quiet

# A .deb is an ar archive; its data.tar.xz holds the files.
mkdir -p x
cd x
for d in ../*.deb; do
	rm -f data.tar.*
	"${ZIG:?ZIG is not set}" ar x "$d"
	tar -xf data.tar.xz -C "$SYSROOT"
done
cd ..

# The linker looks for libX11.so. Where that link is missing or points to a
# file that only a full Debian has, the versioned library stands in.
L="$SYSROOT/usr/lib/x86_64-linux-gnu"
for f in "$L"/lib*.so.[0-9]; do
	base=${f%.so.*}
	[ -e "$base.so" ] || cp "$f" "$base.so"
done

for need in include/X11/Xlib.h include/GL/gl.h include/wayland-client.h \
	include/xkbcommon/xkbcommon.h lib/x86_64-linux-gnu/libX11.so; do
	[ -e "$SYSROOT/usr/$need" ] || { echo "sysroot incomplete: usr/$need is missing" >&2; exit 1; }
done
rm -rf "$DL"
touch "$SYSROOT/.complete"
echo "sysroot ready in $SYSROOT"
