package main

import (
	"os"
	"runtime"
	"runtime/debug"

	"github.com/whaaaley/via/src/cli"
	"github.com/whaaaley/via/src/run"
)

// gcPercent collects garbage once the heap grows a quarter past what is live, since via runs once and exits, so a smaller heap costs it next to no time.
const gcPercent = 25

// procs runs via on two processors, since it resolves one command on one goroutine and each further processor only adds a garbage collection thread's memory.
const procs = 2

func main() {
	debug.SetGCPercent(gcPercent)
	runtime.GOMAXPROCS(procs)
	dir, err := os.Getwd()
	if err != nil {
		os.Stderr.WriteString("via: " + err.Error() + "\n")
		os.Exit(2)
	}
	os.Exit(cli.Run(os.Args[1:], cli.Env{Dir: dir, Getenv: os.Getenv, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Run: run.Exec, Pipe: run.Pipe}))
}
