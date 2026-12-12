---
name: via
description: "Runs a configured command through via, which maps one normalized set of long flags onto each target's own flags from via.toml, and writes or edits via.toml targets. Use when calling a tool through via, adding a target or flag mapping, or reading why via refused to run."
---

Read [README.md](README.md) for the `via.toml` schema, the flag rules and every refusal before writing a target
The README is the contract, and via refuses any key or name outside it

Run `via --dry-run <name> [flags...] [-- <arg>...]` before the real run whenever a target or mapping is new
The dry run prints the exact argv one argument per line, so a wrong mapping shows before the tool runs

Put every positional argument after `--`
via reads everything before `--` as a long flag and refuses a bare word there

Give a new target the same flag names the other targets use for the same meaning
One normalized name per meaning is what lets every target take the same command line

Write a value flag's mapping with `{}` where the value goes, and a boolean flag's mapping without it
via decides a flag's kind from whether its mapping holds `{}`

Read via's stderr when it exits 2, and fix what its `via:` line names
Every other exit status is the target's own
