#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

COUNTS="${BENCH_COUNTS:-500 10000 500000}"
STARTUP_RUNS="${BENCH_STARTUP_RUNS:-50}"
CONCURRENCY_LEVELS="${BENCH_CONCURRENCY_LEVELS:-1,100}"
SWEEP_DURATION="${BENCH_SWEEP_DURATION:-${BENCH_DURATION:-10s}}" # also the cap for engines too slow to reach BENCH_REQUESTS
BAVIX_IMAGE="${BAVIX_IMAGE:-bavix/gripmock:3.23.8}"
TKPD_IMAGE="${TKPD_IMAGE:-tkpd/gripmock:v1.14}"
BIN_DIR="${BENCH_BIN_DIR:-$PWD/bin}"
NATIVE_BIN="$BIN_DIR/gripmock"
NATIVE_GRPC_PORT=45770
NATIVE_HTTP_PORT=45771
NATIVE_GATEWAY_PORT=45769

CPUS="${BENCH_CPUS:-4}"
MEMORY="${BENCH_MEMORY:-8g}"
CONNECTIONS="${BENCH_CONNECTIONS:-8}"
REQUEST_TIMEOUT="${BENCH_REQUEST_TIMEOUT:-180s}"
# 300000 requests puts the fast engines in a ~11 s window, where repeated
# measurements of the same point stay within 1 %. At 50000 the window drops
# to 2 s and the spread grows to 4 %, which is noise, not signal.
REQUESTS="${BENCH_REQUESTS:-300000}"
WARMUP="${BENCH_WARMUP:-1s}"

SERVICE=helloworld.Greeter

STUBS_BASE=stubs
CSV_FILE=names.csv
STARTUP_BASE=stubs-startup
GEN_BIN="$BIN_DIR/gripmock-bench-gen"
READY_BIN="$BIN_DIR/gripmock-bench-ready"

scenario_stubs() {
	case "$1" in
	mixed) echo "$STUBS_BASE-mixed.json" ;;
	contains) echo "$STUBS_BASE-contains.json" ;;
	matches) echo "$STUBS_BASE-matches.json" ;;
	glob) echo "$STUBS_BASE-glob.json" ;;
	*) echo "$STUBS_BASE-equals.json" ;;
	esac
}

scenario_gctf() {
	case "$1" in
	miss) echo "tests/miss.gctf" ;;
	mixed) echo "tests/mixed" ;;
	glob) echo "tests/match.gctf" ;;
	*) echo "tests/match.gctf" ;;
	esac
}

SCENARIOS="${BENCH_SCENARIOS:-equals contains matches miss mixed}"

for bin in docker jq curl lsof grpctestify perl; do
	command -v "$bin" >/dev/null || {
		echo "missing required tool: $bin" >&2
		exit 1
	}
done
if [[ "${BENCH_SKIP_BUILD:-false}" != true ]]; then
	command -v go >/dev/null || {
		echo "missing required tool: go" >&2
		exit 1
	}
fi

CORES="$(getconf _NPROCESSORS_ONLN)"
if ((CORES < CPUS * 2)); then
	echo "need at least $((CPUS * 2)) cores to grant $CPUS to the engine and leave the rest to the load client; this host has $CORES" >&2
	echo "lower BENCH_CPUS to at most $((CORES / 2)) to proceed" >&2
	exit 1
fi

MAX_LOAD="${BENCH_MAX_LOAD:-1.5}"
host_load() {
	if [[ -r /proc/loadavg ]]; then
		cut -d' ' -f1 /proc/loadavg
	else
		uptime | sed 's/.*averages*: *//' | cut -d, -f1 | tr -d ' '
	fi
}

IDLE="$(host_load)"
if awk -v l="$IDLE" -v m="$MAX_LOAD" 'BEGIN{exit !(l > m)}'; then
	echo "host is busy: 1-minute load average is $IDLE, above BENCH_MAX_LOAD=$MAX_LOAD" >&2
	echo "another workload competing for CPU changes the numbers by tens of percent; wait for the host to settle or raise BENCH_MAX_LOAD to override" >&2
	exit 1
fi

