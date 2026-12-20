# via reference

The full `via.toml` format and behavior. [README.md](README.md) covers what via is, how to install it, and a first run.

## The config file

Via searches for `via.toml` in two places unless `--config <path>` names a file explicitly:

1. `./via.toml` in the current working directory.
2. `$XDG_CONFIG_HOME/via/via.toml` (where `XDG_CONFIG_HOME` is the user configuration directory environment variable, defaulting to `~/.config` when unset and `HOME` is set).

A project's `./via.toml` overrides the user's global `$XDG_CONFIG_HOME/via/via.toml`, and `--config <path>` overrides both.
The first of the two that exists is the one via reads, so a `via.toml` that cannot be read, or that links to a missing file, is refused rather than skipped.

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
  The first element of `argv` is the executable, found on `PATH` unless the element contains a `/`, or on Windows a `\`; a relative path containing either resolves against the current working directory.
- `output` is an optional filter command and its arguments, at least one element when present.
  The first element of `output` is the filter executable, found on `PATH` unless the element contains a `/`, or on Windows a `\`; a relative path containing either resolves against the folder holding `via.toml`.
  The filter runs with its working directory set to the folder holding `via.toml`, so relative paths in `output` (such as a filter file like `-f filter.jq`) resolve beside the config file.
- `flags` maps each shared flag name to the arguments the flag becomes, at least one element.
  A mapping holding `{}` in any element is a value flag; each `{}` is replaced with the value given.
  A mapping with no `{}` is a boolean flag.
- A target name and a flag name are lowercase letters, digits and `-`, starting with a letter.
- No target may be named `help`, which `via help` reserves.
- No target may map a flag named `help`, which `<name> --help` reserves.
- Any other key, or a value of the wrong type, is a refusal.
  A refusal exits 2 without running the target, and prints a reason and a `next:` line on standard error (`stderr`) if it can be written, as [Exit codes and refusals](#exit-codes-and-refusals) lists.

## How flags map

- Via's own options, `--config <path>` and `--dry-run`, come before `<name>`.
- Flags are optional; `via <name>` with no flags runs the target's base `argv` alone.
- The separator is the first `--` after `<name>` that is not the value of a flag.
- Every argument between `<name>` and the separator is a long flag or its value: `--flag`, `--flag value` or `--flag=value`.
- A value flag takes the next argument, or the text after `=`, as its value, even when that text is empty or starts with `-` (including `--`).
- A boolean flag takes no value, so `--flag=value` on a boolean flag is a refusal.
- Each flag appends its mapped arguments in the order the flags were given, so a flag given twice appends twice.
- Every argument after the separator is a passthrough argument, appended unchanged after the mapped flags.
- The final `argv` is the target's base `argv`, then each flag's mapped arguments, then every argument after the separator.

## Target help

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

## Output filter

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
- While either process runs, via stays running through `SIGINT`, `SIGTERM` and `SIGHUP`, leaving `SIGINT` or `SIGHUP` ignored when it was started ignoring that signal, as `nohup` does with `SIGHUP`.
  Via passes `SIGTERM` and `SIGHUP` on to the target, but not `SIGINT`, because Ctrl-C in a terminal already sends `SIGINT` to the target.
  A signal that arrives while the target is starting, `SIGINT` included, is sent to the target once it has started, and one that arrives as the target exits can be lost, so send it again if the filter keeps running.
  Once the target has exited, via passes those two signals to the filter instead.
  Via waits for both processes, so a target or filter that ignores the signal keeps via waiting.
- A signal sent to via's whole process group also reaches the filter, and reaches the target twice when the signal is one via passes on.
- If one of those signals arrives before the target starts, via does not start the target, nor the filter if it has not started yet, and exits with 128 plus the signal number.
- With `--dry-run`, when a target sets `output`, via prints the target `argv` one argument per line, a line holding `|`, and the filter `argv` one argument per line.
- `--dry-run` prints an argument that holds a line break, starts with a double quote or is a lone `|` as a double-quoted string with Go's escapes, as target help does, so every line is one argument.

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
flags.prompt = ["--", "{}"]
flags.model = ["--model", "{}"]
output = ["jq", "--unbuffered", "-n", "-r", "-f", "codex.jq"]
```

