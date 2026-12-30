<h1 align="center">via</h1>

<p align="center">
  <a href="https://github.com/whaaaley/via/actions/workflows/release.yaml"><img src="https://github.com/whaaaley/via/actions/workflows/release.yaml/badge.svg" alt="Release"></a>
  <a href="https://pkg.go.dev/github.com/whaaaley/via"><img src="https://pkg.go.dev/badge/github.com/whaaaley/via.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

**One set of flags for commands that each spell them differently.**

Via is a command-line tool that gives several commands one shared set of flags.
It turns each shared flag into the arguments that command expects, adds the arguments given after a `--` separator unchanged, then runs the command directly, without a shell.

Different command-line tools spell the same option differently: `curl -o page.html` and `wget -O page.html` both write output to a file.

With via, both take the same flags:

```sh
via curl --quiet --out page.html -- https://example.com
# runs: curl --location --silent --output page.html https://example.com

via wget --quiet --out page.html -- https://example.com
# runs: wget --quiet --output-document=page.html https://example.com
```

A [TOML](https://toml.io/) file named `via.toml` holds the commands and what each flag becomes.
The [quick start](#quick-start) writes one.

Via has no built-in knowledge of any tool: every command, flag and argument comes from `via.toml`.
Via starts each command directly through the operating system rather than through a shell, so no argument is split on spaces, expanded as a variable or re-quoted on the way.

## Quick start

### Install

With [Go](https://go.dev/dl/) 1.21 or later, run:

```sh
go install github.com/whaaaley/via@latest
via --version
```

If the second line says `command not found`, add Go's bin folder, usually `~/go/bin`, to your `PATH`.

### First run

1. Save this as `via.toml` in an empty folder:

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

   Each named entry is a target.
   Its `argv` (argument vector) is the command to run, with any arguments it always gets, and its `flags` say which arguments each shared flag becomes.
   `--out` takes a value, which replaces `{}`, and `--quiet` takes none.

2. In that folder, print the command via would run, one argument per line, without running it:

   ```sh
   via --dry-run curl --quiet --out page.html -- https://example.com
   ```

   ```
   curl
   --location
   --silent
   --output
   page.html
   https://example.com
   ```

   The first `--` that is no flag's value is the separator. What follows it goes to `curl` as it is, here the URL.

3. If you have `curl`, run the same line without `--dry-run`, and it saves the page as `page.html`.
4. Write `wget` in place of `curl`: the flags stay the same, and via turns them into wget's.

A target can also filter what its command prints, and keep a value from one run for the next, such as the id of a session.
[Start here](docs/start.md) goes on from there, and leads to both.

## Background

A script or program that runs several similar tools, such as downloaders or coding agents, often needs one set of flags across all of them.
The usual ways to do this each have a limit:

- **A shell alias** only puts fixed words in front, so it cannot turn `--out page.html` into `--output page.html` for `curl` and `--output-document=page.html` for `wget`.
- **A shell script** can translate flags, but you write the code for each tool's flags, for quoting and for passing on the arguments after `--`.
  Filtering a tool's output takes more code, since a pipeline exits with the filter's status, not the tool's, unless the script says otherwise.
  See [Compared with others](#compared-with-others).

Via replaces that per-tool shell code with data: one `via.toml` declares every target's base arguments, flag translations and optional output filter.

Via reads every target's flags in the same way and runs each target directly, without a shell.
`--dry-run` prints a command without running it, and `<name> --help` prints a target's flags.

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
    When the target sets keep, via saves a value from what the
    target prints and gives it to the target's next run in the same
    folder.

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
        The values kept for later runs, by target and folder. Edit it
        to change or delete one; XDG_STATE_HOME defaults to
        ~/.local/state.
```

## What it does

Via finds `via.toml`, resolves the target's `argv` from the given flags, and runs it directly with no shell.

- [What via.toml holds](docs/reference.md#what-viatoml-holds) covers its keys and name rules, and [where via looks for it](docs/reference.md#where-viatoml-is).
- [How flags map](docs/reference.md#how-flags-map) covers value and boolean flags, their order, and the arguments after the separator.
- [Keep a value for the next run](docs/keep-a-value.md) covers how `keep` finds a value, saves it and gives it to the next run.
- [Change what a command prints](docs/filter-output.md) covers piping a target through a filter, and whose exit status via returns.
- [What target help prints](docs/reference.md#what-target-help-prints) covers the `<name> --help` output format.
- [How a target runs](docs/reference.md#how-a-target-runs) and [Exit codes and refusals](docs/reference.md#exit-codes-and-refusals) list every exit code and refusal message.

## Examples

The [examples/](examples/) folder holds configurations to copy from.
Each one works unchanged, passed with `--config`, once the commands it names are installed:

- [examples/http.toml](examples/http.toml) gives `curl` and `wget` one set of download flags.
- [examples/search.toml](examples/search.toml) gives `rg` (ripgrep) and `grep` one set of search flags.
- [examples/agents.toml](examples/agents.toml) gives the coding agents `agy`, `claude` and `codex` one set of flags, and turns the JSON events each agent prints into the same lines.
  Its filters use [jq](https://jqlang.org/), a separate tool that reads JSON.

```sh
via --config examples/search.toml rg --ignore-case -- argv src
via --config examples/search.toml grep --ignore-case -- argv src
```

## Performance

[Run the benchmarks](docs/run-the-benchmarks.md) explains how to time via, and [About speed](docs/about-speed.md) what keeps it fast.

### Time

<img src="assets/results-time.svg" width="100%" alt="Time of via and a shell wrapper to run one grep">

The shell wrapper is [bench/wrapper.sh](bench/wrapper.sh), a script that translates the same flags by hand, run here by dash.
Via and the wrapper each turn the same two flags into arguments for `grep`, run it on a three-line file and print the same lines.
They take turns, for 200 runs each.
Time is the wall time of one whole run, `grep` included.
The median is 2.1 ms for via and 1.2 ms for the wrapper, so via costs about a millisecond more on each run.
Both were measured on a busy machine, with a load average of 19, meaning about 19 programs were running or waiting to run.
On a quiet machine both would be faster, so compare the two figures.
Time and memory were measured on December 24, 2026, with via v0.5.0.

### Memory

<img src="assets/results-memory.svg" width="100%" alt="Peak memory of via and a shell wrapper running one grep">

Memory is the peak of the largest process in one run, `grep` included, not the sum of every process in the run.
The median is 4.0 MiB for via and 1.9 MiB for the wrapper.

### Size

<img src="assets/results-size.svg" width="100%" alt="Lines of code of via and Skate">

The chart counts the Go code of both, program and tests apart, without blanks, comments or generated code.
Skate is smaller, since a database library does most of its work and the chart leaves libraries out, and it has no tests.
Via's program includes the 218 lines in `bench/` that measure it.
`scripts/loc.sh` draws it again from the tracked files.

## Compared with others

The usual way to give several commands one set of flags is a shell script written by hand.
[bench/wrapper.sh](bench/wrapper.sh) is one, and `scripts/compared` runs both to test each row that a command can show:

```
                                           Via               A shell wrapper
Adding a target or a flag                  data in via.toml  shell code
An unknown flag                            refused           refused, once you write that code
Arguments with spaces                      passed on whole   passed on whole, if quoted
A command exits 7 before a filter          exits 7           exits 0, without pipefail
Prints a command without running it        --dry-run         only if you write it
Prints a target's flags                    <name> --help     only if you write it
Keeps a value for the next run             keep              only if you write it
Runs commands in turn, or any other logic  no                yes
Needs installing                           yes               no
```

Choose a script when a command needs logic of its own, or when there is only one command to wrap.

[Skate](https://github.com/charmbracelet/skate) saves values from the command line, and a target's `keep` does part of the same job.
Via saves and reuses values like Skate, in a file you can read, with no script.
The table holds what the code and the README of Skate say at v1.1.0, and what via does today:

```
                                         Via                           Skate
Saves a value                            from what a command prints    when you run skate set
Gives it back                            as arguments of the next run  when you run skate get
Needs a script to reuse a value          no                            yes
A separate value for each project        yes, by folder                no, you name each key
Holds values in                          one text file, keep.toml      a database
Values in groups                         one for each target           databases you name
See, change or delete a value            open the file                 skate list, set and delete
Saves a value you type, or binary data   no                            yes
Copies a value to the clipboard          no                            yes
Sorts or filters the list                no                            yes
Libraries it needs, direct and indirect  1                             48
```

Choose Skate to store and look up values by hand or from your own scripts.

## Prior art

- **`find -exec`, `xargs -I {}`, GNU `parallel`, and `fd -x`**: each of these Unix commands replaces `{}` with an argument.
  Via uses `{}` the same way in a flag's mapping, since each flag takes at most one value.
  A `{}` needs none of the shell's `$` syntax, and it alone tells via that the flag takes a value.

## Project structure

```
main.go                  entry point: sets runtime limits, then runs src/cli
src/
  cli/                   via's own options, the usage page, --dry-run and refusals
  config/                finds, decodes and validates via.toml
  keep/                  holds one value for each target and folder, in a file
  paths/                 joins paths so that a .. after a symlink leads where the system goes
  resolve/               turns a target and shared flags into the final argv
  run/                   starts the target, in via's place or as a child process
lib/                     packages that use none of via's own code
  filelock/              makes commands that change one file wait for each other
examples/                ready-to-copy via.toml files and their jq filters
docs/
  start.md               a first via.toml
  filter-output.md       filters
  keep-a-value.md        passing a value to the next run
  reference.md           via.toml, how a target runs, and every refusal
  run-the-benchmarks.md  the Go benchmarks and the comparison
  about-speed.md         what keeps via fast
bench/                   the program scripts/bench measures with, and what scripts/compared uses
SKILL.md                 rules for coding agents that call via
AGENTS.md                links to this README, for coding agents
CLAUDE.md                links to this README, for Claude Code
.canon/                  via's rules on architecture, docs, scripts and workflows
.canon-shared/           the canon rules shared word for word with the sibling projects
.hooks/                  the maintainer's Git hooks, which need tools via does not ship
.parity/                 what via keeps in step with its sibling projects, and why not the rest
countersign.toml         the checks and hooks only the maintainer may approve changes to
.gitattributes           checks every text file out with LF line endings, on every platform
assets/
  results-size.svg       the lines-of-code chart above
  results-time.svg       the time chart above
  results-memory.svg     the memory chart above
results.json             the figures behind the time and memory charts
scripts/
  bench                  times via against the shell wrapper in bench/
  compared               tests each row of the comparison table, on via and on the wrapper
  check                  runs the lint, test, rule and github checks
  loc.sh                 draws results-size.svg, the lines-of-code chart
.github/workflows/       the checks, the file names, and the release of main after them
```

[Canon](https://github.com/whaaaley/canon) is a separate tool that tests the rules in `.canon/` against the files; `scripts/check decisions` runs it.

## Testing instructions

Run each check from the repository's root:

```sh
scripts/check lint       # gofmt, go vet for Linux, macOS and Windows, and the size chart
scripts/check test       # go test ./...
scripts/check decisions  # canon's rules in .canon/
scripts/check github     # the page on GitHub, with gh
```

When `lint` names `assets/results-size.svg`, the chart shows another line count than the files have: `scripts/loc.sh` draws it again.
[Dogtag](https://whaaaley.github.io/dogtag/) holds each name to Conventional Files, and `names.yaml` runs it on every push: `go run github.com/whaaaley/dogtag@v0.5.0`.
The tests need no other program and build their files in a temporary folder, except those that load the files in `examples/`.
A GitHub page passes with a description of 115 to 140 characters, a website, at least five topics including `go`, and the README's badge block.

## Releases

Each push to `main` runs `.github/workflows/release.yaml`.
Once the checks pass, it releases via with [cadence](https://github.com/whaaaley/cadence), a separate tool that numbers and publishes releases.
The workflow names the version of cadence to run.
Cadence numbers the release from the Conventional Commits since the newest one: before 1.0.0 a `feat` or a breaking change raises the minor version, and anything else the patch.

## Code style

Via is written in Go with one dependency, `github.com/pelletier/go-toml/v2`, which decodes `via.toml`.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Unsupported

These features were proposed and decided against:

- **Shell evaluation.** Via never runs a target or filter through a shell, so no argument is split, expanded or re-quoted.
  A target that needs a pipeline beyond one output filter belongs in a script, which via then runs.

## Common issues

**`via: target <name> has no flag <arg>` on a positional argument.** Before the `--` separator, via accepts only long flags and their values.
Place any other argument after it, as in `via curl -- https://example.com`.

**`via: <path> has version <v>, and via reads version 1`.** The `via.toml` file is missing `version = 1` or specifies another version.
Set `version = 1` at the top of `via.toml`.

**`go install github.com/whaaaley/via@latest` installs a version behind the latest.** By default, `go install` asks Go's module proxy, a server that keeps copies of published versions, which learns of a release a little later.
Install the version by name, such as `go install github.com/whaaaley/via@v0.2.0`, or try again later.

## License

Via is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
