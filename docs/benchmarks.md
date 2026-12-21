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

## Comparison with just and Task

`scripts/bench` times via's newest tag against a `just` and a `task` program, which it takes as paths:

```sh
BENCH_RUNS=200 scripts/bench "$(command -v just)" "$(command -v task)"
```

It writes `results.json`, `results-time.svg` and `results-memory.svg`, and needs GNU time, which macOS names `gtime`.
Each round runs the tools in turn, first to time them and then again under GNU time to read the peak memory of their largest process, and the first three rounds are not counted.
Every run must print the same lines from `grep`, or the benchmark stops.
It runs `examples/search.toml` against the same target written in `bench/justfile` and `bench/Taskfile.yml`.

It refuses to start while the one-minute load is above 1.5, unless `BENCH_ANY_LOAD=1` is set; `results.json` records the load.

`scripts/compared` takes the same two paths and tries the rows of the README's comparison table, on the targets in `bench/`.
It prints each command that behaves another way, and exits 1 when there is one.
