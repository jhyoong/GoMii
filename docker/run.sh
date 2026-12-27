#!/bin/sh
# Starts GoMii in the container. When GoMii ends, gohome gets SIGTERM: that
# parks an open approval and cancels a run, so no session file is cut off.
# This ends every gohome it can see, so it must not run outside the container.
if [ "${GOMII_CONTAINER:-}" != 1 ]; then
	echo "run.sh is for the GoMii container only" >&2
	exit 1
fi

gomii &
server=$!
trap 'kill -TERM "$server" 2>/dev/null' TERM INT
wait "$server"
code=$?
# A signal ends wait early, while GoMii still stops.
while kill -0 "$server" 2>/dev/null; do
	wait "$server"
	code=$?
done

trap '' TERM INT
pkill -TERM -x gohome
tries=$((${GOMII_STOP_SECONDS:-25} * 5))
while [ "$tries" -gt 0 ] && pgrep -x gohome >/dev/null; do
	sleep 0.2
	tries=$((tries - 1))
done
exit "$code"
