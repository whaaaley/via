package run

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// catchSignals keeps via alive through the signals that would end it before its target.
// Go keeps SIGINT and SIGHUP ignored when via was started ignoring them, as under nohup, so those stay ignored here too.
func catchSignals() chan os.Signal {
	signals := make(chan os.Signal, 8)
	for _, s := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(s) {
			signal.Notify(signals, s)
		}
	}
	return signals
}

// arrived returns a signal already caught, or nil when none has arrived.
func arrived(signals <-chan os.Signal) os.Signal {
	select {
	case s := <-signals:
		return s
	default:
		return nil
	}
}

func signalCode(s os.Signal) int { return endedBy(int(s.(syscall.Signal))) }

type process interface {
	Signal(os.Signal) error
}

// pass sends a signal to the first process still running, but never SIGINT, which a terminal sends to each command itself.
func pass(s os.Signal, processes ...process) {
	if s == syscall.SIGINT {
		return
	}
	for _, p := range processes {
		if p.Signal(s) == nil {
			return
		}
	}
}

// startPassing starts the target and sends it each signal caught while it started.
// That includes SIGINT, since a terminal sent it before there was a target to receive it.
func startPassing(signals <-chan os.Signal, target *exec.Cmd) error {
	if err := target.Start(); err != nil {
		return err
	}
	for s := arrived(signals); s != nil; s = arrived(signals) {
		_ = target.Process.Signal(s)
	}
	return nil
}

// waitPassing waits for the first command, passing each signal to it, or to the next command once it has been waited for.
func waitPassing(signals <-chan os.Signal, commands ...*exec.Cmd) error {
	processes := make([]process, len(commands))
	for i, command := range commands {
		processes[i] = command.Process
	}
	done := make(chan error, 1)
	go func() { done <- commands[0].Wait() }()
	for {
		select {
		case err := <-done:
			return err
		case s := <-signals:
			pass(s, processes...)
		}
	}
}

// abandon ends a filter whose target will not start, since a signal arrived first, and returns that signal's exit status.
func abandon(s os.Signal, filter *exec.Cmd, input io.Closer, signals <-chan os.Signal) int {
	pass(s, filter.Process)
	input.Close()
	_ = waitPassing(signals, filter)
	return signalCode(s)
}
