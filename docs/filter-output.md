# Change what a command prints

[Start here](start.md)

## Print only the part you want

`output` names a second command, the filter. It reads what the first one prints:

```toml
version = 1

[target.people]
argv = ["cat", "people.json"]
output = ["jq", "-r", ".[].name"]
```

With `[{"name": "Ana"}, {"name": "Ben"}]` in `people.json`:

```sh
via people
```

```
Ana
Ben
```

[jq](https://jqlang.org/) reads JSON. Any command that reads its input will do.

## Make two commands print alike

Two coding agents print different JSON. A filter for each turns both into the same lines:

```toml
version = 1

[target.agy]
argv = ["agy", "--output-format", "stream-json"]
flags.prompt = ["-p", "{}"]
output = ["jq", "--unbuffered", "-r", "-f", "agy.jq"]

[target.codex]
argv = ["codex", "exec", "--json"]
flags.prompt = ["--", "{}"]
output = ["jq", "--unbuffered", "-n", "-r", "-f", "codex.jq"]
```

The filter runs in the folder of `via.toml`, so `agy.jq` sits beside it. [The examples](../examples/) hold both filters.

The `--` before codex's prompt lets a prompt start with a dash. It also ends codex's flags, so give `--prompt` last.

## See both commands without running them

```sh
via --dry-run people
```

```
cat
people.json
|
jq
-r
.[].name
```

## Know which failure you get

| The command | The filter | Via's exit code |
| --- | --- | --- |
| fails | any | the command's |
| succeeds | fails | the filter's |

Errors of both reach your screen unfiltered. If the filter can't be found, via runs neither.

If the filter stops early, the command's next print fails, which usually ends it too.
