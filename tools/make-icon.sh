#!/bin/sh
# Makes the program's icons from assets/logo/icon.svg: Icon.png for Fyne and
# Android, todocalendar.ico for Windows. Both are in git; run this only after a
# change to the drawing.
set -eu
cd "$(dirname "$0")/.."
if ! command -v rsvg-convert >/dev/null 2>&1; then
	exec nix-shell -p librsvg imagemagick --run "sh tools/make-icon.sh"
fi
mkdir -p .gotmp
rsvg-convert -w 512 -h 512 assets/logo/icon.svg -o cmd/todocalendar/Icon.png
for s in 16 24 32 48 64 256; do
	rsvg-convert -w $s -h $s assets/logo/icon.svg -o .gotmp/icon-$s.png
done
magick .gotmp/icon-16.png .gotmp/icon-24.png .gotmp/icon-32.png .gotmp/icon-48.png \
	.gotmp/icon-64.png .gotmp/icon-256.png cmd/todocalendar/todocalendar.ico
rm .gotmp/icon-*.png
echo "made cmd/todocalendar/Icon.png and todocalendar.ico"
