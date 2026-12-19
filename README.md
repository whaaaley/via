<h1 align="center">via</h1>

<p align="center">
  <a href="https://github.com/whaaaley/via/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/via/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/via"><img src="https://pkg.go.dev/badge/github.com/whaaaley/via.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Via is a command-line tool that translates flags from a shared flag interface into each configured command's own flags, then runs the command directly without a shell.

Different command-line tools spell the same option differently: `curl -o page.html` and `wget -O page.html` both write output to a file.
Via reads a [TOML](https://toml.io/) configuration file named `via.toml`.
Each named entry in `via.toml` is a target.
A target lists the command's base argument vector (`argv`: the executable followed by any fixed leading arguments) and maps each shared long flag (a flag starting with `--`) onto the arguments that target expects.
Each target can also declare an optional output filter command to turn the target's standard output into a shared line format.

For example, this `via.toml` gives `curl` and `wget` the same `--out` and `--quiet` flags, using `{}` as the placeholder for a value flag's argument (such as `--out page.html`), while a mapping without `{}` is a boolean flag taking no argument (such as `--quiet`):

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

With that configuration, `curl` and `wget` accept the same command line, with `--` separating via's flags from positional arguments passed unchanged to the target:

```sh
via curl --quiet --out page.html -- https://example.com
# runs: curl --location --silent --output page.html https://example.com

via wget --quiet --out page.html -- https://example.com
# runs: wget --quiet --output-document=page.html https://example.com
```

Via knows nothing about any tool: every target, flag and argument comes from `via.toml`.
Via starts each target directly through the operating system rather than through a shell, so no argument is split on spaces, expanded as a variable or re-quoted on the way to the target.

## Background

A script, alias or coding-agent harness that drives several similar tools often needs a single flag interface across those tools.
A shell alias cannot translate flags because an alias only prepends fixed words.
An alias cannot turn `--out page.html` into `--output page.html` for `curl` and `--output-document=page.html` for `wget`.
A shell script can translate flags, but each wrapped tool needs its own flag parser, quoting rules, and `--` forwarding for positional arguments.
Filtering output in shell also requires extra pipeline plumbing to preserve the target's exit status.
Task runners such as `just`, `mise` and `go-task` run shell recipes, so each target still needs its own shell glue.

Via replaces that per-tool shell glue with data.
A single `via.toml` declares every target's base arguments, flag translations and optional output filter.
Via applies the same parser, direct process execution, `--dry-run` preview (printing the command without running it) and `<name> --help` inspection (printing a target's flags) to every target.

## Install

Via is a single Go program.

1. Install via with the Go version listed in [go.mod](go.mod), or later:

   ```sh
   go install github.com/whaaaley/via@latest
   ```

2. `go install` places the `via` binary in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH` (the system executable search path).
   To verify the installation, run `via help`, which prints the usage page below.

## A first run

1. Save the `curl` and `wget` example from the top of this page as `via.toml` in the current folder.
2. Run `via --dry-run curl --quiet --out page.html -- https://example.com` to print the exact arguments via would run, one argument per line:

   ```
   curl
   --location
   --silent
   --output
   page.html
   https://example.com
   ```

3. Run `via curl --help` to inspect the target's configuration, or remove `--dry-run` to run `curl`.

## Usage

`via help` prints this page, and `via --help` prints the same.

```
NAME
    via - map shared flags onto a configured command and run it

SYNOPSIS
    via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...]
    via [--config <path>] [--dry-run] <name> --help
    via help

DESCRIPTION
    Via reads via.toml, finds the target called <name>, turns each
    flag into the arguments the target maps it to, appends every
    argument after --, and runs the result directly, with no shell.
    When the target sets output, via pipes the target's stdout
    through that filter command and writes the filter's stdout.

OPTIONS
    --config <path>
        Read the config from <path> instead of searching for it.

    --dry-run
        Print the argv via would run, one argument per line, instead
        of running it. When the target sets output, print | on its own
        line, then the filter argv one argument per line. An argument
        that holds a line break, starts with a double quote or is a
        lone | is printed as a double-quoted string.

    help, --help
        Print this page.

    <name> --help
        Print the target's mapping instead of running the target.

EXIT STATUS
    0     help, <name> --help, --dry-run, or a target (and filter,
          when set) that exited 0.
    2     via refused to run, printing why on stderr. A target
          that exits 2, or a filter that does after its target
          exited 0, gives 2 as well.
    other the target's exit status, or the filter's when the target
          exited 0 and the filter failed. A target or filter ended by
          a signal, or a signal that reaches via before it starts a
          target with a filter, gives 128 plus the signal number.

FILES
    ./via.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/via/via.toml
        Read when ./via.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config, and via skips this file when HOME is unset too.
```

## What it does

Via finds `via.toml`, resolves the target's `argv` from the given flags, and runs it directly with no shell.

- [The config file](REFERENCE.md#the-config-file) covers where via looks for `via.toml`, its keys, and name rules.
- [How flags map](REFERENCE.md#how-flags-map) covers value and boolean flags, ordering, and `--` passthrough.
- [Target help](REFERENCE.md#target-help) covers the `<name> --help` output format.
- [Output filter](REFERENCE.md#output-filter) covers piping a target through a filter and which exit status wins.
- [Running the target](REFERENCE.md#running-the-target) and [Exit codes and refusals](REFERENCE.md#exit-codes-and-refusals) list every exit code and refusal message.

## Examples

The [examples/](examples/) folder holds configurations to copy from, each usable in place with `--config`:

- [examples/http.toml](examples/http.toml) gives `curl` and `wget` one set of download flags.
- [examples/search.toml](examples/search.toml) gives `rg` (ripgrep) and `grep` one set of search flags.
- [examples/agents.toml](examples/agents.toml) gives the coding agents `agy`, `claude` and `codex` one set of flags, and uses a `jq` filter beside it to turn each agent's event stream into the same lines.

```sh
via --config examples/search.toml rg --ignore-case -- argv src
via --config examples/search.toml grep --ignore-case -- argv src
```

## Performance

### Benchmark via

Run the Go benchmarks from the repository root:

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkRun$' -benchmem -count=10
```

The benchmarks exercise config discovery and decoding, flag resolution, dry-run output, and target help with one or fifty configured targets. The runner uses a stub for target execution. Measure a built `via` binary separately when comparing startup or child-process costs.

What keeps it fast:

- **One decode.** `via.toml` is decoded into typed structs in one pass, and a second one checks the keys' case only when the file holds a capital letter, a backslash or a non-ASCII character. Names are checked by hand rather than by regular expressions.
- **No shell.** The target starts directly, so no shell process starts first.
- **A small runtime.** Via runs once and exits, so `main.go` triggers garbage collection sooner than Go's default and caps Go at two processors, since via resolves one command on one goroutine.

## Prior art

- **`find -exec`, `xargs -I {}`, GNU `parallel`, and `fd -x`**: Unix command builders use `{}` as the single-argument substitution token.
  Via uses `{}` in flag mappings for the same reason: each flag takes at most one unnamed value, and `{}` avoids shell `$` syntax while distinguishing value flags from boolean flags without a separate type field.
- **`just`, `mise`, and `go-task`**: task runners wrap commands through shell recipes.
  Via omits shell evaluation entirely and maps flags declaratively through a TOML table directly into the command it runs.
- **[TOML](https://toml.io/)**: holds `via.toml` for readable tables and arrays and strict decoding that refuses unknown keys.

## Project structure

The files a reader or contributor needs, from the program outward:

- `main.go`: sets garbage collection and processor limits, and passes arguments and streams to `src/cli`.
- `src/config/`: locates `via.toml`, decodes `via.toml` strictly with `github.com/pelletier/go-toml/v2`, and validates every target and flag rule.
- `src/resolve/`: turns a target, shared flags, and passthrough arguments into the final `argv` without I/O.
- `src/run/`: resolves executables, replaces via with a target, and runs a target beside its filter over an OS pipe when the target configures `output`.
- `src/cli/`: parses via's own options, prints the usage page, `<name> --help`, `--dry-run`, and exit-2 refusals.
- `scripts/check`: runs the lint and test checks, and the `.canon/` rule checks.
- `.canon/`: via's own architectural rules, and script rules shared with sibling projects, checked by [canon](https://github.com/whaaaley/canon), a command-line tool that tests rules against the repository's files.
- `examples/`: `via.toml` files to copy from, with the `jq` filters `examples/agents.toml` uses.
- `REFERENCE.md`: the full `via.toml` format, flag mapping, target help, output filter, and every exit code and refusal.
- `SKILL.md`: the rules an agent follows when calling via or editing `via.toml`.
- `AGENTS.md` and `CLAUDE.md`: symlinks to this README, for coding agents that look for those filenames.
- `.github/workflows/check.yaml`: runs the lint and test checks on pull requests, releases and manual workflow runs.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks and publish a GitHub release, which `go install github.com/whaaaley/via@latest` installs.

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet ./...`.
- `scripts/check test` runs `go test ./...`.
  Every test runs without external binaries and builds its fixtures inside a temporary directory, except the one that loads each file in `examples/`.
- `scripts/check decisions` runs `canon check` on the rules in `.canon/`.

## Code style

Via is written in Go with one dependency, `github.com/pelletier/go-toml/v2`, which decodes `via.toml`.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Unsupported

These features were proposed and decided against:

- **Shell evaluation.** Via never runs a target or filter through a shell, so no argument is split, expanded or re-quoted.
  A target that needs a pipeline beyond one output filter belongs in a script that via runs as its `argv`.

## Common issues

**`via: target <name> has no flag <arg>` on a positional argument.** Via reads every argument before `--` as a long flag.
Place positional arguments after `--`, such as `via curl --quiet -- https://example.com`.

**`via: <path> has version <v>, and via reads version 1`.** The `via.toml` file is missing `version = 1` or specifies another version.
Set `version = 1` at the top of `via.toml`.

**`go install github.com/whaaaley/via@latest` installs a version behind the latest.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/via@v0.1.2`, or try again later.

## License

Via is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
