---
name: via
description: "Runs a configured command through via, which maps shared long flags onto each target's own arguments from via.toml, inspects targets with --help, and pipes stdout through an optional per-target output filter. Use when calling a tool through via, inspecting a target's mapping, writing or editing via.toml targets or output filters, or reading why via refused to run."
---

Read [REFERENCE.md](REFERENCE.md) for the `via.toml` schema, config lookup order, flag rules, output filter rules, and refusals before writing a target
The reference is the contract, and via refuses any unknown key, bad name, empty `argv`, empty `output`, or empty `flags.<name>` mapping

Run `via <name> --help` to inspect a target's config path, `argv`, optional `output`, and sorted flag mappings before calling or editing that target
Target help prints every path and argument Go-quoted and exits 0 without running the target, while `--help` after `--` stays a passthrough argument and `--help` beside other flags is refused

Run `via --dry-run <name> [flags...] [-- <arg>...]` before running a new target or flag mapping
Dry run prints the resolved target `argv` one argument per line, followed by `|` and the `output` filter `argv` when set, so a wrong mapping shows before the target runs
An argument that holds a line break, starts with a double quote or is a lone `|` is printed as a double-quoted string, so read each line as one argument

Place via's own options, `--config <path>` and `--dry-run`, before `<name>`, and place every positional argument after `--`
Via reads every argument after `<name>` and before `--` as a long flag (`--flag`, `--flag value` or `--flag=value`) and refuses any bare word or short flag there

Write project-local targets in `./via.toml` and user-wide targets in `$XDG_CONFIG_HOME/via/via.toml` (defaulting to `~/.config/via/via.toml`), passing `--config <path>` to override both
`./via.toml` overrides the XDG config file, and via refuses to run when neither file exists

Start `via.toml` with `version = 1`, give each `[target.<name>]` a non-empty `argv` array and optional non-empty `flags.<flag>` arrays using `[a-z][a-z0-9-]*` names, reuse flag names across targets, and never map `help`
Via runs the resolved `argv` directly without a shell, shared flag names let every target take the same command line, and `help` is reserved for `<name> --help`

Write each value flag's `flags.<flag>` string array with `{}` where the value goes, and write each boolean flag's `flags.<flag>` string array without `{}`
Via treats any `flags.<flag>` array holding `{}` as a value flag, replacing every `{}` with the given value even when empty or starting with `-`, and refuses `--flag=value` on a boolean flag

Set optional `output` to a non-empty filter `argv` when a target's `stdout` needs normalizing, placing relative filter files beside `via.toml`
Via pipes target `stdout` straight into the filter without a shell in the config folder (keeping the target in the caller's folder), leaves `stdin` and both `stderr`s unfiltered, resolves both executables before starting, and returns the target's non-zero status or the filter's when the target exited 0 (128 plus signal number on signals)

Stop a running target by sending `SIGTERM` to via's own process
A target without `output` replaces via, so it receives each signal itself, while via stays beside a filtered target, passes `SIGTERM` and `SIGHUP` on to the target, or to the filter once the target has exited, and exits only once the target and the filter have

Read via's `stderr` when via exits 2 and follow the `next:` line printed below the `via:` or `usage:` reason line
A `via:` or `usage:` line followed by a `next:` line on `stderr` means via refused to run; every other exit status, or an exit 2 without via's refusal lines, comes from the target or its output filter
