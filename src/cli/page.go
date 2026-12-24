package cli

const page = `NAME
    via - map shared flags onto a configured command and run it

SYNOPSIS
    via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...]
    via [--config <path>] [--dry-run] <name> --help
    via --version
    via help

DESCRIPTION
    Via reads via.toml, finds the target called <name>, turns each
    flag into the arguments the target maps it to, appends every
    argument after the separator, and runs the result directly, with
    no shell. The separator is the first -- that is not the value of
    a flag.
    When the target sets output, via pipes the target's stdout
    through that filter command and writes the filter's stdout.
    When the target sets keep, via saves a value from what the
    target prints and gives it to the target's next run in the same
    folder.

OPTIONS
    --config <path>
        Read the config from <path> instead of searching for it.

    --dry-run
        Print the argv via would run, one argument per line, instead
        of running it. When the target sets output, print | on its own
        line, then the filter argv one argument per line. An argument
        that holds a line break, starts with a double quote or is a
        lone | is printed as a double-quoted string.

    --version, -v
        Print the version via was built at, such as v0.3.5, or
        (devel) for a build outside a release.

    help, --help
        Print this page.

    <name> --help
        Print the target's mapping instead of running the target.

EXIT STATUS
    0     help, --version, <name> --help, --dry-run, or a target
          (and filter, when set) that exited 0.
    2     via refused to run, printing why on stderr if stderr
          can be written. A target that exits 2, or a filter that
          does after its target exited 0, gives 2 as well.
    other the target's exit status, or the filter's when the target
          exited 0 and the filter failed. A target or filter ended by
          a signal, or a signal that reaches via before it starts a
          target with a filter, gives 128 plus the signal number.

FILES
    ./via.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/via/via.toml
        Read when ./via.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config, and via skips this file when HOME is unset too.
    $XDG_STATE_HOME/via/keep.toml
        The values kept for later runs, by target and folder. Edit it
        to change or delete one; XDG_STATE_HOME defaults to
        ~/.local/state.
`
