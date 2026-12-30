#!/bin/sh
# Compares pocketkv with real redis on this machine, prints the median of
# all rounds. Needs redis-server and redis-benchmark.
#
#   make build && ./scripts/bench.sh [rounds]
set -eu

rounds=${1:-5}
bin=${POCKETKV:-./bin/pocketkv}
port=7500
tmp=$(mktemp -d)
pid=
trap 'kill $pid 2>/dev/null || true; rm -rf "$tmp"' EXIT

start() { # server, fsync mode or off
	rm -rf "$tmp/data"
	mkdir "$tmp/data"
	case $1-$2 in
	redis-off) redis-server --port $port --save "" --dir "$tmp/data" >/dev/null & ;;
	redis-*) redis-server --port $port --save "" --dir "$tmp/data" --appendonly yes --appendfsync "$2" >/dev/null & ;;
	pocketkv-off) "$bin" -port $port 2>/dev/null & ;;
	pocketkv-*) "$bin" -port $port -aof "$tmp/data/log.aof" -fsync "$2" 2>/dev/null & ;;
	esac
	pid=$!
	until [ "$(redis-cli -p $port ping 2>/dev/null)" = PONG ]; do
		kill -0 $pid # stop here if it died
		sleep 0.1
	done
}

bench() { # server, mode, pipeline, requests, tests
	redis-benchmark -p $port -c 50 -d 100 -r 100000 --csv -P "$3" -n "$4" -t "$5" 2>/dev/null |
		tr -d '"' | awk -F, -v k="$1 $2 $3" '$1 != "test" {print k, $1, $2, $5, $7}' >>"$tmp/results"
}

for round in $(seq "$rounds"); do
	# swap who goes first
	order="pocketkv redis"
	[ $((round % 2)) = 0 ] && order="redis pocketkv"
	for mode in off everysec always; do
		for server in $order; do
			start $server $mode
			if [ $mode = always ]; then
				bench $server $mode 1 50000 set
				bench $server $mode 16 300000 set
			else
				bench $server $mode 1 300000 set,get,incr
				bench $server $mode 16 2000000 set,get,incr
			fi
			kill $pid
			wait $pid || true
		done
	done
	echo "round $round done" >&2
done

echo "server fsync pipeline test requests/s p50ms p99ms slowest-fastest"
sort -k1,4 -k5,5n "$tmp/results" | awk '
	function show() { m = int((n + 1) / 2); print key, int(rps[m]), p50[m], p99[m], int(rps[1]) "-" int(rps[n]) }
	{ k = $1 " " $2 " " $3 " " $4 }
	k != key { if (n) show(); key = k; n = 0 }
	{ n++; rps[n] = $5; p50[n] = $6; p99[n] = $7 }
	END { show() }'
