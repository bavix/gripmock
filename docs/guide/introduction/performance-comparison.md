---
title: GripMock Performance Benchmarks
---

# GripMock Performance Benchmarks

Bavix GripMock `v3.24.0` vs Tokopedia GripMock `v1.14.0` · gRPC throughput,
latency, memory, and startup

This benchmark measures three configurations with the same generated stubs,
gRPC definitions, and `grpctestify` workloads: Bavix Docker, Bavix native
without Docker, and Tokopedia Docker. Native is a separate reference, not a
like-for-like Docker deployment.

The primary comparison is Bavix Docker vs Tokopedia Docker: headline throughput
uses concurrency 100 and `grpctestify` v1.11.14, with one run per matrix point.

| Key result | Measurement |
| --- | ---: |
| Exact-match throughput at 500 stubs, concurrency 100, Bavix Docker vs Tokopedia Docker | **34,293 vs 6,127 req/s (5.6×)** |
| Exact-match throughput at 500,000 stubs, concurrency 100, Bavix Docker vs Tokopedia Docker | **34,739 vs 33 req/s** |
| Average startup to reflection-ready, 50 launches, Bavix Docker vs Tokopedia Docker | **0.38 vs 1.64 s** |
| Published Bavix image size, compressed | **19.17 MB** |

At 500 stubs, Bavix is about 5.6× faster in this run. At 500,000 stubs,
Tokopedia reaches 33 req/s as its generated gRPC handler routes requests
through HTTP `/find` and linearly scans the matching stub slice; Bavix uses
in-process indexed lookup.

## 1. Throughput and scale

Exact-match throughput for all three configurations. Higher is better. Bavix
Docker vs Tokopedia Docker is the direct deployment comparison; native is a
non-Docker reference. Stub counts are categorical, not equal numeric intervals.

| Stubs | Bavix Docker, req/s | Bavix native, req/s | Tokopedia Docker, req/s |
| ---: | ---: | ---: | ---: |
| 500 | 34,293 | 42,212 | 6,127 |
| 10,000 | 34,149 | 42,005 | 545 |
| 500,000 | 34,739 | 42,825 | 33 |

These are concurrency-100 results from one run per matrix point. Bavix Docker
throughput remains in a narrow range across the three fixture sizes. In this
workload, Tokopedia throughput drops as the stub set grows.

Tokopedia's generated gRPC handler sends each request through a local HTTP
`/find` handler, which scans the matching service/method's stub slice. A
no-match request cannot stop at an early candidate. Bavix performs lookup
in-process and can narrow candidates for supported unary request shapes before
the usual matcher verifies them. The benchmark did not profile these costs
separately, so the measurements do not isolate the contribution of each path.

## 2. Latency

The latency chart is for **500 stubs**, not the 500,000-stub case. It combines
the concurrency-1 and concurrency-100 measurements; lower is better. The
concurrency-100 p99 values below come from that workload's concurrency-100
measurement, not from the combined chart.

At this point, p99 is 7.79 ms for Bavix Docker, 6.84 ms for Bavix native, and
24.28 ms for Tokopedia Docker. Do not extrapolate the chart to other stub
counts: latency is recorded for the chart's stated workload only.

## 3. CPU and memory

CPU efficiency is observed requests per second divided by average CPU cores
used. It is a throughput-per-core ratio, not a standalone CPU percentage. The
memory chart uses average Docker `docker stats` samples for container runs and
process RSS samples for native during `equals` at concurrency 100.

![Average memory under load by stub count, with Docker stats and native RSS distinguished](/bench/memory-usage.svg)

| Stubs | Bavix Docker stats avg | Bavix native RSS avg | Tokopedia Docker stats avg | Samples, Bavix / native / Tokopedia |
| ---: | ---: | ---: | ---: | ---: |
| 500 | 364.2 MiB | 407.8 MiB | 93.7 MiB | 10 / 19 / 11 |
| 10,000 | 398.2 MiB | 430.0 MiB | 115.0 MiB | 10 / 19 / 11 |
| 500,000 | 1,638.3 MiB | 1,612.4 MiB | 1,030.8 MiB | 10 / 18 / 12 |

Memory figures are averages of samples from one workload run. Docker stats and
process RSS use different accounting, so native is a reference rather than a
direct memory-efficiency comparison. Sampling counts differ; treat values as
observations rather than a precise ranking. Peak memory under load is higher
than the startup footprint and should be considered when sizing deployments.
The legacy `memory_mb` field was captured before the script verified that stubs
had finished loading; the chart uses later workload samples.

## 4. Startup and image size

Startup is measured until gRPC reflection responds with one stub loaded. The
chart summarizes 50 launches at 500 stubs.

| Metric | Bavix Docker | Bavix native | Tokopedia Docker |
| --- | ---: | ---: | ---: |
| Startup average | 0.38 s | 0.21 s | 1.64 s |
| Startup maximum | 0.44 s | 0.26 s | 1.92 s |
| Unpacked Linux/amd64 benchmark image | 56.05 MiB | Not a Docker image | 721.48 MiB |

