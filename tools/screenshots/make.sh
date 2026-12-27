#!/bin/sh
# make.sh WORK - takes the README screenshots (media/*.png) again.
#
# Starts the app on a virtual X server with made-up todos (demo.sh), in English
# and in the light theme, clicks through it and writes week.png, drag.png and
# series.png into WORK. Copy the ones you want into media/.
#
# Needs Xvfb, xdotool, ImageMagick and the built program (TODOCALENDAR, by
# default bin/todocalendar). Uses the display :73. With Nix:
#
#   nix-shell -p xorg-server xdotool imagemagick \
#     --run "sh tools/screenshots/make.sh WORK"
#
# The places clicked are fixed pixel positions: when the layout changes,
# look at the pictures and correct them.
set -eu
T=$(cd "$(dirname "$0")" && pwd)
TODOCALENDAR=${TODOCALENDAR:-$T/../../bin/todocalendar}
mkdir -p "${1:?usage: make.sh WORK}"
cd "$1"
W=$PWD

# The app must not see the user's own settings, and it takes its language
# and theme from here.
export XDG_CONFIG_HOME="$W/config" LC_ALL=en_US.UTF-8 LANGUAGE=en FYNE_THEME=light
rm -rf "$W/config"

# Stops only what this script started.
pids=
trap 'kill $pids 2>/dev/null || true' EXIT INT TERM

screen() { # DISPLAY SIZE
	Xvfb ":$1" -screen 0 "$2x24" -nolisten unix -listen tcp -ac >"xvfb$1.log" 2>&1 &
	pids="$pids $!"
	sleep 2
}
app() { # DISPLAY
	sh "$T/demo.sh" >"demo$1.json"
	DISPLAY=127.0.0.1:$1 "$TODOCALENDAR" -data "demo$1.json" -today 2026-11-19 -listen "" >"app$1.log" 2>&1 &
	pids="$pids $!"
	sleep 5
}
click() { xdotool mousemove "$1" "$2" click 1; sleep 1; }
shot() { import -window root "$1.png"; echo "$W/$1.png"; }

screen 73 1000x820
export DISPLAY=127.0.0.1:73
app 73
xdotool mousemove 500 815
sleep 1
shot week
# A todo on its way to Sunday, with the two zones open over the list. In
# small steps, as a hand moves: Fyne must see a drag and not a jump.
xdotool mousemove 19 659 mousedown 1
for i in 1 2 3 4 5 6 7 8 9 10 11 12; do
	xdotool mousemove $((19 + 72 * i)) $((659 - 37 * i))
	sleep 0.05
done
sleep 1
shot drag
xdotool mousemove 500 640 mouseup 1 # back into the list
sleep 1
click 155 22 # Month
sleep 1
click 910 493 # Recurring
sleep 1
xdotool type "Water the plants"
sleep 1
shot series
