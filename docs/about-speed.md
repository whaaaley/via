# About speed

[Start here](start.md)

Three things keep via fast.

**No shell.** Via starts the command itself, so no shell starts first.

**One read of `via.toml`.** A second look, at whether each key is in the right case, comes only when the file holds a capital letter, a backslash or a character outside ASCII. Names are checked without regular expressions.

**Little for Go to set up.** Via prepares one command and is done. So it uses two processors at most, and frees memory sooner than Go does by itself.

[Run the benchmarks](run-the-benchmarks.md) shows how to time it.