CURRENT_CID=""
NATIVE_PID=""
cleanup() {
	[[ -n "${NATIVE_PID:-}" ]] && kill "$NATIVE_PID" 2>/dev/null
	[[ -n "$CURRENT_CID" ]] && docker rm -f "$CURRENT_CID" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "building binaries"
mkdir -p "$BIN_DIR"
if [[ "${BENCH_SKIP_BUILD:-false}" != true ]]; then
	(cd .. && go build -o "$NATIVE_BIN" .)
	go build -o "$GEN_BIN" .
	go build -o "$READY_BIN" ./readiness
fi

"$GEN_BIN" gen 1 "$STARTUP_BASE" /dev/null

now_epoch() { perl -MTime::HiRes=time -e 'printf "%.3f", time'; }

image_size_mb() {
	local image="$1" bytes
	bytes="$(docker image inspect --format '{{.Size}}' "$image" 2>/dev/null)" || {
		echo '{}'
		return
	}
	awk -v b="$bytes" 'BEGIN{printf "{\"amd64\":%.2f}\n", b/1048576}'
}

wait_ready() {
	local port="$1" timeout="$2" waited=0
	until grpctestify reflect --address "127.0.0.1:$port" --plaintext 2>/dev/null |
		grep -q "$SERVICE"; do
		sleep 0.05
		waited=$(awk -v w="$waited" 'BEGIN{printf "%.2f", w+0.05}')
		if awk -v w="$waited" -v t="$timeout" 'BEGIN{exit !(w>t)}'; then
			echo "timed out waiting for $SERVICE on gRPC port $port" >&2
			return 1
		fi
	done
}

start_native() {
	local stubs="$1" dir wait_for_ready="${2:-true}"
	dir="$(mktemp -d)"
	cp "$stubs" "$dir/"

	lsof -ti "tcp:$NATIVE_GRPC_PORT" >/dev/null 2>&1 && {
		echo "port $NATIVE_GRPC_PORT busy" >&2
		return 1
	}

	GRPC_PORT="$NATIVE_GRPC_PORT" HTTP_PORT="$NATIVE_HTTP_PORT" \
		GATEWAY_PORT="$NATIVE_GATEWAY_PORT" GOMAXPROCS="$CPUS" \
		LOG_MESSAGE_CONTENT=false \
		"$NATIVE_BIN" --stub="$dir" proto/service.proto >/dev/null 2>&1 &

	local pid=$!
	if [[ "$wait_for_ready" == true ]]; then
		wait_ready "$NATIVE_GRPC_PORT" 300
	fi

	echo "$pid $NATIVE_GRPC_PORT $NATIVE_HTTP_PORT"
}

stop_native() {
	[[ -n "${NATIVE_PID:-}" ]] || return 0
	kill "$NATIVE_PID" 2>/dev/null || true
	wait "$NATIVE_PID" 2>/dev/null || true
	NATIVE_PID=""

	local waited=0
	while lsof -ti "tcp:$NATIVE_GRPC_PORT" >/dev/null 2>&1; do
		sleep 0.05
		waited=$(awk -v w="$waited" 'BEGIN{printf "%.2f", w+0.05}')
		if awk -v w="$waited" 'BEGIN{exit !(w>30)}'; then
			echo "native port $NATIVE_GRPC_PORT still held after stop" >&2
			return 1
		fi
	done
}

start_engine() {
	local image="$1" stubs="$2" cid grpc_port http_port fixed_grpc_port="${3:-}" wait_for_ready="${4:-true}"
	local -a grpc_publish=(-p 127.0.0.1::4770)
	if [[ -n "$fixed_grpc_port" ]]; then
		grpc_publish=(-p "127.0.0.1:$fixed_grpc_port:4770")
	fi
	local -a engine_env=()
	if [[ "$image" == "$BAVIX_IMAGE" ]]; then
		engine_env=(-e LOG_MESSAGE_CONTENT=false)
	fi
	if ! cid="$(docker run -d --cpus="$CPUS" --memory="$MEMORY" \
		"${grpc_publish[@]}" -p 127.0.0.1::4771 \
		"${engine_env[@]}" \
		-v "$(pwd)/proto:/proto:ro" \
		-v "$(pwd)/$stubs:/stub/$stubs:ro" \
		"$image" --stub=/stub /proto/service.proto)"; then
		echo "failed to start $image" >&2
		return 1
	fi

	grpc_port="$fixed_grpc_port"
	if [[ -z "$grpc_port" ]]; then
		grpc_port="$(docker port "$cid" 4770/tcp | head -1 | cut -d: -f2)"
	fi
	http_port="$(docker port "$cid" 4771/tcp | head -1 | cut -d: -f2)"
	if [[ -z "$grpc_port" || -z "$http_port" ]]; then
		docker rm -f "$cid" >/dev/null 2>&1 || true
		echo "failed to read published ports for $cid" >&2
		return 1
	fi

	if [[ "$wait_for_ready" == true ]]; then
		wait_ready "$grpc_port" 300
	fi

	echo "$cid $grpc_port $http_port"
}

measure_startup() {
	local name="$1" image="$2" times cid grpc http start end i checker_pid checker_fd status started

	times="$(mktemp)"

	for ((i = 1; i <= STARTUP_RUNS; i++)); do
		lsof -ti "tcp:$NATIVE_GRPC_PORT" >/dev/null 2>&1 && {
			echo "port $NATIVE_GRPC_PORT busy" >&2
			return 1
		}
		coproc READY_CHECKER { "$READY_BIN" "$SERVICE" "127.0.0.1:$NATIVE_GRPC_PORT"; }
		checker_pid="$READY_CHECKER_PID"
		checker_fd="${READY_CHECKER[0]}"
		if ! IFS= read -r -t 10 -u "$checker_fd" status || [[ "$status" != client-ready ]]; then
			kill "$checker_pid" 2>/dev/null || true
			wait "$checker_pid" 2>/dev/null || true
			exec {checker_fd}<&-
			echo "startup readiness client failed to initialize" >&2
			return 1
		fi

		start="$(now_epoch)"
		if [[ "$image" == native ]]; then
			read -r cid grpc http < <(start_native "$STARTUP_BASE-equals.json" false)
			NATIVE_PID="$cid"
		else
			if ! started="$(start_engine "$image" "$STARTUP_BASE-equals.json" "$NATIVE_GRPC_PORT" false)"; then
				kill "$checker_pid" 2>/dev/null || true
				wait "$checker_pid" 2>/dev/null || true
				exec {checker_fd}<&-
				return 1
			fi
			read -r cid grpc http <<<"$started"
			CURRENT_CID="$cid"
		fi
		if ! IFS= read -r -t 300 -u "$checker_fd" status || [[ "$status" != service-ready ]]; then
			kill "$checker_pid" 2>/dev/null || true
			wait "$checker_pid" 2>/dev/null || true
			exec {checker_fd}<&-
			if [[ "$image" == native ]]; then
				stop_native
			else
				docker rm -f "$cid" >/dev/null 2>&1 || true
				CURRENT_CID=""
			fi
			echo "timed out waiting for $SERVICE on gRPC port $NATIVE_GRPC_PORT" >&2
			return 1
		fi
		end="$(now_epoch)"
		wait "$checker_pid"
		exec {checker_fd}<&-

		awk -v s="$start" -v e="$end" 'BEGIN{printf "%.3f\n", e-s}' >>"$times"

		if [[ "$image" == native ]]; then
			stop_native
		else
			docker rm -f "$cid" >/dev/null
			CURRENT_CID=""
		fi

		if ((STARTUP_RUNS >= 10 && i % (STARTUP_RUNS / 10) == 0)); then
			echo "  [$name] startup $i/$STARTUP_RUNS" >&2
		fi
	done

	awk '{ if(NR==1||$1<min)min=$1; if(NR==1||$1>max)max=$1; sum+=$1; n++ }
         END{ printf "{\"min\":%.3f,\"avg\":%.3f,\"max\":%.3f,\"runs\":%d}", min, sum/n, max, n }' "$times"
	rm -f "$times"
}

# sample_usage appends "cpu_percent rss_mb" once a second. Container CPU comes
# from docker stats, which is already an interval rate; the native process is
# read from /proc so the figure is the same kind of number -- `ps -o %cpu` on
# Linux reports an average over the process lifetime, which dilutes with idle
# time and is not comparable.
sample_usage() {
	local name="$1" target="$2" out="$3"
	: >"$out"

	if [[ "$name" == native ]]; then
		local ticks prev now delta rss
		ticks="$(getconf CLK_TCK)"
		prev="$(awk '{print $14 + $15}' "/proc/$target/stat" 2>/dev/null || echo 0)"

		while :; do
			sleep 1
			now="$(awk '{print $14 + $15}' "/proc/$target/stat" 2>/dev/null)" || break
			rss="$(awk '{printf "%.1f", $24 * 4096 / 1048576}' "/proc/$target/stat" 2>/dev/null)"
			delta="$(awk -v a="$prev" -v b="$now" -v t="$ticks" 'BEGIN{printf "%.1f", (b - a) * 100 / t}')"
			echo "$delta $rss" >>"$out"
			prev="$now"
		done

		return
	fi

	while :; do
		docker stats --no-stream --format '{{.CPUPerc}} {{.MemUsage}}' "$target" 2>/dev/null |
			awk '{gsub(/%/,"",$1); mem=$2;
                    if (mem ~ /GiB/) {gsub(/GiB/,"",mem); mem*=1024}
                    else if (mem ~ /MiB/) {gsub(/MiB/,"",mem)}
                    else if (mem ~ /KiB/) {gsub(/KiB/,"",mem); mem/=1024}
                    printf "%.1f %.1f\n", $1, mem}' >>"$out"
		sleep 1
	done
}

