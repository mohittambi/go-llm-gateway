# Benchmarks

**No results yet.** Performance has not been measured. This document defines how the gateway will be benchmarked.

## Target

The target is **proxy overhead p95 under 5 ms, excluding provider time**. This is a design goal, not a measured result. The full benchmark suite is planned for v1.0.0, once the chat API, cache, redaction, and telemetry are available.

## Questions

1. How much latency does the gateway add when it forwards a request?
2. How does that overhead change with concurrency, prompt size, redaction, caching, and tracing?
3. At what request rate do errors or latency start to rise?
4. How much time to first token does the gateway add to a streaming response?

## Environment to record

For every run, copy [BENCHMARKS.template.md](BENCHMARKS.template.md) to `docs/benchmarks/YYYY-MM-DD-short-description.md` and record:

- date, commit SHA, and whether the working tree had uncommitted changes;
- CPU model, number of cores, memory, operating system, and kernel;
- Go version, gateway version, k6 version, and versions of Redis and other containers;
- `GOMAXPROCS`, gateway configuration, log level, and tracing sample rate;
- where k6, the gateway, and Redis run, and whether they share a machine;
- CPU and memory limits if containers are used.

Record the local environment with commands such as:

```bash
git rev-parse HEAD
git status --short
go version
uname -a
lscpu
free -h
k6 version
```

On macOS, use `sysctl` or `system_profiler` for CPU and memory information.

The planned script below does not exist yet. After it is added in v1.0.0, the intended command will look like this:

```bash
k6 run --out json=/tmp/gateway-k6.json deploy/k6/gateway.js
```

Save the exact command and all environment settings with each report.

## Workload

Use the mock provider with deterministic response sizes and a configured delay. The mock removes variation and cost from external providers. Record its delay and response size.

Run a warm-up before collecting measurements, and exclude warm-up samples from the reported results. Use several independent runs. State the duration, virtual users or arrival rate, and total number of requests in the report.

| Scenario | Purpose |
| --- | --- |
| Direct mock baseline | Establish the cost of the local HTTP round trip without the gateway |
| Gateway, cache disabled | Measure forwarding and translation overhead |
| Gateway, unique prompts with redaction | Measure redaction cost and cache-miss overhead |
| Gateway, warm Redis cache | Measure shared cache hits |
| Gateway, in-memory cache | Measure local cache hits |
| Gateway, streaming | Measure time to first token and complete stream duration |
| Gateway, primary provider failing | Measure fallback behavior and error rate |
| Gateway, tracing enabled and disabled | Measure telemetry overhead |

Increase load in separate steps. Prefer an arrival-rate executor so that a slow gateway does not silently reduce the offered load; record dropped iterations if the generator cannot start requests on time.

## Measuring overhead

- Record the time spent in each provider attempt within the gateway, and calculate per-request overhead as the gateway's total processing time minus that provider time.
- Use a custom k6 metric only if the response exposes timing information. One option is to add a diagnostic response header enabled solely during benchmark runs.
- Also compare gateway latency with the direct mock baseline under the same load.
- Subtracting two separately calculated percentiles does not give the percentile of per-request overhead. Compute overhead percentiles from individual samples.
- If a custom header is unavailable, report end-to-end latency and the baseline separately and explain the limitation.

Report p50, p95, and p99 latency in milliseconds, throughput in requests per second, and error rate. Calculate percentiles from all raw samples or from correctly merged distributions; do not average percentiles. Report failed requests separately so that fast failures do not make latency look better.

Configure k6 to retain the required percentiles, for example with `summaryTrendStats: ["min", "med", "avg", "p(95)", "p(99)", "max"]`.

## Cost

Mock runs make no provider calls and incur no provider charges. Record infrastructure cost as not applicable for local runs, or give the source and date if the benchmark runs on paid infrastructure. Keep any live-provider measurements in a separate report.

## Results

### No results yet

| Scenario | Requests | p50 (ms) | p95 (ms) | p99 (ms) | Throughput (requests/s) | Error rate |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| | | | | | | |

## Reporting

Include variation between runs and any limitations, such as running the load generator on the same machine as the gateway. Link to raw output after removing sensitive data. Investigate unexpected results and publish them rather than discarding them.
