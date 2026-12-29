# Start here

Via gives several commands the same flags. You say once what each flag means to each command.

## 1. Name your commands

`curl` and `wget` both save a page, with flags of their own. Save this as `via.toml` in an empty folder:

```toml
version = 1

[target.curl]
argv = ["curl", "--location"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]

[target.wget]
argv = ["wget"]
flags.out = ["--output-document={}"]
flags.quiet = ["--quiet"]
```

| Part | Says |
| --- | --- |
| `[target.curl]` | the name you call it by; via calls each command a target |
| `argv` | the command, with what it always gets |
| `flags.out` | what `--out` becomes; its value takes the place of `{}` |
| `flags.quiet` | what `--quiet` becomes; without `{}` it takes no value |

## 2. See what would run

```sh
via --dry-run curl --quiet --out page.html -- https://example.com
```

Nothing runs. Via prints the command, one argument on each line:

```
curl
--location
--silent
--output
page.html
https://example.com
```

What stands after `--` goes to the command as it is.

## 3. Run it

Leave out `--dry-run`:

```sh
via curl --quiet --out page.html -- https://example.com
via wget --quiet --out page.html -- https://example.com
```

If you have both commands, both save the page. Your scripts now need only one set of flags.

## What next

| I want to | Read |
| --- | --- |
| have two commands print the same lines | [Change what a command prints](filter-output.md) |
| pass something on to the next run, such as a session | [Keep a value for the next run](keep-a-value.md) |
| copy a finished `via.toml` | [the examples](../examples/) |
| look something up | [Reference](reference.md) |
| know why via refused | [Exit codes and refusals](reference.md#exit-codes-and-refusals) |
| time via | [Run the benchmarks](run-the-benchmarks.md) |
| know what keeps via fast | [About speed](about-speed.md) |