# summarize_usage reports averages, not peaks. A peak read from `docker stats`
# is not a real quantity: it derives the percentage from its own sampling
# window, which does not line up with the 100 ms CFS quota periods, so short
# bursts read above the container's own CPU limit.
summarize_usage() {
	awk '{ csum += $1+0
           if ($2+0 > mem) mem = $2+0; msum += $2+0
           n++ }
         END { if (n == 0) { print "null"; exit }
               printf "{\"cpu_avg\":%.1f,\"mem_peak_mb\":%.1f,\"mem_avg_mb\":%.1f,\"samples\":%d}",
                      csum/n, mem, msum/n, n }' "$1"
}

verify_stubs() {
	local name="$1" port="$2" loaded
	if [[ "$name" == "tkpd" ]]; then
		loaded="$(curl -sf "http://127.0.0.1:$port/" | jq '[.[][]|length]|add')"
	else
		loaded="$(curl -sf -D - -o /dev/null "http://127.0.0.1:$port/api/stubs?limit=1" |
			awk -F': *' 'tolower($1)=="x-total-count"{gsub(/\r/,"",$2); print $2}')"
	fi

	if [[ "$loaded" != "$COUNT" ]]; then
		echo "[$name] expected $COUNT stubs loaded, admin API reports $loaded" >&2
		return 1
	fi
}

