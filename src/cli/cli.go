package cli

import (
	"errors"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/whaaaley/via/src/config"
	"github.com/whaaaley/via/src/paths"
	"github.com/whaaaley/via/src/resolve"
	"github.com/whaaaley/via/src/run"
)

const usage = "usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via --version | via help"

type Env struct {
	Getwd  func() (string, error)
	Getenv func(string) string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Run    func(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
	Pipe   func(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
}

func Run(args []string, env Env) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		return print(env, page)
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		return print(env, "via "+version()+"\n")
	}
	path, dryRun := "", false
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "--config":
			if len(args) == 1 || args[1] == "" {
				return refuse(env, "via: --config needs a path", "give --config the path of a via.toml")
			}
			path, args = args[1], args[2:]
		case "--dry-run":
			dryRun, args = true, args[1:]
		default:
			return refuse(env, usage, "run via help for the full usage")
		}
	}
	if len(args) == 0 {
		return refuse(env, usage, "run via help for the full usage")
	}
	if path == "" {
		dir, err := env.Getwd()
		if err != nil {
			return refuse(env, "via: cannot find the current folder: "+err.Error(), "change to a folder that exists or pass --config <path>")
		}
		found, err := config.Find(dir, env.Getenv)
		if err != nil {
			return refuse(env, "via: no via.toml in the current folder or the XDG config folder", "write a via.toml or pass --config <path>")
		}
		path = found
	}
	file, err := config.Load(path)
	if err != nil {
		return refuse(env, "via: "+err.Error(), "fix the config file, then run via again")
	}
	name := args[0]
	target, ok := file.Targets[name]
	if !ok {
		next := "add [target." + name + "] to " + path + " or use another target"
		if !config.ValidName(name) {
			next = "use another target, since a target name must be " + config.NameRule
		} else if name == "help" {
			next = "run via help alone for the usage page, or use another target, since no target may be named help"
		}
		return refuse(env, "via: no target "+name+" in "+path, next)
	}
	if len(args) == 2 && args[1] == "--help" {
		return print(env, targetHelp(name, path, target))
	}
	argv, err := resolve.Argv(target, name, args[1:])
	if err != nil {
		return refuse(env, "via: "+err.Error(), "run via "+name+" --help to see the target's flags, and put positional arguments after --")
	}
	if dryRun {
		var b strings.Builder
		appendLines(&b, argv)
		if len(target.Output) > 0 {
			b.WriteString("|\n")
			appendLines(&b, target.Output)
		}
		return print(env, b.String())
	}
	var code int
	if len(target.Output) > 0 {
		code, err = env.Pipe(argv, target.Output, paths.Dir(path), env.Stdin, env.Stdout, env.Stderr)
	} else {
		code, err = env.Run(argv, env.Stdin, env.Stdout, env.Stderr)
	}
	if err != nil {
		startErr := &run.StartError{Executable: argv[0], Err: err}
		errors.As(err, &startErr)
		next := "fix the command in " + path + " or the arguments given to it"
		if run.NotFound(err) {
			next = "install " + startErr.Executable + " or fix the command in " + path
		}
		return refuse(env, "via: "+startErr.Error(), next)
	}
	return code
}

// appendLines quotes an argument that would not read back from its line as itself: one holding a line break, opening with a quote, or the | before a filter.
func appendLines(b *strings.Builder, args []string) {
	for _, arg := range args {
		if arg == "|" || strings.HasPrefix(arg, `"`) || strings.ContainsAny(arg, "\r\n") {
			arg = strconv.Quote(arg)
		}
		b.WriteString(arg)
		b.WriteByte('\n')
	}
}

func targetHelp(name, path string, target config.Target) string {
	var b strings.Builder
	appendQuoted := func(args []string) {
		for _, arg := range args {
			b.WriteByte(' ')
			b.WriteString(strconv.Quote(arg))
		}
		b.WriteByte('\n')
	}
	b.WriteString("target ")
	b.WriteString(name)
	b.WriteString("\nconfig ")
	b.WriteString(strconv.Quote(path))
	b.WriteString("\nargv")
	appendQuoted(target.Argv)
	if len(target.Output) > 0 {
		b.WriteString("output")
		appendQuoted(target.Output)
	}
	for _, flag := range slices.Sorted(maps.Keys(target.Flags)) {
		b.WriteString("flag ")
		b.WriteString(flag)
		if resolve.IsValue(target.Flags[flag]) {
			b.WriteString(" value")
		} else {
			b.WriteString(" boolean")
		}
		appendQuoted(target.Flags[flag])
	}
	return b.String()
}

// write catches SIGPIPE while it writes, so a pipe whose reading end is closed fails the write rather than ending via.
func write(w io.Writer, text string) error {
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGPIPE)
	defer signal.Stop(closed)
	_, err := io.WriteString(w, text)
	return err
}

func print(env Env, text string) int {
	if err := write(env.Stdout, text); err != nil {
		return refuse(env, "via: cannot write output: "+err.Error(), "free up space where stdout is written, or send stdout somewhere else, then run via again")
	}
	return 0
}

var oneLine = strings.NewReplacer("\n", `\n`, "\r", `\r`)

// refuse keeps the reason and the next: line to one line each, whatever a name, path or argument in them holds.
// A failed write is dropped, since no stream is left to report it on, and the exit code still says via refused.
func refuse(env Env, reason, next string) int {
	_ = write(env.Stderr, oneLine.Replace(reason)+"\nnext: "+oneLine.Replace(next)+"\n")
	return 2
}
