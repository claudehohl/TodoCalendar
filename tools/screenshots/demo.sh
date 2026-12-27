#!/bin/sh
# Writes made-up todos for the README screenshots, as they look on Thursday,
# 19 November 2026 (make.sh starts the app with -today 2026-11-19).
n=0
todo() { # TITLE DAY DONE|- RANK
	n=$((n + 1))
	[ "$3" = - ] && done=null || done="\"$3\""
	[ $n -gt 1 ] && echo ,
	printf '{"id":"t%02d","title":"%s","date":"%s","done":%s,"series":null,"occurrence":null,"deleted":false,"rank":%s,"created":"2026-11-10T09:%02d:00Z","updated":"2026-11-19T09:%02d:00Z"}' \
		$n "$1" "$2" "$done" "$4" $n $n
}
s=0
series() { # TITLE RULE START
	s=$((s + 1))
	[ $s -gt 1 ] && echo ,
	printf '{"id":"s%d","title":"%s","rule":"%s","start":"%s","until":null,"generated":"2026-11-18","deleted":false,"created":"2026-11-10T09:00:00Z","updated":"2026-11-10T09:00:00Z"}' \
		$s "$1" "$2" "$3"
}
echo '{"version":1,"todos":['
todo "Renew the passport" 2026-11-17 - 1
todo "Call the dentist" 2026-11-16 - 2
todo "Pay the electricity bill!" 2026-11-19 - 3
todo "Pick up the parcel" 2026-11-19 - 4
todo "Reply to Emma" 2026-11-18 - 5
todo "Book the train to Vienna" 2026-11-19 2026-11-19 0
todo "Bake bread" 2026-11-19 2026-11-19 0
todo "Sort the photos" 2026-11-16 2026-11-16 0
todo "Fix the bike light" 2026-11-15 2026-11-17 0
todo "Library: return the books" 2026-11-17 2026-11-17 0
todo "Buy stamps" 2026-11-18 2026-11-18 0
todo "Dinner with Jonas" 2026-11-20 - 1
todo "Repair the shelf" 2026-11-21 - 1
todo "Flea market" 2026-11-21 - 2
todo "Hike in the hills" 2026-11-22 - 1
todo "Tax return!" 2026-11-24 - 1
todo "Order firewood" 2026-11-26 - 1
todo "Gift for Mum" 2026-11-28 - 1
todo "Clean the gutters" 2026-11-12 2026-11-12 0
todo "Send the parcel" 2026-11-10 2026-11-11 0
todo "Winter tyres" 2026-11-05 2026-11-06 0
todo "Vet appointment" 2026-11-03 2026-11-03 0
echo '],"series":['
series "Water the plants" "FREQ=WEEKLY;BYDAY=TU,FR" 2026-11-20
series "Put out the bins" "FREQ=WEEKLY;BYDAY=WE" 2026-11-25
series "Pay the rent" "FREQ=MONTHLY;BYMONTHDAY=-1" 2026-11-30
echo ']}'