run_engine() {
	local name="$1" image="$2" write_meta="${3:-true}" cid grpc http size_mb startup started
	local levels start end step maximum direction index next level scenario gctf stubs connections report
	local usage_raw sampler
	local detail_args=()

	echo "[$name] $image"

	if ((STARTUP_RUNS > 0)); then
		startup="$(measure_startup "$name" "$image")"
	else
		startup=null
	fi

	IFS=',' read -ra levels <<<"$CONCURRENCY_LEVELS"
	for level in "${levels[@]}"; do
		if [[ ! "$level" =~ ^[1-9][0-9]*$ ]]; then
			echo "BENCH_CONCURRENCY_LEVELS must be positive integers; got $CONCURRENCY_LEVELS" >&2
			return 1
		fi
	done
	start="${levels[0]}"
	end="${levels[-1]}"
	step=1
	direction=1
	((start > end)) && direction=-1
	if ((${#levels[@]} > 1)); then
		step=$((levels[1] - levels[0]))
		((step < 0)) && step=$((-step))
		if ((step == 0)); then
			echo "BENCH_CONCURRENCY_LEVELS must contain distinct levels" >&2
			return 1
		fi
		for ((index = 1; index < ${#levels[@]}; index++)); do
			next=$((levels[index - 1] + direction * step))
			if ((index == ${#levels[@]} - 1)); then
				if ((direction > 0 && next > end)); then
					next="$end"
				elif ((direction < 0 && next < end)); then
					next="$end"
				fi
			fi
			local expected="${levels[index]}"
			if ((next != expected)); then
				echo "BENCH_CONCURRENCY_LEVELS must form a regular sweep; got $CONCURRENCY_LEVELS" >&2
				return 1
			fi
		done
	fi
	maximum=$((start > end ? start : end))

	for scenario in $SCENARIOS; do
		gctf="$(scenario_gctf "$scenario")"
		[[ -e "$gctf" ]] || {
			echo "missing $gctf for scenario $scenario" >&2
			return 1
		}

		stubs="$(scenario_stubs "$scenario")"

		if [[ "$image" == native ]]; then
			read -r cid grpc http < <(start_native "$stubs")
			NATIVE_PID="$cid"
		else
			if ! started="$(start_engine "$image" "$stubs")"; then
				return 1
			fi
			read -r cid grpc http <<<"$started"
			CURRENT_CID="$cid"
		fi

		verify_stubs "$name" "$http"

		usage_raw="$(mktemp)"
		report="$RESULTS/$name-$scenario.json"
		connections=$((maximum < CONNECTIONS ? maximum : CONNECTIONS))
		detail_args=()
		if [[ "$scenario" == "mixed" ]]; then
			detail_args+=(--collect-details)
		fi

		echo "[$name/$scenario] grpctestify bench: concurrency=$start..$end step=$step connections=$connections duration=$SWEEP_DURATION"
		sample_usage "$image" "$cid" "$usage_raw" &
		sampler=$!
		GRPCTESTIFY_ADDRESS="127.0.0.1:$grpc" grpctestify bench "$gctf" \
			--requests "$REQUESTS" \
			--max-duration "$SWEEP_DURATION" \
			--warmup "$WARMUP" \
			--concurrency "$maximum" \
			--concurrency-schedule step \
			--concurrency-start "$start" \
			--concurrency-end "$end" \
			--concurrency-step "$step" \
			--connections "$connections" \
			--request-timeout "$REQUEST_TIMEOUT" \
			"${detail_args[@]}" \
			--log-format json \
			--log-output "$report" >/dev/null

		if [[ "$image" == native ]]; then
			kill -0 "$cid" 2>/dev/null || {
				echo "[$name] process died mid-run" >&2
				return 1
			}
		else
			[[ "$(docker inspect -f '{{.State.Running}}' "$cid")" == "true" ]] || {
				echo "[$name] container stopped mid-run" >&2
				return 1
			}
		fi

		kill "$sampler" 2>/dev/null || true
		wait "$sampler" 2>/dev/null || true

		summarize_usage "$usage_raw" >"$RESULTS/$name-$scenario-usage.json"
		rm -f "$usage_raw"

		jq -c --argjson concurrency "$start" '
			if (.levels | length) > 0 then
				[.levels[] | {concurrency, rps: .summary.rps_observed}]
			else
				[{concurrency: $concurrency, rps: .summary.rps_observed}]
			end' "$report" >"$RESULTS/$name-$scenario-throughput.json"

		if [[ "$image" == native ]]; then
			stop_native
		else
			docker rm -f "$cid" >/dev/null
			CURRENT_CID=""
		fi
	done

	if [[ "$write_meta" == true ]]; then
		if [[ "$image" == native ]]; then
			size_mb="$(awk -v b="$(stat -c %s "$NATIVE_BIN")" 'BEGIN{printf "{\"amd64\":%.2f}\n", b/1048576}')"
		else
			size_mb="$(image_size_mb "$image")"
		fi
		jq -n --arg image "$image" --argjson size_mb "$size_mb" \
			--argjson startup "$startup" \
			--argjson cpus "$CPUS" --arg memory "$MEMORY" \
			'{image: $image, size_mb: $size_mb, startup: $startup,
          limits: {cpus: $cpus, memory: $memory}}' \
			>"$RESULTS/$name-meta.json"
	fi
}

measure_glob() {
	COUNT=500
	RESULTS="results-$COUNT"
	STARTUP_RUNS=0
	SCENARIOS=glob
	mkdir -p "$RESULTS"
	"$GEN_BIN" gen "$COUNT" "$STUBS_BASE" "$CSV_FILE"

	for engine in bavix native; do
		for suffix in glob-c1.json glob-c100.json glob.json glob-throughput.json glob-usage.json; do
			if [[ -e "$RESULTS/$engine-$suffix" ]]; then
				echo "refusing to overwrite existing result: $RESULTS/$engine-$suffix" >&2
				return 1
			fi
		done
	done

	run_engine bavix "$BAVIX_IMAGE" false
	run_engine native native false
	STARTUP_RUNS="${BENCH_STARTUP_RUNS:-50}"
	SCENARIOS="${BENCH_SCENARIOS:-equals contains matches miss mixed}"
	echo "done -> $RESULTS/*-glob*"
}

measure() {
	local configured_startup_runs="$STARTUP_RUNS"

	for COUNT in $COUNTS; do
		RESULTS="results-$COUNT"
		mkdir -p "$RESULTS"

		echo "=== $COUNT stubs -> $RESULTS/"
		"$GEN_BIN" gen "$COUNT" "$STUBS_BASE" "$CSV_FILE"
		if [[ " $SCENARIOS " == *" mixed "* ]]; then
			"$GEN_BIN" mixed "$COUNT" "$STUBS_BASE-mixed.json" tests/mixed
		fi

		run_engine bavix "$BAVIX_IMAGE"
		run_engine native native
		run_engine tkpd "$TKPD_IMAGE"

		STARTUP_RUNS=0
	done

	STARTUP_RUNS="$configured_startup_runs"

	echo "done -> results-*/"
}

# Everything below measures the settings the run above holds fixed: what the
# host and the load generator can reach, how much of it a container gets per
# CPU granted, where concurrency stops buying throughput, how wide the spread
# is at a given request count, and what a connection costs the client.
CAL_STUBS="${CAL_STUBS:-500}"
CAL_DURATION="${CAL_DURATION:-10s}"
CAL_CPU_LEVELS="${CAL_CPU_LEVELS:-2 4 6}"
CAL_CONCURRENCY_START="${CAL_CONCURRENCY_START:-100}"
CAL_CONCURRENCY_END="${CAL_CONCURRENCY_END:-800}"
CAL_CONCURRENCY_STEP="${CAL_CONCURRENCY_STEP:-100}"
CAL_WINDOW_COUNTS="${CAL_WINDOW_COUNTS:-50000 150000 300000}"
CAL_WINDOW_REPEATS="${CAL_WINDOW_REPEATS:-3}"
CAL_CONNECTION_LEVELS="${CAL_CONNECTION_LEVELS:-1 8}"

# cal_bench runs one measurement and echoes "rps p99_ms client_cpu_percent".
# Client CPU is the generator's own accounting, not the host's.
cal_bench() {
	local port="$1" report="$2"
	shift 2

	GRPCTESTIFY_ADDRESS="127.0.0.1:$port" grpctestify bench tests/match.gctf \
		--max-duration "$CAL_DURATION" \
		--warmup "$WARMUP" \
		--request-timeout "$REQUEST_TIMEOUT" \
		--log-format json \
		--log-output "$report" "$@" >/dev/null

	jq -r '[.summary.rps_observed,
            ((.latency_distribution[] | select(.percentile == 99) | .latency_ns) / 1e6),
            (.client_cost.cores_used * 100)] | @tsv' "$report"
}

cal_record() {
	jq -c -n --arg group "$1" --arg point "$2" --argjson rps "$3" \
		--argjson p99_ms "$4" --argjson client_cpu_percent "$5" \
		'{group: $group, point: $point, rps: $rps, p99_ms: $p99_ms,
          client_cpu_percent: $client_cpu_percent}' >>"$RESULTS/calibration.jsonl"
}

calibrate() {
	local cpus level requests rps p99 cpu lo hi sum i cid grpc http started

	RESULTS=results-calibration
	mkdir -p "$RESULTS"
	: >"$RESULTS/calibration.jsonl"

	COUNT="$CAL_STUBS"
	"$GEN_BIN" gen "$COUNT" "$STUBS_BASE" "$CSV_FILE"

	# --calibrate answers the document against a no-op target inside the client
	# itself. Both ends then share the host, so the figure is not a ceiling for
	# a real run -- it is what this document costs before an engine is involved.
	echo "=== client floor: no-op target inside the load generator"
	read -r rps p99 cpu < <(cal_bench 0 "$RESULTS/client-floor.json" \
		--calibrate --requests "$REQUESTS" --concurrency 100 --connections "$CONNECTIONS")
	printf '  %10.0f req/s  p99 %6.2f ms  client %5.0f %% CPU\n' "$rps" "$p99" "$cpu"
	cal_record floor "no-op target" "$rps" "$p99" "$cpu"

	echo "=== CPU limit: container, $COUNT stubs, concurrency 100"
	for cpus in $CAL_CPU_LEVELS; do
		CPUS="$cpus"
		if ! started="$(start_engine "$BAVIX_IMAGE" "$STUBS_BASE-equals.json")"; then
			return 1
		fi
		read -r cid grpc http <<<"$started"
		CURRENT_CID="$cid"
		read -r rps p99 cpu < <(cal_bench "$grpc" "$RESULTS/cpus-$cpus.json" \
			--requests "$REQUESTS" --concurrency 100 --connections "$CONNECTIONS")
		printf '  %-2s CPUs %10.0f req/s  p99 %6.2f ms\n' "$cpus" "$rps" "$p99"
		cal_record cpus "$cpus CPUs" "$rps" "$p99" "$cpu"
		docker rm -f "$cid" >/dev/null
		CURRENT_CID=""
	done
	CPUS="${BENCH_CPUS:-4}"

	if ! started="$(start_engine "$BAVIX_IMAGE" "$STUBS_BASE-equals.json")"; then
		return 1
	fi
	read -r cid grpc http <<<"$started"
	CURRENT_CID="$cid"

	# One process walks the whole concurrency ladder and reports a row per
	# level, so the levels share a server, a warmup and a connection pool.
	echo "=== concurrency: container at $CPUS CPUs, $COUNT stubs"
	GRPCTESTIFY_ADDRESS="127.0.0.1:$grpc" grpctestify bench tests/match.gctf \
		--concurrency "$CAL_CONCURRENCY_START" \
		--concurrency-schedule step \
		--concurrency-start "$CAL_CONCURRENCY_START" \
		--concurrency-end "$CAL_CONCURRENCY_END" \
		--concurrency-step "$CAL_CONCURRENCY_STEP" \
		--concurrency-step-duration "$CAL_DURATION" \
		--connections "$CONNECTIONS" \
		--warmup "$WARMUP" \
		--request-timeout "$REQUEST_TIMEOUT" \
		--log-format json \
		--log-output "$RESULTS/concurrency-sweep.json" >/dev/null

	jq -r '.levels[] | [.concurrency, .summary.rps_observed,
            ((.latency_distribution[] | select(.percentile == 99) | .latency_ns) / 1e6)] | @tsv' \
		"$RESULTS/concurrency-sweep.json" |
		while read -r level rps p99; do
			printf '  concurrency %-4s %10.0f req/s  p99 %6.2f ms\n' "$level" "$rps" "$p99"
			cal_record concurrency "concurrency $level" "$rps" "$p99" 0
		done

	echo "=== measurement window: $CAL_WINDOW_REPEATS repeats per request count"
	for requests in $CAL_WINDOW_COUNTS; do
		lo=""
		hi=""
		sum=0
		for ((i = 1; i <= CAL_WINDOW_REPEATS; i++)); do
			read -r rps p99 cpu < <(cal_bench "$grpc" "$RESULTS/window-$requests-$i.json" \
				--requests "$requests" --concurrency 100 --connections "$CONNECTIONS")
			cal_record window "$requests req, repeat $i" "$rps" "$p99" "$cpu"
			lo="$(awk -v a="$lo" -v b="$rps" 'BEGIN{print (a == "" || b < a) ? b : a}')"
			hi="$(awk -v a="$hi" -v b="$rps" 'BEGIN{print (a == "" || b > a) ? b : a}')"
			sum="$(awk -v s="$sum" -v b="$rps" 'BEGIN{print s + b}')"
		done
		awk -v n="$requests" -v lo="$lo" -v hi="$hi" -v s="$sum" -v r="$CAL_WINDOW_REPEATS" \
			'BEGIN{printf "  %-7s req/level  %.0f req/s avg  %.1f %% spread\n",
                   n, s/r, (hi - lo) * 100 / (s/r)}'
	done

	echo "=== connections: what the client spends per 1000 req/s"
	for level in $CAL_CONNECTION_LEVELS; do
		read -r rps p99 cpu < <(cal_bench "$grpc" "$RESULTS/connections-$level.json" \
			--requests "$REQUESTS" --concurrency 100 --connections "$level")
		awk -v c="$level" -v r="$rps" -v cpu="$cpu" \
			'BEGIN{printf "  %-2s connections %10.0f req/s  %.1f %% client CPU per 1000 req/s\n",
                   c, r, cpu * 1000 / r}'
		cal_record connections "$level connections" "$rps" "$p99" "$cpu"
	done

	docker rm -f "$cid" >/dev/null
	CURRENT_CID=""

	echo "done -> $RESULTS/"
}

case "${1:-measure}" in
measure) measure ;;
glob) measure_glob ;;
calibrate) calibrate ;;
*)
	echo "usage: ${BASH_SOURCE[0]##*/} [measure|glob|calibrate]" >&2
	exit 2
	;;
esac
