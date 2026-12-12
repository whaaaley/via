# via

[![Release](https://github.com/whaaaley/via/actions/workflows/release.yaml/badge.svg)](https://github.com/whaaaley/via/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/whaaaley/via.svg)](https://pkg.go.dev/github.com/whaaaley/via)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

via is a command-line tool that maps flags from one normalized command line into the flags of configured target commands, then runs the target.

<!-- Workaround: Antigravity stops at the repo root, so this imports the workspace instructions. -->
@[agent instructions](../agent-instructions/AGENTS.md)

Different tools spell the same option differently: `curl -o out.html` and `wget -O out.html` both save to a file.
via reads one file, `via.toml`, where each target names a command and says how each normalized flag becomes that command's arguments.
`via curl --out page.html -- https://example.com` and `via wget --out page.html -- https://example.com` then take the same flags.

via knows nothing about any tool: every target, flag and argument comes from `via.toml`.
It never starts a shell, so no argument is split, expanded or quoted on the way to the target.

## Background

A script, alias or agent harness that drives several similar tools ends up with a wrapper per tool, each translating flags by hand in shell.
Task runners such as `just`, `mise` and `go-task` run shell recipes, so each target still needs its own glue.
via replaces that glue with data: a table from normalized flag to target argv, applied the same way for every target.

## Install

via is a single Go program.

1. Install via with the Go version `go.mod` names, or later:

   ```sh
   go install github.com/whaaaley/via@latest
   ```

2. `go install` puts `via` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `via help`, which prints the usage page below.

## A first run

1. Write `via.toml` in the current folder, as [The config file](#the-config-file) shows.
2. Run `via --dry-run <name> [flags...]` to print the argv via would run, one argument per line.
3. Drop `--dry-run` to run it.

## Usage

`via help` prints this page, and `via --help` prints the same.

```
NAME
    via - map normalized flags onto a configured command and run it

SYNOPSIS
    via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...]
    via [--config <path>] [--dry-run] <name> --help
    via help

DESCRIPTION
    via reads via.toml, finds the target called <name>, turns each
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
        Print the target's mapping instead of running it.

EXIT STATUS
    0     help or --dry-run printed its output.
    2     via refused to run, printing why on stderr.
    other the target's exit status, or the filter's when the target
          exited 0 and the filter failed; a signal exit is 128 plus
          the signal number.

FILES
    ./via.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/via/via.toml
        Read when ./via.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config.
```

## What it does

### The config file

`via.toml` holds `version = 1` and one `[target.<name>]` table per target:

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
  Its first element is the executable, found on `PATH` unless it contains a `/`.
- `output` is an optional filter command and its arguments, at least one element when present.
  Its first element is the filter executable, found on `PATH` unless it contains a `/`; a relative path containing `/` resolves against the folder holding `via.toml`.
  The filter runs with its working directory set to the folder holding `via.toml`, so relative paths in `output` such as `-f agy.jq` resolve beside the config file.
- `flags` maps each normalized flag name to the arguments it becomes, at least one element.
  A mapping holding `{}` in any element is a value flag; each `{}` is replaced with the value given.
  A mapping with no `{}` is a boolean flag.
- A target name and a flag name are lowercase letters, digits and `-`, starting with a letter.
- No target may map a flag named `help`, which `<name> --help` reserves.
- Any other key, or a value of the wrong type, is a refusal.

With that file, both of these save the page quietly:

```sh
via curl --quiet --out page.html -- https://example.com
# runs: curl --location --silent --output page.html https://example.com

via wget --quiet --out page.html -- https://example.com
# runs: wget --quiet --output-document=page.html https://example.com
```

### How flags map

- via's own options, `--config` and `--dry-run`, come before `<name>`.
- Every argument after `<name>` and before `--` is a long flag: `--flag`, `--flag value` or `--flag=value`.
- A value flag takes the next argument, or the text after `=`, as its value, even when that text is empty or starts with `-`.
- A boolean flag takes no value, so `--flag=value` on it is a refusal.
- Each flag appends its mapped arguments in the order the flags were given, so a flag given twice appends twice.
- The final argv is the target's `argv`, then each flag's arguments, then every argument after the first `--`, unchanged.

### Target help

`via <name> --help`, with `--help` as the only argument after the name, prints the target's mapping to stdout and exits 0 without running it.
`--help` after `--` is an ordinary passthrough argument, and `--help` beside other flags is a refusal like any unmapped flag.
`--dry-run` has no effect on target help, which never runs the target, so `via --dry-run <name> --help` prints the same mapping.
Each line is a keyword, then fields separated by single spaces, with every path and argument written as a Go-quoted string so spaces and quotes stay unambiguous:

```
target curl
config "/home/me/project/via.toml"
argv "curl" "--location"
flag header value "--header" "{}"
flag out value "--output" "{}"
flag quiet boolean "--silent"
```

- `target` gives the name and `config` the path the target was read from.
- `argv` lists the target's base argv.
- When the target sets `output`, an `output` line follows `argv` with each filter argument Go-quoted, as `output "jq" "--unbuffered" "-r" "-f" "agy.jq"`.
- Each `flag` line gives the flag's name, its kind, `value` or `boolean`, and the arguments it becomes, one line per flag, sorted by name.

### Output filter

When a target sets `output`, via runs both the target and the filter directly with no shell, piping the target's stdout straight into the filter's stdin and writing the filter's stdout to via's stdout.
The target inherits via's stdin and working directory.
Both the target's stderr and the filter's stderr go straight to via's stderr, unfiltered.
The filter runs with its working directory set to the folder holding `via.toml`, so filter scripts or programs stored beside `via.toml` can be referenced by relative path without inlining them in TOML.

- via resolves both executables before starting either process; if the filter executable cannot be found or started, via refuses with exit 2 without running the target.
- If the target writes stdout the filter cannot parse, the filter's error messages reach via's stderr unfiltered; if the filter exits early, the target receives a broken pipe on its next stdout write.
- via waits for both processes to exit before returning.
- If the target exits non-zero or is ended by a signal, via exits with the target's status (`128` plus the signal number for a signal), regardless of the filter's status.
- If the target exits 0 and the filter exits non-zero or is ended by a signal, via exits with the filter's status (`128` plus the signal number for a signal).
- With `--dry-run`, when a target sets `output`, via prints the target argv one argument per line, a line holding `|`, and the filter argv one argument per line.

With `output`, two tools that stream different JSON event shapes can emit the same normalized lines:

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

Where `agy.jq` and `codex.jq` sit beside `via.toml` and format each tool's tool-call events into the same `tool: <name>` lines, both `via agy --prompt "list files"` and `via codex --prompt "list files"` print identical `tool:` lines on stdout.

A target can also use `output` to extract one field from a structured stream, such as printing only the session identifier from an initial event:

```toml
[target.agy-session]
argv = ["agy", "--output-format", "stream-json"]
flags.prompt = ["-p", "{}"]
output = ["jq", "-r", "select(.type == \"init\") | .conversation_id"]
```

### Running the target

via runs the argv directly, with the target reading via's stdin and writing via's stdout and stderr, and exits with the target's exit status.
When the target sets `output`, stdout passes through the filter and the filter's non-zero status is returned only when the target exited 0.
A target or filter ended by a signal maps to 128 plus that signal's number.

### Exit codes and refusals

via writes every refusal to stderr as one reason line, either the usage line or a line starting `via: `, followed by a `next:` line, and exits 2:

- no `<name>`, or an unknown option before it: `usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via help`;
- `--config` with no path after it: `via: --config needs a path`;
- no config found: `via: no via.toml in the current folder or <XDG path>`;
- a config that cannot be read, is not valid TOML, has `version` other than 1, an unknown key, a target with an empty `argv`, a target with an empty `output`, a flag with an empty mapping, or a target or flag name outside the allowed characters;
- an unknown target: `via: no target <name> in <config path>`;
- a target that maps a flag named `help`: `via: <config path>: target <name> may not map a flag named help`;
- a flag the target does not map, or a short flag or bare word before `--`: `via: target <name> has no flag <arg>`;
- a value flag with no value after it: `via: flag --<flag> needs a value`;
- a value given to a boolean flag: `via: flag --<flag> takes no value`;
- a target or filter executable not found on `PATH` or not runnable: `via: cannot run <executable>: <reason>`.

## Project structure

```
main.go          sets GC and processor limits, then calls src/cli
src/config/      finds, reads and validates via.toml
src/resolve/     turns a target and flags into the final argv
src/run/         runs an argv with stdio and exit status passed through
src/cli/         parses via's own arguments, prints help and refusals
```

## Testing instructions

Run `scripts/check lint`, `scripts/check test` and `scripts/check decisions`; all three must pass.

## License

MIT, see [LICENSE](LICENSE).
