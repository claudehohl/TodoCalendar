#!/bin/sh
# Installs TodoCalendar for the current desktop user: the program into
# ~/.local/bin, the menu entry and its icon into ~/.local/share.
#
# Build first (docs/building.md), then run it from anywhere:
#   deploy/desktop/install.sh
#   BIN=~/go/bin deploy/desktop/install.sh           another folder
#   deploy/desktop/install.sh todocalendar-linux-amd64    a downloaded program
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
prog=${1:-$root/bin/todocalendar}
bin=${BIN:-$HOME/.local/bin}
share=${XDG_DATA_HOME:-$HOME/.local/share}

# install puts a new file in place of the old one, so a running program
# keeps its own.
install -Dm755 "$prog" "$bin/todocalendar"
echo "installed: $bin/todocalendar"

# The menu entry names the program by its full path: the folder is not on
# every desktop session's PATH.
entry=$(sed "s|^Exec=todocalendar|Exec=\"$bin/todocalendar\"|" "$root/deploy/desktop/todocalendar.desktop")
if mkdir -p "$share/applications" 2>/dev/null &&
	printf '%s\n' "$entry" 2>/dev/null >"$share/applications/todocalendar.desktop" &&
	install -Dm644 "$root/assets/logo/icon.svg" "$share/icons/hicolor/scalable/apps/todocalendar.svg" 2>/dev/null; then
	echo "menu entry: $share/applications/todocalendar.desktop"
else
	echo "menu entry not installed (cannot write to $share)"
fi
