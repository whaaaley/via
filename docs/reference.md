# Reference

[Start here](start.md)

Look things up here. To learn how to do something, see the pages listed in [Start here](start.md#what-next).

- [Commands](#commands)
- [Where via.toml is](#where-viatoml-is)
- [What via.toml holds](#what-viatoml-holds)
- [How flags map](#how-flags-map)
- [What target help prints](#what-target-help-prints)
- [How a target runs](#how-a-target-runs)
- [Signals](#signals)
- [Kept values](#kept-values)
- [Exit codes and refusals](#exit-codes-and-refusals), with [each message](#refusal-messages)

## Commands

| Command | Does |
| --- | --- |
| `via <name> [flags] [-- <arg>...]` | runs a target |
| `via --dry-run <name> …` | prints the command instead |
| `via <name> --help` | prints a target's flags |
| `via --config <path> <name> …` | reads another file than `via.toml` |
| `via --version` | prints the version |
| `via help` | prints the help page |

`--config` and `--dry-run` come before the name.

## Where via.toml is

Via reads the first of these that exists:

1. the file `--config` names
2. `./via.toml`, in the current folder
3. `$XDG_CONFIG_HOME/via/via.toml`, which is `~/.config/via/via.toml` when that variable isn't set

A file that exists and can't be read is refused, not skipped.

## What via.toml holds

```toml
version = 1

[target.curl]
argv = ["curl", "--location"]
flags.out = ["--output", "{}"]
flags.quiet = ["--silent"]
```

| Key | Holds |
| --- | --- |
| `version` | must be `1` |
| `argv` | the command, and the arguments it always gets |
| `flags.<flag>` | the arguments a flag becomes |
| `output` | a filter for what the command prints; [how to](filter-output.md) |
| `keep.find`, `keep.args` | a value for the next run, both or neither; [how to](keep-a-value.md) |

- A mapping with `{}` in it is a value flag. Each `{}` becomes the value.
- A mapping with no `{}` is a boolean flag, and takes no value.
- `keep.args` needs at least one `{}`.
- Every list has at least one entry.
- Names are lowercase letters, digits and `-`, and start with a letter. No target or flag is named `help`.
- Any other key, or a value of the wrong type, is refused.

A command without a `/` in it is looked up on `PATH`, and on Windows without a `\` too. A path that isn't absolute starts here:

| Command | Starts from |
| --- | --- |
| `argv` | the current folder |
| `output`, `keep.find` | the folder of `via.toml` |

`output` and `keep.find` also run in the folder of `via.toml`.

## How flags map

Between the name and `--`, via takes only long flags:

```sh
via curl --quiet --out page.html -- https://example.com
via curl --quiet --out=page.html -- https://example.com
```

- The first `--` that isn't a flag's value ends the flags. What follows goes to the command unchanged.
- A value may be empty, or start with `-`.
- A flag given twice is added twice.

The command gets its arguments in this order:

1. `argv`
2. `keep.args`, once a value is kept
3. each flag, in the order you gave them
4. everything after `--`

## What target help prints

```sh
via curl --help
```

```
target curl
config "/home/ana/project/via.toml"
argv "curl" "--location"
flag out value "--output" "{}"
flag quiet boolean "--silent"
```

Flags are sorted by name. A target with `output` has an `output` line too. One with `keep` has `keep find`, `keep args`, and `keep file`, with the path of `keep.toml` and the folder.

`--help` stands alone after the name. After `--` it goes to the command.

Paths and arguments here are always quoted. `--dry-run` quotes only an argument with a line break, one that starts with `"`, and a lone `|`.

## How a target runs

Via starts the command without a shell, so no argument is split, expanded or quoted. Via exits with the target's exit status.

On Linux, macOS and other Unix systems, a target with neither `output` nor `keep` takes via's place: it has via's process id, and no via stays behind it. On Windows, via waits beside it.

With `output` or `keep`, via stays until every process has ended.

## Signals

On Unix, a target that took via's place gets every signal itself. Otherwise via stays, and does this:

| Signal | Via |
| --- | --- |
| `SIGTERM`, `SIGHUP` | passes it on to the command, then to the filter once the command has ended |
| `SIGINT` | passes nothing on, since Ctrl-C already reaches the command |

- Via waits for both, so one that ignores the signal keeps via waiting.
- A signal that comes before the command starts stops via, and the command never runs. The exit code is 128 plus the signal's number.
- One that comes while the command starts is sent to it right after, `SIGINT` too.
- One that comes as the command ends can be lost. Send it again if the filter keeps running.
- `SIGTERM` or `SIGHUP` sent to via's whole process group reaches the command twice, once from via.
- `SIGINT` or `SIGHUP` stays ignored if via was started that way, as with `nohup`.

## Kept values

`$XDG_STATE_HOME/via/keep.toml` holds them all. That is `~/.local/state/via/keep.toml` when the variable isn't set.

- There is a table for each target, with a line for each folder.
- A folder stands there by its real path, with symlinks followed and `~` for your home folder.
- Runs that end at the same time take turns, so no value is lost.
- The folder's path and the value must be UTF-8.

## Exit codes and refusals

| Exit code | Means |
| --- | --- |
| 0 | the target and its filter succeeded, or via printed what you asked for |
| 2 | via refused, or the target or filter itself gave 2 |
| any other | the target's own code, or the filter's when the target succeeded |

When a signal ends the target or the filter, the code is 128 plus the signal's number, such as 130 for Ctrl-C. A command can also give such a number itself, so the code alone doesn't prove a signal.

A refusal is two lines on stderr. The second says what to do:

```
via: target curl has no flag https://example.com
next: run via curl --help to see the target's flags, and put positional arguments after --
```

If stderr is closed, via still exits 2.

## Refusal messages

| Message | Means |
| --- | --- |
| `usage: via …` | there is no name, or an unknown option before it |
| `no via.toml in the current folder or the XDG config folder` | write one, or pass `--config` |
| `--config needs a path` | a path must follow it |
| `<path>: …` | `via.toml` can't be read, or breaks a rule of [What via.toml holds](#what-viatoml-holds) |
| `<path> has version …` | write `version = 1` |
| `no target <name> in <path>` | the name isn't in that file |
| `target <name> has no flag <arg>` | the target doesn't map it; put arguments that aren't flags after `--` |
| `flag --<flag> needs a value` | its mapping holds `{}` |
| `flag --<flag> takes no value` | its mapping holds no `{}` |
| `cannot run <command>` | it isn't on `PATH`, or can't be run |
| `cannot find the current folder` | it was deleted, or can't be read |
| `cannot write output` | stdout is closed |

## Refusals about kept values

Only a target with `keep` gives these:

| Message | Means |
| --- | --- |
| `cannot find where values are kept` | neither `XDG_STATE_HOME` nor `HOME` is set |
| `cannot keep a value for <folder>` | the folder's path isn't UTF-8 |
| `cannot read the kept values` | `keep.toml` can't be read |
| `cannot keep a value` | the folder of `keep.toml` can't be made or locked |
| `<name> ran, but its value was not kept` | the command ran, and writing the value failed |
