---
name: gloss
description: "Runs a configured command through gloss, which maps one normalized set of long flags onto each target's own flags from gloss.toml, and writes or edits gloss.toml targets. Use when calling a tool through gloss, adding a target or flag mapping, or reading why gloss refused to run."
---

Read [README.md](README.md) for the `gloss.toml` schema, the flag rules and every refusal before writing a target
The README is the contract, and gloss refuses any key or name outside it

Run `gloss --dry-run <name> [flags...] [-- <arg>...]` before the real run whenever a target or mapping is new
The dry run prints the exact argv one argument per line, so a wrong mapping shows before the tool runs

Put every positional argument after `--`
gloss reads everything before `--` as a long flag and refuses a bare word there

Give a new target the same flag names the other targets use for the same meaning
One normalized name per meaning is what lets every target take the same command line

Write a value flag's mapping with `{}` where the value goes, and a boolean flag's mapping without it
gloss decides a flag's kind from whether its mapping holds `{}`

Read gloss's stderr when it exits 2, and fix what its `gloss:` line names
Every other exit status is the target's own
