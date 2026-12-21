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
