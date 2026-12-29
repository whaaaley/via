# Keep a value for the next run

[Start here](start.md)

## Go on with a session

Some commands hand out an id that the next run needs. This one keeps Claude's session:

```toml
version = 1

[target.claude]
argv = ["claude", "-p", "--output-format", "json"]
keep.find = ["jq", "-r", ".session_id"]
keep.args = ["--resume", "{}"]
```

- `keep.find` is a command that reads the output, and prints the value.
- `keep.args` is what the next run gets. The value takes the place of `{}`.

If the first run prints `{"session_id": "a1"}`, the second runs this:

```
claude -p --output-format json --resume a1
```

Each folder has its own value.

## Change or delete a value

The values stand in `~/.local/state/via/keep.toml`:

```toml
[claude]
"~/work/blog" = "a1"
"~/work/shop" = "b7"
```

Edit the file to change a value, or delete its line to start over. Via drops comments you add there.

Only you can read the file, but it's plain text. So keep no password in it.

## Know when a value changes

- The last line that `keep.find` prints is the value, without spaces around it. Blank lines don't count.
- A new value replaces the old one.
- The old one stays when the command fails, or when `keep.find` fails or prints nothing.
- When two runs in one folder overlap, the last to end decides.
- `--dry-run` shows the value, and changes nothing.

`keep.find` reads what the command itself printed, also when the target has a filter. If `keep.find` itself can't be found, via runs nothing.

## Mind long output

Via holds all the output in memory until the command ends, so that it finds a value printed last. It reads on even when `head` or a filter has stopped.

The command also prints to via and not to your terminal, so some commands leave out colors.