![Unpacked Docker image sizes](/bench/image-size.svg)

The Bavix benchmark image was built from the same Linux/amd64 executable used
for native measurements and includes Go debug symbols. These are unpacked local
image sizes, not compressed registry-transfer sizes; the published image's
compressed size (19.17 MB above) is a different measure. Native executable
size is not a Docker image and is excluded.

## 5. Supplementary charts and native-mode reference

Native Bavix uses the same application source with `GOMAXPROCS=4`; it is not a
like-for-like deployment comparison with either Docker image. In this run,
native throughput was higher than Bavix Docker at concurrency 100 and lower at
concurrency 1 for many workloads. The benchmark does not isolate container,
scheduling, CPU-frequency, or measurement overhead, so it reports the
difference without attributing a cause.

The following benchmark charts include all three configurations. Throughput
charts show peak requests/sec across the concurrency sweep unless noted in the
chart caption.

![Exact-match throughput by stub count](/bench/throughput-equals.svg)

![No-match throughput by stub count](/bench/throughput-miss.svg)

![Mixed-workload throughput by stub count](/bench/throughput-mixed.svg)

![Throughput by matcher kind](/bench/matcher-kinds.svg)

The `matches` fixture uses anchored patterns reducible to literal lookup. It is
not a general-purpose regular-expression benchmark. Tokopedia does not support
`glob`; that chart shows N/A rather than estimating a result.

![Latency distribution at 500 stubs, merged across concurrency 1 and 100](/bench/latency-percentiles.svg)

![CPU efficiency by stub count](/bench/efficiency-cpu.svg)

![Startup readiness over 50 launches](/bench/startup-ready.svg)

## 6. Method and correctness

The benchmark ran on an AMD Ryzen 5 5600G host with Debian 12 / Linux
6.1.0-57-amd64, x86_64. Bavix was built from the root Dockerfile using Go
1.27.5, with an Alpine 3.25.0 runtime image. The Docker engines had limits of
4 CPUs and 8 GiB; the native process used `GOMAXPROCS=4`. The matrix covers
500, 10,000, and 500,000 stubs; `equals`, `contains`, `matches`, `miss`, and
`mixed` workloads; and concurrency 1 and 100. The client used `grpctestify`
v1.11.14, with 8 connections. Each matrix point is one run; startup used 50
launches. Of the 47 RPC reports, 22 reached the configured time limit; the
other 25 completed the request target. All reports had zero failed assertions.

The Dockerfiles use major.minor image tags so rebuilds can receive later
patch releases. These results correspond to the patch versions reported above;
future builds may resolve to newer patches.

Bavix Docker and native runs set `LOG_MESSAGE_CONTENT=false`, avoiding
request/response JSON serialization for per-call logs. This disabled Bavix
per-call content logs to match Tokopedia's lighter logging; Tokopedia has no
equivalent setting. Both implementations used the same protocol definitions,
fixtures, client workload, and resource limits; the engines were run
sequentially, not concurrently.

The 90 matrix measurement points and four additional `glob` measurement points
passed their scenario checks. The `miss` workload intentionally returns a
non-OK gRPC status; all such responses passed their expected-miss assertions.

## 7. Reproduce

Requires Docker, Go 1.27.5, and `grpctestify` v1.11.14.

```bash
BAVIX_IMAGE=gripmock-bench-official:3.24.0 BENCH_VERSION=3.24.0 make bench-image
BENCH_SKIP_BUILD=true BENCH_STARTUP_RUNS=50 BENCH_MAX_LOAD=2.0 \
  BAVIX_IMAGE=gripmock-bench-official:3.24.0 make bench-run
BENCH_SKIP_BUILD=true BENCH_STARTUP_RUNS=50 BENCH_MAX_LOAD=2.0 \
  BAVIX_IMAGE=gripmock-bench-official:3.24.0 ./bench/run.sh glob
make bench-chart
```

[`bench/run.sh`](https://github.com/bavix/gripmock/blob/master/bench/run.sh)
creates the shared fixtures and runs measurements. Workload fixtures are in
[`bench/tests/`](https://github.com/bavix/gripmock/tree/master/bench/tests),
and [`bench/chart.go`](https://github.com/bavix/gripmock/blob/master/bench/chart.go)
generates the SVG charts.

## 8. Limitations

- Results describe these versions, workloads, host, and one run per matrix
  point; they are not confidence intervals or a universal ranking.
- The `matches` fixture is reducible to literal lookup and does not represent
  arbitrary regular expressions.
- The native-vs-Docker comparison measures the combined deployment difference,
  not a pure containerization cost. The container uses Docker CPU/memory limits
  and a published bridge-network port; native uses `GOMAXPROCS=4` without matching
  cgroup limits. The benchmark does not isolate those effects.
- Memory is sampled during one run, with small and uneven sample counts.
- Exact-match throughput at concurrency 100 was 1.3% higher at 500,000 stubs
  than at 500 in this run. There is one run per point, and the benchmark does
  not measure cold versus warm cache behavior, so this does not establish a
  cache-warming effect.
