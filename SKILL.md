---
name: via
description: "Runs a configured command through via, which maps shared long flags onto each target's own arguments from via.toml, inspects targets with --help, and pipes stdout through an optional per-target output filter. Use when calling a tool through via, inspecting a target's mapping, writing or editing via.toml targets or output filters, or reading why via refused to run."
---

Read [docs/reference.md](docs/reference.md) for the `via.toml` schema, config lookup order, flag rules, and refusals, and [docs/filter-output.md](docs/filter-output.md) for output filters, before writing a target
Via refuses any unknown key, bad name, empty `argv`, empty `output`, or empty `flags.<name>` mapping

Run `via <name> --help` to inspect a target's config path, `argv`, optional `output`, and sorted flag mappings before calling or editing that target
Target help prints every path and argument Go-quoted and exits 0 without running the target, while `--help` after `--` goes to the target unchanged and `--help` beside other flags is refused

Run `via --dry-run <name> [flags...] [-- <arg>...]` before running a new target or flag mapping
Dry run prints the resolved target `argv` one argument per line, followed by `|` and the `output` filter `argv` when set, so a wrong mapping shows before the target runs
An argument that holds a line break, starts with a double quote or is a lone `|` is printed as a double-quoted string, so read each line as one argument

Place via's own options, `--config <path>` and `--dry-run`, before `<name>`, and place every positional argument after the `--` separator
The separator is the first `--` that is not the value of a flag; between `<name>` and it, via accepts only long flags and their values (`--flag`, `--flag value` or `--flag=value`) and refuses any other word or short flag

Write project-local targets in `./via.toml` and user-wide targets in `$XDG_CONFIG_HOME/via/via.toml` (defaulting to `~/.config/via/via.toml`), passing `--config <path>` to override both
`./via.toml` overrides the XDG config file, and via refuses to run when neither file exists

Start `via.toml` with `version = 1`, give each `[target.<name>]` a non-empty `argv` array and optional non-empty `flags.<flag>` arrays using `[a-z][a-z0-9-]*` names, reuse flag names across targets, and name neither a target nor a flag `help`
Via runs the resolved `argv` directly without a shell, shared flag names let every target take the same command line, and `help` is reserved for `via help` and `<name> --help`

Write each value flag's `flags.<flag>` string array with `{}` where the value goes, and write each boolean flag's `flags.<flag>` string array without `{}`
Via treats any `flags.<flag>` array holding `{}` as a value flag, replacing every `{}` with the given value even when empty or starting with `-`, and refuses `--flag=value` on a boolean flag

Set the optional `output` to a filter command, as a non-empty `argv`, when a target's `stdout` has to be rewritten, such as to print the same lines as another target, and write a relative path to a filter's file from the folder holding `via.toml`
Via pipes the target's `stdout` into the filter without a shell, and filters neither `stdin` nor either `stderr`
The filter runs in the folder holding `via.toml`, while the target runs in the caller's folder
Via finds both executables before starting either, then exits with the target's status, or with the filter's when the target exited 0; a signal counts as 128 plus its number

Set the optional `keep.find` and `keep.args` when a command prints a value its next run needs, such as a session id, rather than writing a script to save it

On Linux, macOS and other Unix systems, stop a running target by sending `SIGTERM` to via's own process
A target with neither `output` nor `keep` replaces via, so it receives each signal itself
A target with `output` or `keep` runs beside via, which passes `SIGTERM` and `SIGHUP` to the target, or to the filter once the target has exited, and exits only after both the target and the filter have exited
On Windows, via runs every target as a child and passes no signal to a target with neither `output` nor `keep`, so stop the target's own process there

Read via's `stderr` when via exits 2 and follow the `next:` line printed below the `via:` or `usage:` reason line
A `via:` or `usage:` line followed by a `next:` line on `stderr` means via refused to run
Any other exit status, or an exit 2 without those lines while `stderr` can be written, comes from the target or its output filter
A signal that arrives before via starts a target with `output` stops via from starting it, and via exits 128 plus the signal's number

Run `via --version` to see which release is installed, and `go install github.com/whaaaley/via@latest` when it is behind the newest tag
A build outside a release prints `(devel)` or a pseudo-version, never a release tag
