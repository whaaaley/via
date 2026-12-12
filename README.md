# gloss

[![Release](https://github.com/whaaaley/gloss/actions/workflows/release.yaml/badge.svg)](https://github.com/whaaaley/gloss/actions/workflows/release.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/whaaaley/gloss.svg)](https://pkg.go.dev/github.com/whaaaley/gloss)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

gloss is a command-line tool that maps flags from one normalized command line into the flags of configured target commands, then runs the target.

<!-- Workaround: Antigravity stops at the repo root, so this imports the workspace instructions. -->
@[agent instructions](../agent-instructions/AGENTS.md)

Different tools spell the same option differently: `curl -o out.html` and `wget -O out.html` both save to a file.
gloss reads one file, `gloss.toml`, where each target names a command and says how each normalized flag becomes that command's arguments.
`gloss curl --out page.html -- https://example.com` and `gloss wget --out page.html -- https://example.com` then take the same flags.

gloss knows nothing about any tool: every target, flag and argument comes from `gloss.toml`.
It never starts a shell, so no argument is split, expanded or quoted on the way to the target.

## Background

A script, alias or agent harness that drives several similar tools ends up with a wrapper per tool, each translating flags by hand in shell.
Task runners such as `just`, `mise` and `go-task` run shell recipes, so each target still needs its own glue.
gloss replaces that glue with data: a table from normalized flag to target argv, applied the same way for every target.

## Install

gloss is a single Go program.

1. Install gloss with the Go version `go.mod` names, or later:

   ```sh
   go install github.com/whaaaley/gloss@latest
   ```

2. `go install` puts `gloss` in Go's bin folder, usually `~/go/bin`, which needs to be on your `PATH`.
   To check, run `gloss help`, which prints the usage page below.

## A first run

1. Write `gloss.toml` in the current folder, as [The config file](#the-config-file) shows.
2. Run `gloss --dry-run <name> [flags...]` to print the argv gloss would run, one argument per line.
3. Drop `--dry-run` to run it.

## Usage

`gloss help` prints this page, and `gloss --help` prints the same.

```
NAME
    gloss - map normalized flags onto a configured command and run it

SYNOPSIS
    gloss [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...]
    gloss help

DESCRIPTION
    gloss reads gloss.toml, finds the target called <name>, turns each
    flag into the arguments the target maps it to, appends every
    argument after --, and runs the result directly, with no shell.

OPTIONS
    --config <path>
        Read the config from <path> instead of searching for it.

    --dry-run
        Print the argv gloss would run, one argument per line, instead
        of running it.

    help, --help
        Print this page.

EXIT STATUS
    0     help or --dry-run printed its output.
    2     gloss refused to run, printing why on stderr.
    other the target's own exit status, or 128 plus the signal number
          that ended it.

FILES
    ./gloss.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/gloss/gloss.toml
        Read when ./gloss.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config.
```

## What it does

### The config file

`gloss.toml` holds `version = 1` and one `[target.<name>]` table per target:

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
- `flags` maps each normalized flag name to the arguments it becomes, at least one element.
  A mapping holding `{}` in any element is a value flag; each `{}` is replaced with the value given.
  A mapping with no `{}` is a boolean flag.
- A target name and a flag name are lowercase letters, digits and `-`, starting with a letter.
- Any other key, or a value of the wrong type, is a refusal.

With that file, both of these save the page quietly:

```sh
gloss curl --quiet --out page.html -- https://example.com
# runs: curl --location --silent --output page.html https://example.com

gloss wget --quiet --out page.html -- https://example.com
# runs: wget --quiet --output-document=page.html https://example.com
```

### How flags map

- gloss's own options, `--config` and `--dry-run`, come before `<name>`.
- Every argument after `<name>` and before `--` is a long flag: `--flag`, `--flag value` or `--flag=value`.
- A value flag takes the next argument, or the text after `=`, as its value, even when that text is empty or starts with `-`.
- A boolean flag takes no value, so `--flag=value` on it is a refusal.
- Each flag appends its mapped arguments in the order the flags were given, so a flag given twice appends twice.
- The final argv is the target's `argv`, then each flag's arguments, then every argument after the first `--`, unchanged.

### Running the target

gloss runs the argv directly, with the target reading gloss's stdin and writing gloss's stdout and stderr, and exits with the target's exit status.
A target ended by a signal makes gloss exit with 128 plus that signal's number.

### Exit codes and refusals

gloss writes every refusal to stderr as one reason line, either the usage line or a line starting `gloss: `, followed by a `next:` line, and exits 2:

- no `<name>`, or an unknown option before it: `usage: gloss [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | gloss help`;
- `--config` with no path after it: `gloss: --config needs a path`;
- no config found: `gloss: no gloss.toml in the current folder or <XDG path>`;
- a config that cannot be read, is not valid TOML, has `version` other than 1, an unknown key, a target with an empty `argv`, a flag with an empty mapping, or a target or flag name outside the allowed characters;
- an unknown target: `gloss: no target <name> in <config path>`;
- a flag the target does not map, or a short flag or bare word before `--`: `gloss: target <name> has no flag <arg>`;
- a value flag with no value after it: `gloss: flag --<flag> needs a value`;
- a value given to a boolean flag: `gloss: flag --<flag> takes no value`;
- an executable not found on `PATH` or not runnable: `gloss: cannot run <executable>: <reason>`.

## Project structure

```
main.go          sets GC and processor limits, then calls src/cli
src/config/      finds, reads and validates gloss.toml
src/resolve/     turns a target and flags into the final argv
src/run/         runs an argv with stdio and exit status passed through
src/cli/         parses gloss's own arguments, prints help and refusals
```

## Testing instructions

Run `scripts/check lint`, `scripts/check test` and `scripts/check decisions`; all three must pass.

## License

MIT, see [LICENSE](LICENSE).
