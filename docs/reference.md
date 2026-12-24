# via reference

[Back to the README](../README.md)

This page states the whole `via.toml` format and how via behaves.

- A target is a command that `via.toml` names.
- A filter is a second command, set by a target's `output`, that rewrites what the target prints.
- A refusal is via saying on `stderr`, its error output, why it could not do what was asked, and exiting 2.

## Exit codes and refusals

- `0`: `help`, `--help`, `<name> --help`, `--dry-run`, or a target (and filter, when set) that exited 0.
- `2`: via refused, and printed a reason line and a `next:` line on `stderr` if it can be written.
  A target that exits 2 also gives 2, and so does a filter that exits 2 after its target exited 0.
- Any other code: the target's exit status, or the filter's exit status when the target exited 0 and the filter failed, or 128 plus the signal number when a signal ended the process.
  When the target replaced via, it is the shell that reports a signal as that number, as [Running the target](#running-the-target) explains.

Via writes every refusal to stderr, if stderr can be written, as one reason line, either the usage line or a line starting `via: `, followed by a `next:` line saying what to fix, and exits 2.
Via still exits 2 when stderr cannot be written, such as a pipe whose reading end is closed, but those lines are then lost.
A line break inside either line is written as `\n` or `\r`, so a refusal never prints more than two lines:

- no `<name>`, or an unknown option before `<name>`: `usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via --version | via help`;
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
- a target with `keep` when the current folder cannot be found, or neither `XDG_STATE_HOME` nor `HOME` is set: `via: cannot find the current folder: <reason>` or `via: cannot find where values are kept: <reason>`;
- a target with `keep` run in a folder whose path is not UTF-8: `via: <name> cannot keep a value for <folder>: its path is not UTF-8, which keep.toml needs`;
- a `keep.toml` that cannot be read: `via: cannot read the kept values: <reason>`;
- a folder for `keep.toml` that cannot be made or locked: `via: cannot keep a value: <reason>`;
- a value that could not be written after the target ran: `via: <name> ran, but its value was not kept: <reason>`;
- a target, filter or `keep.find` executable not found on `PATH` or not runnable: `via: cannot run <executable>: <reason>`;
- the usage page, `--dry-run` output, target help or, for a target with `keep`, the target's own output that cannot be written to `stdout`: `via: cannot write output: <reason>`.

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
- `keep` is optional and saves a value from one run for the next, as [Keeping a value](#keeping-a-value) covers.
  It needs both `keep.find`, a command, and `keep.args`, arguments of which at least one holds `{}`.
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
- The final `argv` is the target's base `argv`, then `keep.args` when a value is kept, then each flag's mapped arguments, then every argument after the separator.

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
- When the target sets `keep`, `keep find` and `keep args` lines print both lists, and a `keep file` line prints the path of `keep.toml` and the folder the value is listed under.
- Each `flag` line prints the flag's name, its kind (`value` or `boolean`), and the arguments the flag becomes, one line per flag, sorted by name.

## Output filter

When a target sets `output`, via runs both the target and the filter directly with no shell.
Via pipes the target's `stdout` straight into the filter's standard input (`stdin`) and writes the filter's `stdout` to via's `stdout`.
The target inherits via's `stdin` and working directory.
Both the target's `stderr` and the filter's `stderr` go straight to via's `stderr`, unfiltered.
The filter runs with its working directory set to the folder holding `via.toml`, so `output` can name filter files beside `via.toml` by relative path instead of inlining filter programs in TOML.

- Via resolves both executables before starting either process; if the filter executable cannot be found or started, via refuses with exit 2 without running the target.
- If the target writes `stdout` the filter cannot parse, the filter's error messages reach via's `stderr` unfiltered.
- If the filter exits early, no process reads the pipe anymore, so the target's next `stdout` write fails with a broken pipe, which usually ends the target with `SIGPIPE`.
- Via waits for both processes to exit before returning.
- If the target exits non-zero or is ended by a signal, via exits with the target's status (`128` plus the signal number for a signal), regardless of the filter's status.
- If the target exits 0 and the filter exits non-zero or is ended by a signal, via exits with the filter's status (`128` plus the signal number for a signal).
- `SIGINT`, `SIGTERM` and `SIGHUP` do not end via while either process runs.
  If via was started with `SIGINT` or `SIGHUP` ignored, as `nohup` does with `SIGHUP`, that signal stays ignored.
  Via passes `SIGTERM` and `SIGHUP` on to the target, but not `SIGINT`, because Ctrl-C in a terminal already sends `SIGINT` to the target.
  A signal that arrives while the target is starting, `SIGINT` included, is sent to the target once it has started, and one that arrives as the target exits can be lost, so send it again if the filter keeps running.
  Once the target has exited, via passes those two signals to the filter instead.
  Via waits for both processes, so a target or filter that ignores the signal keeps via waiting.
- A signal sent to via's whole process group also reaches the filter, and reaches the target twice when the signal is one via passes on.
- If one of those signals arrives before the target starts, via does not start the target, nor the filter if it has not started yet, and exits with 128 plus the signal number.
- With `--dry-run`, when a target sets `output`, via prints the target `argv` one argument per line, a line holding `|`, and the filter `argv` one argument per line.
- `--dry-run` prints an argument that holds a line break, starts with a double quote or is a lone `|` as a double-quoted string with Go's escapes, as target help does, so every line is one argument.

With `output`, two tools that print different JSON, such as the coding agents `agy` and `codex`, can each be filtered by `jq` to print the same lines:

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

## Keeping a value

A target with `keep` finds a value in what one run prints and gives it to the next run in the same folder:

```toml
[target.claude]
argv = ["claude", "-p", "--output-format", "json"]
keep.find = ["jq", "-r", ".session_id"]
keep.args = ["--resume", "{}"]
```

The first `via claude` in a folder runs `claude -p --output-format json`.
If that prints `{"session_id": "a1"}`, the next one there runs `claude -p --output-format json --resume a1`.

- Via passes the target's `stdout` on as it is printed, and once the target has exited 0, runs `keep.find` with a copy of it as `stdin`.
  With `output`, `keep.find` still reads what the target printed, not what the filter made of it.
- The value is the last line `keep.find` prints that is not blank, without the spaces around it.
- A value found replaces the one kept.
  When the target fails, or `keep.find` prints nothing or fails, the value kept stays.
  A failing filter changes nothing here, since the target itself exited 0.
- `keep.find` runs without a shell in the folder holding `via.toml`, as `output` does, and its `stderr` goes to via's.
  Via looks for its executable before it runs the target.
- Each `{}` in `keep.args` is replaced with the value, and the arguments follow the target's base `argv`, before every flag.
  Until a value is kept, they are left out.
- `--dry-run` prints them too, and keeps nothing.

The values are in one file, `$XDG_STATE_HOME/via/keep.toml`, where `XDG_STATE_HOME` defaults to `~/.local/state`.
It has a table for each target, with a line for each folder via ran in:

```toml
[claude]
"~/work/blog" = "a1"
"~/work/shop" = "b7"
```

- To delete or change a value, edit the file.
  Via keeps the values it finds there, but not comments, when it next writes the file.
- A folder is listed by its path with symlinks followed, and `~` in place of `HOME`.
- Runs that end at the same time take turns with the file, so none loses another's value.
  When two runs of one target in one folder overlap, the last to end decides the value.
- The file holds only UTF-8 text.
  Via refuses to run a target with `keep` in a folder whose path is not UTF-8, and refuses to keep a value that is not UTF-8.
- The file is readable by you alone, but is plain text, so keep no password in it.

Via stays running beside a target with `keep`, to read its output.
The target's `stdout` is therefore a pipe rather than the terminal, and via handles signals as [Output filter](#output-filter) describes.
Via holds the whole output in memory until the target exits, and reads all of it even when its own reader or the filter stops early, as `head` does, so a value printed last is still found.

## Running the target

Via runs the resolved `argv` directly, with the target reading via's `stdin` and writing via's `stdout` and `stderr`, and exits with the target's exit status.
See [Output filter](#output-filter) and [Exit codes and refusals](#exit-codes-and-refusals) for how `output` filters and signals affect the exit status.

On Linux, macOS and other Unix systems, a target with neither `output` nor `keep` replaces via: the target keeps via's process id, and no via process stays behind it.
A signal sent to that process reaches the target itself, and `SIGINT` or `SIGHUP` stays ignored when via was started ignoring that signal, as `nohup` does with `SIGHUP`.
When a signal ends the target, the process ends by that signal, which a shell reports as 128 plus the signal number.
Windows cannot replace a process, so there via runs the target as a child and exits with its status.
