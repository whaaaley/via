<h1 align="center">via</h1>

<p align="center">
  <a href="https://github.com/whaaaley/via/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/via/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/via"><img src="https://pkg.go.dev/badge/github.com/whaaaley/via.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

Via is a command-line tool that gives several commands one shared set of flags.
It turns each shared flag into the arguments that command expects, adds the arguments given after a `--` separator unchanged, then runs the command directly, without a shell.
Install it with `go install github.com/whaaaley/via@latest`; [Install](#install) lists the Go version it needs and where Go puts it.

Different command-line tools spell the same option differently: `curl -o page.html` and `wget -O page.html` both write output to a file.

Via reads a [TOML](https://toml.io/) configuration file named `via.toml`.
Each named entry in `via.toml` is a target.
A target's `argv` (argument vector) is the command to run, followed by any arguments it always gets.
Its `flags` say which arguments each shared flag becomes.
Shared flags are always long flags, which start with `--`.

A target can also name an output filter: a command that reads the target's standard output, and not its error output, and rewrites it so that several targets print the same kind of lines.

This `via.toml`, for example, gives `curl` and `wget` the same `--out` and `--quiet` flags.
`--out` is a value flag: the value given to it, such as `page.html`, replaces `{}`.
`--quiet` is a boolean flag: with no `{}` in its mapping it takes no value.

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

With that configuration, via accepts the same flags for `curl` and for `wget`.
The first `--` that is not itself a flag's value is the separator: it ends the flags, and everything after it is passed to the target unchanged.
That is where arguments that are not flags go, such as a URL:

```sh
via curl --quiet --out page.html -- https://example.com
# runs: curl --location --silent --output page.html https://example.com

via wget --quiet --out page.html -- https://example.com
# runs: wget --quiet --output-document=page.html https://example.com
```

Via knows nothing about any tool: every target, flag and argument comes from `via.toml`.
Via starts each target directly through the operating system rather than through a shell, so no argument is split on spaces, expanded as a variable or re-quoted on the way to the target.

## Background

A script or program that runs several similar tools, such as downloaders or coding agents, often needs one set of flags across all of them.
The usual ways to get there each fall short:

- **A shell alias** only puts fixed words in front, so it cannot turn `--out page.html` into `--output page.html` for `curl` and `--output-document=page.html` for `wget`.
- **A shell script** can translate flags, but every wrapped tool needs its own flag parser, quoting rules and `--` forwarding.
  Filtering output takes more pipeline plumbing to keep the target's exit status.
- **A task runner** such as `just`, `mise` or `go-task` runs shell recipes, so each target still needs its own shell code.

Via replaces that per-tool shell code with data: one `via.toml` declares every target's base arguments, flag translations and optional output filter.

Every target then gets the same parser and runs directly, without a shell.
`--dry-run` prints a command without running it, and `<name> --help` prints a target's flags.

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
2. Run `via --dry-run curl --quiet --out page.html -- https://example.com` to print the command via would run, one argument per line, without running it:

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
    argument after the separator, and runs the result directly, with
    no shell. The separator is the first -- that is not the value of
    a flag.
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
    2     via refused to run, printing why on stderr if stderr
          can be written. A target that exits 2, or a filter that
          does after its target exited 0, gives 2 as well.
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
- [How flags map](REFERENCE.md#how-flags-map) covers value and boolean flags, their order, and the arguments after the separator.
- [Target help](REFERENCE.md#target-help) covers the `<name> --help` output format.
- [Output filter](REFERENCE.md#output-filter) covers piping a target through a filter, and whose exit status via returns.
- [Running the target](REFERENCE.md#running-the-target) and [Exit codes and refusals](REFERENCE.md#exit-codes-and-refusals) list every exit code and refusal message.

## Examples

The [examples/](examples/) folder holds configurations to copy from.
Each one works in place with `--config` once the commands it names are installed:

- [examples/http.toml](examples/http.toml) gives `curl` and `wget` one set of download flags.
- [examples/search.toml](examples/search.toml) gives `rg` (ripgrep) and `grep` one set of search flags.
- [examples/agents.toml](examples/agents.toml) gives the coding agents `agy`, `claude` and `codex` one set of flags, and turns the JSON events each agent prints into the same lines.
  Its filters use [jq](https://jqlang.org/), a separate tool that reads JSON.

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

The benchmarks cover finding and decoding the config, resolving flags, dry-run output and target help, each with one and with fifty targets.

They never start a target, since a function that does nothing stands in for it.
To compare startup costs, measure a built `via` binary separately.

What keeps it fast:

- **One decode.** `via.toml` is decoded into typed structs in one pass, and a second one checks the keys' case only when the file holds a capital letter, a backslash or a non-ASCII character.
  Names are checked by hand rather than by regular expressions.
- **No shell.** The target starts directly, so no shell process starts first.
- **A small runtime.** Via prepares one command and is then done, so `main.go` limits Go to two processors and has it free unused memory sooner than it does by default.

### Size

<img src="results-size.svg" width="100%" alt="Lines of code of via">

The chart counts via's own Go code, tests included, without blanks, comments or generated code.
`scripts/loc.sh` draws it again from the tracked files.

## Prior art

- **`find -exec`, `xargs -I {}`, GNU `parallel`, and `fd -x`**: each of these Unix commands replaces `{}` with an argument.
  Via uses `{}` the same way in a flag's mapping, since each flag takes at most one value.
  A `{}` needs none of the shell's `$` syntax, and its presence alone tells via that the flag takes a value.
- **`just`, `mise`, and `go-task`**: task runners wrap commands through shell recipes.
  Via runs no shell: a table in `via.toml` says which arguments each flag becomes.
- **[TOML](https://toml.io/)**: the format of `via.toml`, chosen for its readable tables and arrays, and because via can refuse any key it does not know.

## Project structure

```
main.go                       entry point: sets runtime limits, then runs src/cli
src/
  cli/                        via's own options, the usage page, --dry-run and refusals
  config/                     finds, decodes and validates via.toml
  paths/                      joins paths without losing a symlink before a ..
  resolve/                    turns a target and shared flags into the final argv
  run/                        replaces via with the target, or runs it beside its filter
examples/                     ready-to-copy via.toml files and their jq filters
REFERENCE.md                  the full via.toml format and every refusal
SKILL.md                      rules for coding agents that call via
AGENTS.md, CLAUDE.md          links to this README, for coding agents
.canon/                       via's architecture rules, and its rules for docs, scripts and workflows
.hooks/                       the maintainer's Git hooks, which need tools via does not ship
.parity/                      which files via keeps in step with its sibling projects, and why each remaining difference stays
.gitattributes                checks every text file out with LF line endings, on every platform
results-size.svg              the lines-of-code chart above
scripts/
  check                       runs the lint, test and rule checks
  loc.sh                      draws results-size.svg, the lines-of-code chart
.github/
  workflows/                  runs the checks, and releases main once they pass
```

[canon](https://github.com/whaaaley/canon) is a separate tool that tests the rules in `.canon/` against the files; `scripts/check decisions` runs it.

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet ./...` for Linux, macOS and Windows.
  It also fails when `results-size.svg` shows a different line count from the tracked files; run `scripts/loc.sh` to draw it again.
- `scripts/check test` runs `go test ./...`.
  Every test runs without external binaries and builds its fixtures inside a temporary directory, except those that load the files in `examples/`.
- `scripts/check decisions` runs `canon check` on the rules in `.canon/`.
- `scripts/check github` checks the GitHub page with `gh`: a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

Each push to `main` runs `.github/workflows/release.yaml`, which releases via with [cadence](https://github.com/whaaaley/cadence), at the version the workflow pins, once the checks pass.
cadence numbers the release from the Conventional Commits since the newest one: before 1.0.0 a `feat` or a breaking change raises the minor version, and anything else the patch.

## Code style

Via is written in Go with one dependency, `github.com/pelletier/go-toml/v2`, which decodes `via.toml`.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Unsupported

These features were proposed and decided against:

- **Shell evaluation.** Via never runs a target or filter through a shell, so no argument is split, expanded or re-quoted.
  A target that needs a pipeline beyond one output filter belongs in a script that via runs as its `argv`.

## Common issues

**`via: target <name> has no flag <arg>` on a positional argument.** Before the `--` separator, via accepts only long flags and their values.
Place any other argument after it, such as `via curl --quiet -- https://example.com`.

**`via: <path> has version <v>, and via reads version 1`.** The `via.toml` file is missing `version = 1` or specifies another version.
Set `version = 1` at the top of `via.toml`.

**`go install github.com/whaaaley/via@latest` installs a version behind the latest.** By default, `go install` asks Go's module proxy, a server that keeps copies of published versions, which can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/via@v0.2.0`, or try again later.

## License

Via is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