Both `agy.jq` and `codex.jq` sit beside `via.toml` and format each tool's event stream into matching `tool: <name>` lines.
The `--` before the prompt of `codex` keeps a prompt that starts with a dash from being read as an option, and ends its options, so give `--prompt` after every other flag.
Running `via agy --prompt "list files"` and `via codex --prompt "list files"` then prints the same `tool:` lines on `stdout`.

A target can also use `output` to extract a single field from a structured stream, such as printing only the session identifier from an initial event:

```toml
[target.agy-session]
argv = ["agy", "--output-format", "stream-json"]
flags.prompt = ["-p", "{}"]
output = ["jq", "-r", "select(.event == \"init\") | .conversation_id"]
```

## Running the target

Via runs the resolved `argv` directly, with the target reading via's `stdin` and writing via's `stdout` and `stderr`, and exits with the target's exit status.
See [Output filter](#output-filter) and [Exit codes and refusals](#exit-codes-and-refusals) for how `output` filters and signals affect the exit status.

On Linux, macOS and other Unix systems, a target without `output` replaces via: the target keeps via's process id, and no via process stays behind it.
A signal sent to that process reaches the target itself, and `SIGINT` or `SIGHUP` stays ignored when via was started ignoring that signal, as `nohup` does with `SIGHUP`.
When a signal ends the target, the process ends by that signal, which a shell reports as 128 plus the signal number.
Windows cannot replace a process, so there via runs the target as a child and exits with its status.

## Exit codes and refusals

- `0`: `help`, `--help`, `<name> --help`, `--dry-run`, or a target (and filter, when set) that exited 0.
- `2`: via refused to run (printing a reason line and `next:` line on `stderr` if it can be written), or the target (or a failing filter after a zero target exit) itself exited 2.
- Any other code: the target's exit status, or the filter's exit status when the target exited 0 and the filter failed, or 128 plus the signal number when a signal ended the process (as a shell reports it when the target replaced via).

Via writes every refusal to stderr, if stderr can be written, as one reason line, either the usage line or a line starting `via: `, followed by a `next:` line saying what to fix, and exits 2.
Via still exits 2 when stderr cannot be written, such as a pipe whose reading end is closed, but those lines are then lost.
A line break inside either line is written as `\n` or `\r`, so a refusal never prints more than two lines:

- no `<name>`, or an unknown option before `<name>`: `usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via help`;
- `--config` with no path after it, or an empty one: `via: --config needs a path`;
- a current folder that cannot be found, such as a deleted one, when no `--config` is given: `via: cannot find the current folder: <reason>`;
- no config found: `via: no via.toml in the current folder or the XDG config folder`;
- a config that cannot be read, is not valid TOML, has `version` other than 1, an unknown key, a target whose `argv` or `output` is empty or starts with an empty string, a flag with an empty mapping, or a target or flag name outside the allowed characters: `via: <config path>: <reason>` (or `via: <config path> has version <v>, and via reads version 1` for version mismatches);
- an unknown target: `via: no target <name> in <config path>`;
- a target named `help`: `via: <config path>: no target may be named help, since via help prints the usage page`;
- a target that maps a flag named `help`: `via: <config path>: target <name> may not map a flag named help`;
- a flag the target does not map, or a short flag or bare word before the separator: `via: target <name> has no flag <arg>`;
- a value flag with no value after the flag: `via: flag --<flag> needs a value`;
- a value given to a boolean flag: `via: flag --<flag> takes no value`;
- a target or filter executable not found on `PATH` or not runnable: `via: cannot run <executable>: <reason>`;
- the usage page, `--dry-run` output or target help that cannot be written to `stdout`: `via: cannot write output: <reason>`.
