package cli

import (
	"errors"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/whaaaley/via/src/config"
	"github.com/whaaaley/via/src/resolve"
	"github.com/whaaaley/via/src/run"
)

const usage = "usage: via [--config <path>] [--dry-run] <name> [flags...] [-- <arg>...] | via help"

type Env struct {
	Dir    string
	Getenv func(string) string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Run    func(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
	Pipe   func(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
}

func Run(args []string, env Env) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		io.WriteString(env.Stdout, page)
		return 0
	}
	path, dryRun := "", false
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "--config":
			if len(args) == 1 {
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
		found, err := config.Find(env.Dir, env.Getenv)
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
		return refuse(env, "via: no target "+name+" in "+path, "add [target."+name+"] to "+path+" or use another target")
	}
	if len(args) == 2 && args[1] == "--help" {
		printTargetHelp(env.Stdout, name, path, target)
		return 0
	}
	argv, err := resolve.Argv(target, name, args[1:])
	if err != nil {
		return refuse(env, "via: "+err.Error(), "run via "+name+" --help to see the target's flags, and put positional arguments after --")
	}
	if dryRun {
		var b strings.Builder
		for _, arg := range argv {
			b.WriteString(arg)
			b.WriteByte('\n')
		}
		if len(target.Output) > 0 {
			b.WriteString("|\n")
			for _, arg := range target.Output {
				b.WriteString(arg)
				b.WriteByte('\n')
			}
		}
		io.WriteString(env.Stdout, b.String())
		return 0
	}
	var code int
	if len(target.Output) > 0 {
		code, err = env.Pipe(argv, target.Output, filepath.Dir(path), env.Stdin, env.Stdout, env.Stderr)
	} else {
		code, err = env.Run(argv, env.Stdin, env.Stdout, env.Stderr)
	}
	if err != nil {
		var startErr *run.StartError
		if errors.As(err, &startErr) {
			return refuse(env, "via: "+startErr.Error(), "install "+startErr.Executable+" or fix the command in "+path)
		}
		return refuse(env, "via: cannot run "+argv[0]+": "+err.Error(), "install "+argv[0]+" or fix the argv in "+path)
	}
	return code
}

func printTargetHelp(w io.Writer, name, path string, target config.Target) {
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
	io.WriteString(w, b.String())
}

func refuse(env Env, reason, next string) int {
	io.WriteString(env.Stderr, reason+"\nnext: "+next+"\n")
	return 2
}
