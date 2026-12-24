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

A target can keep a value too, such as the id of a session: via reads it from what one run prints and gives it to the next run in the same folder.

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
- **A task runner** such as `just`, `mise` or `go-task` runs shell recipes, so each target still turns its flags into arguments with shell code.
  [Compared with other tools](#compared-with-other-tools) shows where `just` and `go-task` differ from via.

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
    via --version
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

    --version, -v
        Print the version via was built at, such as v0.3.5, or
        (devel) for a build outside a release.

    help, --help
        Print this page.

    <name> --help
        Print the target's mapping instead of running the target.

EXIT STATUS
    0     help, --version, <name> --help, --dry-run, or a target
          (and filter, when set) that exited 0.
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
    $XDG_STATE_HOME/via/keep.toml
        The values targets with keep gave, by target and folder. Edit
        it to change or delete one; XDG_STATE_HOME defaults to
        ~/.local/state.
```

## What it does

Via finds `via.toml`, resolves the target's `argv` from the given flags, and runs it directly with no shell.

- [The config file](docs/reference.md#the-config-file) covers where via looks for `via.toml`, its keys, and name rules.
- [How flags map](docs/reference.md#how-flags-map) covers value and boolean flags, their order, and the arguments after the separator.
- [Keeping a value](docs/reference.md#keeping-a-value) covers how a target's `keep` finds a value, gives it to the next run and saves it in `~/.local/state/via/keep.toml`.
- [Target help](docs/reference.md#target-help) covers the `<name> --help` output format.
- [Output filter](docs/reference.md#output-filter) covers piping a target through a filter, and whose exit status via returns.
- [Running the target](docs/reference.md#running-the-target) and [Exit codes and refusals](docs/reference.md#exit-codes-and-refusals) list every exit code and refusal message.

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

[docs/benchmarks.md](docs/benchmarks.md) explains how to run via's Go benchmarks, and [docs/performance.md](docs/performance.md) explains each technique that keeps via fast.

### Time

<img src="results-time.svg" width="100%" alt="Time of via, just and Task to run one grep">

Each tool turns the same two flags into arguments for `grep`, runs it on a three-line file and prints the same lines, 200 times in turn.
Time is the wall time of one whole run, `grep` included.
The median is 2.9 ms for via, 4.4 ms for just and 37.5 ms for Task, measured on a busy machine at a load of 13, so the gaps matter more than the exact figures.

### Memory

<img src="results-memory.svg" width="100%" alt="Peak memory of via, just and Task running one grep">

Memory is the peak of the largest process in one run, `grep` included, not the sum of a tool and its children.
via and just need about the same, and Task needs several times more.

### Size

<img src="results-size.svg" width="100%" alt="Lines of code of via, Skate, just and Task">

The chart counts the Go code of via, Skate and Task and the Rust code of just, tests included, without blanks, comments or generated code.
Skate is the smallest by far, since a database library does most of its work and the chart leaves libraries out.
`scripts/loc.sh` draws it again from the tracked files.

## Compared with other tools

[just](https://just.systems/) and [Task](https://taskfile.dev/) also give commands names and pass options to them.
The table compares their defaults, and `scripts/compared` tries its rows on all three tools:

| | via | just | Task |
|---|---|---|---|
| A named command is | a list of arguments | a shell recipe | shell commands |
| A shared flag is given as | `--out page.html` | `--out page.html` | `OUT=page.html` |
| An unknown flag or variable | refused | refused | ignored |
| Arguments follow | the order the flags were given | the recipe's order | the task's order |
| When the command exits 7 | exits 7 | exits 7 | exits 201, or 7 with `--exit-code` |
| When it exits 7 before a filter | exits 7 | exits 0 unless the recipe's shell sets `pipefail` | exits 0 unless the file sets `pipefail` |
| Looks for its file in parent folders | no | yes | yes |
| Runs one command before another | no | yes | yes |

Choose just or Task when a project's commands depend on each other or need shell code.

[Skate](https://github.com/charmbracelet/skate) saves values from the command line, and a target's `keep` does part of the same job.
Via saves and reuses values like Skate, in a file you can read, with no script.
This table is taken from the code and README of Skate v1.1.0:

| | via | Skate |
|---|---|---|
| Saves a value | from what a command prints | when you run `skate set` |
| Gives it back | as arguments of the next run | when you run `skate get` |
| Needs a script to save and reuse a command's value | no | yes |
| A separate value for each project | yes, by folder | no, you name each key yourself |
| Holds values in | one text file, `keep.toml` | a database |
| Values in groups | one for each target | databases you name |
| See, change or delete a value | open the file | `skate list`, `skate set` and `skate delete` |
| Saves a value you type, or binary data | no | yes |
| Copies a value to the clipboard | no | yes |
| Sorts or filters the list | no | yes |
| Libraries it needs, direct and indirect | 1 | 48 |

Choose Skate to store and look up values by hand or from your own scripts.

## Prior art

- **`find -exec`, `xargs -I {}`, GNU `parallel`, and `fd -x`**: each of these Unix commands replaces `{}` with an argument.
  Via uses `{}` the same way in a flag's mapping, since each flag takes at most one value.
  A `{}` needs none of the shell's `$` syntax, and its presence alone tells via that the flag takes a value.
- **`just`, `mise`, and `go-task`**: task runners wrap commands through shell recipes.
  Via runs no shell: a table in `via.toml` says which arguments each flag becomes.

## Project structure

```
main.go                       entry point: sets runtime limits, then runs src/cli
src/
  cli/                        via's own options, the usage page, --dry-run and refusals
  config/                     finds, decodes and validates via.toml
  keep/                       holds one value for each target and folder, in a file
  paths/                      joins paths without losing a symlink before a ..
  resolve/                    turns a target and shared flags into the final argv
  run/                        replaces via with the target, or runs it as a child on Windows, beside its filter, or to read a value to keep
lib/                          packages that know nothing of the tool that uses them
  filelock/                   turns between commands that change one file, the same in via, parity and countersign
examples/                     ready-to-copy via.toml files and their jq filters
docs/
  reference.md                the full via.toml format and every refusal
  benchmarks.md               running the Go benchmarks and the comparison
  performance.md              what keeps via fast
bench/                        the program scripts/bench times three tools with, and the targets each one runs
SKILL.md                      rules for coding agents that call via
AGENTS.md, CLAUDE.md          links to this README, for coding agents
.canon/                       via's architecture rules, and its rules for docs, scripts and workflows
.hooks/                       the maintainer's Git hooks, which need tools via does not ship
.parity/                      which files via keeps in step with its sibling projects, and why each remaining difference stays
.gitattributes                checks every text file out with LF line endings, on every platform
results-size.svg              the lines-of-code chart above
results-time.svg              the time chart above
results-memory.svg            the memory chart above
results.json                  the figures behind the time and memory charts
scripts/
  bench                       times via against just and Task
  compared                    tries each row of the comparison table
  check                       runs the lint, test, rule and github checks
  loc.sh                      draws results-size.svg, the lines-of-code chart
.github/
  actions/go/                 sets up Go in a workflow, and keeps its build and test results between runs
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
