# Run the benchmarks

[Start here](start.md)

## Time via's own work

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkRun$' -benchmem -count=10
```

This times finding and reading `via.toml`, turning flags into arguments, `--dry-run` and target help, with one target and with fifty. It never starts a command, so time a built `via` to see what a start costs.

## Compare with a shell script

```sh
BENCH_RUNS=200 scripts/bench
```

This times the newest release against `bench/wrapper.sh`, a script that maps the same flags by hand. It writes the numbers to `charts.json`, and has [stave](https://github.com/whaaaley/stave) draw `assets/results-time.svg` and `assets/results-memory.svg` from them.

It needs [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time, which macOS names `gtime`.

It won't start while the computer is busy, with a load above 1.5. Set `BENCH_ANY_LOAD=1` to run it anyway.

## What the comparison measures

- Both must first print the same lines from `grep`, or the benchmark stops.
- hyperfine reads the time, and GNU time the peak memory of the largest process, over as many runs. The first three don't count.
- Via reads its target from `examples/search.toml`. The script holds the same one in its code.
- `/bin/sh` runs the script; `charts.json` says which shell that is.
- On Linux, 2 MiB huge pages are off for both while memory is read. One more or less would move a peak by 2 MiB.

## Check the comparison table

```sh
scripts/compared
```

This tries the rows of the table in the README that a command can show. It prints each command that behaves another way, and exits 1 when there is one.
