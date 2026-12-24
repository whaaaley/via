# What keeps via fast

[Back to the README](../README.md#performance)

- **One decode.** `via.toml` is decoded into typed structs in one pass, and a second pass, which checks that each key is in the right case, runs only when the file holds a capital letter, a backslash or a non-ASCII character.
  Names are checked by hand rather than by regular expressions.
- **No shell.** The target starts directly, so no shell process starts first.
- **A small runtime.** Via prepares one command and is then done, so `main.go` limits Go to two processors and has it free unused memory sooner than it does by default.
