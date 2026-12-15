# via

[![Release](https://github.com/whaaaley/via/actions/workflows/release.yaml/badge.svg)](https://github.com/whaaaley/via/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/whaaaley/via.svg)](https://pkg.go.dev/github.com/whaaaley/via)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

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
        line, then the filter argv one argument per line.

    help, --help
        Print this page.

    <name> --help
        Print the target's mapping instead of running the target.

EXIT STATUS
    0     help, <name> --help, --dry-run, or a target (and filter,
          when set) that exited 0.
    2     via refused to run, printing why on stderr.
    other the target's exit status, or the filter's when the target
          exited 0 and the filter failed (including exit 2 from either
          process); a signal exit is 128 plus the signal number.

FILES
    ./via.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/via/via.toml
        Read when ./via.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config.
```

## What it does

This section describes the `via.toml` format, config file lookup, flag mapping, target inspection with `<name> --help`, per-target output filters, process execution, and every refusal and exit code.

### The config file

Via searches for `via.toml` in two places unless `--config <path>` names a file explicitly:

1. `./via.toml` in the current working directory.
2. `$XDG_CONFIG_HOME/via/via.toml` (where `XDG_CONFIG_HOME` is the user configuration directory environment variable, defaulting to `~/.config` when unset and `HOME` is set).

A project's `./via.toml` overrides the user's global `$XDG_CONFIG_HOME/via/via.toml`, and `--config <path>` overrides both.

`via.toml` holds `version = 1` and a `[target.<name>]` table for each target:

```toml
version = 1

[target.curl]
argv = ["curl", "--location"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]
flags.header = ["--header", "{}"]

[target.wget]
argv = ["wget"]
flags.out = ["--output-document={}"]
flags.quiet = ["--quiet"]
flags.header = ["--header={}"]
```

- `version` must be `1`.
- `argv` is the target's command and leading arguments, at least one element.
  The first element of `argv` is the executable, found on `PATH` unless the element contains a `/`; a relative path containing `/` resolves against the current working directory.
- `output` is an optional filter command and its arguments, at least one element when present.
  The first element of `output` is the filter executable, found on `PATH` unless the element contains a `/`; a relative path containing `/` resolves against the folder holding `via.toml`.
  The filter runs with its working directory set to the folder holding `via.toml`, so relative paths in `output` (such as a filter file like `-f filter.jq`) resolve beside the config file.
- `flags` maps each shared flag name to the arguments the flag becomes, at least one element.
  A mapping holding `{}` in any element is a value flag; each `{}` is replaced with the value given.
  A mapping with no `{}` is a boolean flag.
- A target name and a flag name are lowercase letters, digits and `-`, starting with a letter.
- No target may map a flag named `help`, which `<name> --help` reserves.
- Any other key, or a value of the wrong type, is a refusal.
  A refusal prints a reason and a `next:` line on standard error (`stderr`) and exits 2 without running the target, as [Exit codes and refusals](#exit-codes-and-refusals) lists.

### How flags map

- Via's own options, `--config <path>` and `--dry-run`, come before `<name>`.
- Flags are optional; `via <name>` with no flags runs the target's base `argv` alone.
- Every argument after `<name>` and before the first `--` is a long flag: `--flag`, `--flag value` or `--flag=value`.
- A value flag takes the next argument, or the text after `=`, as its value, even when that text is empty or starts with `-` (including `--`).
- A boolean flag takes no value, so `--flag=value` on a boolean flag is a refusal.
- Each flag appends its mapped arguments in the order the flags were given, so a flag given twice appends twice.
- Every argument after the first `--` is a passthrough argument, appended unchanged after the mapped flags.
- The final `argv` is the target's base `argv`, then each flag's mapped arguments, then every argument after the first `--`.

### Target help

`via <name> --help`, with `--help` as the only argument after the name, prints the target's mapping to standard output (`stdout`) and exits 0 without running the target.
`--help` after `--` is an ordinary passthrough argument, and `--help` beside other flags is a refusal like any unmapped flag.
`--dry-run` has no effect on target help, because target help never runs the target, so `via --dry-run <name> --help` prints the same mapping.
Each line starts with a keyword followed by fields separated by single spaces.
Via writes every path and argument as a Go-quoted string (double-quoted with Go escape sequences such as `\"` and `\n`) so spaces and quotes stay unambiguous:

```
target curl
config "/home/me/project/via.toml"
argv "curl" "--location"
flag header value "--header" "{}"
flag out value "--output" "{}"
flag quiet boolean "--silent"
```

- `target` prints the target name and `config` prints the path the target was read from.
- `argv` prints the target's base `argv`.
- When the target sets `output`, an `output` line follows `argv` with each filter argument Go-quoted, as `output "jq" "--unbuffered" "-r" "-f" "filter.jq"` (using the JSON processor `jq`).
- Each `flag` line prints the flag's name, its kind (`value` or `boolean`), and the arguments the flag becomes, one line per flag, sorted by name.

### Output filter

When a target sets `output`, via runs both the target and the filter directly with no shell.
Via pipes the target's `stdout` straight into the filter's standard input (`stdin`) and writes the filter's `stdout` to via's `stdout`.
The target inherits via's `stdin` and working directory.
Both the target's `stderr` and the filter's `stderr` go straight to via's `stderr`, unfiltered.
The filter runs with its working directory set to the folder holding `via.toml`, so `output` can name filter files beside `via.toml` by relative path instead of inlining filter programs in TOML.

- Via resolves both executables before starting either process; if the filter executable cannot be found or started, via refuses with exit 2 without running the target.
- If the target writes `stdout` the filter cannot parse, the filter's error messages reach via's `stderr` unfiltered; if the filter exits early, the operating system stops the target's next `stdout` write with a broken pipe because no process is reading the pipe anymore (typically ending the target with `SIGPIPE`).
- Via waits for both processes to exit before returning.
- If the target exits non-zero or is ended by a signal, via exits with the target's status (`128` plus the signal number for a signal), regardless of the filter's status.
- If the target exits 0 and the filter exits non-zero or is ended by a signal, via exits with the filter's status (`128` plus the signal number for a signal).
- With `--dry-run`, when a target sets `output`, via prints the target `argv` one argument per line, a line holding `|`, and the filter `argv` one argument per line.

With `output`, two tools that stream different JSON event shapes (such as the coding-agent CLIs `agy` and `codex`) can pipe through `jq` to emit the same normalized lines:

```toml
version = 1

[target.agy]
argv = ["agy", "--output-format", "stream-json"]
flags.prompt = ["-p", "{}"]
flags.model = ["--model", "{}"]
output = ["jq", "--unbuffered", "-r", "-f", "agy.jq"]

[target.codex]
argv = ["codex", "exec", "--json"]
flags.prompt = ["{}"]
flags.model = ["--model", "{}"]
output = ["jq", "--unbuffered", "-r", "-f", "codex.jq"]
```

Both `agy.jq` and `codex.jq` sit beside `via.toml` and format each tool's event stream into matching `tool: <name>` lines.
Running `via agy --prompt "list files"` and `via codex --prompt "list files"` then prints the same `tool:` lines on `stdout`.

A target can also use `output` to extract a single field from a structured stream, such as printing only the session identifier from an initial event:

```toml
[target.agy-session]
argv = ["agy", "--output-format", "stream-json"]
flags.prompt = ["-p", "{}"]
output = ["jq", "-r", "select(.type == \"init\") | .conversation_id"]
```

### Running the target

Via runs the resolved `argv` directly, with the target reading via's `stdin` and writing via's `stdout` and `stderr`, and exits with the target's exit status.
See [Output filter](#output-filter) and [Exit codes and refusals](#exit-codes-and-refusals) for how `output` filters and signals affect the exit status.

### Exit codes and refusals

- `0`: `help`, `--help`, `<name> --help`, `--dry-run`, or a target (and filter, when set) that exited 0.
- `2`: via refused to run (printing a reason line and `next:` line on `stderr`), or the target (or a failing filter after a zero target exit) itself exited 2.
- Any other code: the target's exit status, or the filter's exit status when the target exited 0 and the filter failed, or 128 plus the signal number when a signal ended the process.

Via writes every refusal to stderr as one reason line, either the usage line or a line starting `via: `, followed by a `next:` line saying what to fix, and exits 2:

- no `<name>`, or an unknown option before `<name>`: `usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via help`;
- `--config` with no path after `--config`: `via: --config needs a path`;
- no config found: `via: no via.toml in the current folder or the XDG config folder`;
- a config that cannot be read, is not valid TOML, has `version` other than 1, an unknown key, a target with an empty `argv`, a target with an empty `output`, a flag with an empty mapping, or a target or flag name outside the allowed characters: `via: <config path>: <reason>` (or `via: <config path> has version <v>, and via reads version 1` for version mismatches);
- an unknown target: `via: no target <name> in <config path>`;
- a target that maps a flag named `help`: `via: <config path>: target <name> may not map a flag named help`;
- a flag the target does not map, or a short flag or bare word before `--`: `via: target <name> has no flag <arg>`;
- a value flag with no value after the flag: `via: flag --<flag> needs a value`;
- a value given to a boolean flag: `via: flag --<flag> takes no value`;
- a target or filter executable not found on `PATH` or not runnable: `via: cannot run <executable>: <reason>`.

## Prior art

- **`find -exec`, `xargs -I {}`, GNU `parallel`, and `fd -x`**: Unix command builders use `{}` as the single-argument substitution token.
  Via uses `{}` in flag mappings for the same reason: each flag takes at most one unnamed value, and `{}` avoids shell `$` syntax while distinguishing value flags from boolean flags without a separate type field.
- **`just`, `mise`, and `go-task`**: task runners wrap commands through shell recipes.
  Via omits shell evaluation entirely and maps flags declaratively through a TOML table directly into `os/exec`.
- **[TOML](https://toml.io/)**: holds `via.toml` for readable tables and arrays and strict decoding that refuses unknown keys.

## Project structure

The files a reader or contributor needs, from the program outward:

- `main.go`: sets garbage collection and processor limits, reads the working directory, and passes arguments and streams to `src/cli`.
- `src/config/`: locates `via.toml`, decodes `via.toml` strictly with `github.com/pelletier/go-toml/v2`, and validates every target and flag rule.
- `src/resolve/`: turns a target, shared flags, and passthrough arguments into the final `argv` without I/O.
- `src/run/`: resolves executables, runs a target directly, and wires an OS pipe when a target configures `output`.
- `src/cli/`: parses via's own options, prints the usage page, `<name> --help`, `--dry-run`, and exit-2 refusals.
- `scripts/check`: runs the lint, test, and decision checks.
- `parity.toml`: configures [parity](https://github.com/whaaaley/parity), a tool that compares shared repository files against a template repository (a local checkout of [decide](https://github.com/whaaaley/decide) at `../canon`).
- `parity.answers.toml`: records the explanations for each difference `parity check` finds between via and its template.
- `scripts/hooks/post-commit`: a git hook that runs `parity check --skip-missing` after each commit, used once `git config core.hooksPath scripts/hooks` points git at the folder.
- `chapters/` and `sagas/`: via is developed with [saga](https://github.com/whaaaley/saga), a harness that runs work as ordered steps each passed by a check or a review; `chapters/` and `sagas/` hold the steps that build via.
- `decisions.toml`: via's own architectural rules, checked by [decide](https://github.com/whaaaley/decide), a command-line tool that tests rules in `decisions.toml` against the repository's files.
- `SKILL.md`: the rules an agent follows when calling via or editing `via.toml`.
- `AGENTS.md` and `CLAUDE.md`: symlinks to this README, for coding agents that look for those filenames.
- `tools.config.json`, `scripts/review`, and `scripts/issues`: saga's project settings and helper scripts.
- `.github/workflows/check.yaml`: runs the lint and test checks on pull requests, releases and manual workflow runs.
- `.github/workflows/release.yaml` and `scripts/ci/create-release.sh`: on every push to `main`, run the checks and publish a GitHub release, which `go install github.com/whaaaley/via@latest` installs.

## Testing instructions

Run each check from the repository's root:

- `scripts/check lint` checks formatting with `gofmt` and runs `go vet ./...`.
- `scripts/check test` runs `go test ./...`.
  Every test builds its fixtures inside a temporary directory and runs without external binaries.
- `scripts/check decisions` runs `decide check` on `decisions.toml`.

### Benchmarks

```sh
go test ./src/cli -run '^$' -bench '^BenchmarkRun$' -benchmem -count=10
```

The benchmarks exercise config discovery and decoding, flag resolution, dry-run output, and target help with one or fifty configured targets. The runner uses a stub for target execution. Measure a built `via` binary separately when comparing startup or child-process costs.

## Code style

Via is written in Go with one dependency, `github.com/pelletier/go-toml/v2`, which decodes `via.toml`.
The code is formatted by `gofmt` and checked by `go vet`, which `scripts/check lint` runs.

## Common issues

**`via: target <name> has no flag <arg>` on a positional argument.** Via reads every argument before `--` as a long flag.
Place positional arguments after `--`, such as `via curl --quiet -- https://example.com`.

**`via: <path> has version <v>, and via reads version 1`.** The `via.toml` file is missing `version = 1` or specifies another version.
Set `version = 1` at the top of `via.toml`.

**`go install github.com/whaaaley/via@latest` installs a version behind the latest.** The Go module proxy can take a while to learn about a new release.
Install the version by name, such as `go install github.com/whaaaley/via@v0.1.0`, or try again later.

## License

Via is released under the [MIT license](LICENSE), copyright 2026 Dustin Dowell.
