# Benchmarks

[Back to the README](../README.md#performance)

## Go benchmarks

Run the Go benchmarks from the repository root:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkRun$' -benchmem -count=10
```

The benchmarks cover finding and decoding the config, resolving flags, dry-run output and target help, each with one and with fifty targets.

They never start a target, since a function that does nothing stands in for it.
To compare startup costs, measure a built `via` binary separately.

## Comparison with a shell wrapper

`scripts/bench` times via's newest tag against `bench/wrapper.sh`, a shell script that maps the same flags by hand:

```sh
BENCH_RUNS=200 scripts/bench
```

It writes `results.json`, `results-time.svg` and `results-memory.svg`, and needs GNU time, which macOS names `gtime`.
Each round runs the two in turn, first to time them and then again under GNU time to read the peak memory of their largest process, and the first three rounds are not counted.
Every run must print the same lines from `grep`, or the benchmark stops.
Via reads its target from `examples/search.toml`, and the wrapper holds the same target in its own code.
`/bin/sh` runs the wrapper, and `results.json` names which shell that is.

`scripts/bench` refuses to start while the one-minute load average is above 1.5, unless `BENCH_ANY_LOAD=1` is set; `results.json` records the load.

`scripts/compared` tests each row of the README's comparison table that a command can show, on the targets in `bench/via.toml` and `bench/wrapper.sh`.
It prints each command that behaves another way, and exits 1 when there is one.
