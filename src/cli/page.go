package cli

const page = `NAME
    via - map shared flags onto a configured command and run it

SYNOPSIS
    via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...]
    via [--config <path>] [--dry-run] <name> --help
    via help

DESCRIPTION
    Via reads via.toml, finds the target called <name>, turns each
    flag into the arguments the target maps it to, appends every
    argument after --, and runs the result directly, with no shell.
    When the target sets output, via pipes the target's stdout
    through that filter command and writes the filter's stdout.

OPTIONS
    --config <path>
        Read the config from <path> instead of searching for it.

    --dry-run
        Print the argv via would run, one argument per line, instead
        of running it. When the target sets output, print | on its own
        line, then the filter argv one argument per line.

    help, --help
        Print this page.

    <name> --help
        Print the target's mapping instead of running the target.

EXIT STATUS
    0     help, <name> --help, --dry-run, or a target (and filter,
          when set) that exited 0.
    2     via refused to run, printing why on stderr.
    other the target's exit status, or the filter's when the target
          exited 0 and the filter failed (including exit 2 from either
          process); a shell reports a target or filter ended by a
          signal as 128 plus the signal number.

FILES
    ./via.toml
        Read first, from the current folder.
    $XDG_CONFIG_HOME/via/via.toml
        Read when ./via.toml is absent; XDG_CONFIG_HOME defaults to
        ~/.config.
`
