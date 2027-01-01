package run

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
)

func Pipe(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	signals := catchSignals()
	defer signal.Stop(signals)
	return pipe(argv, output, outputDir, stdin, stdout, stderr, nil, signals)
}

// piped is a target and the filter that reads what it prints.
type piped struct {
	target, filter *exec.Cmd
	// The filter reads r, and the target, or via for it, writes w.
	r, w *os.File
	seen *watched
}

func pipe(argv, output []string, outputDir string, stdin io.Reader, stdout, stderr io.Writer, seen *watched, signals <-chan os.Signal) (int, error) {
	p, err := connect(argv, output, outputDir, seen)
	if err != nil {
		return 0, err
	}
	p.attach(stdin, stdout, stderr)
	if running, code, err := p.start(signals); !running {
		return code, err
	}
	if seen == nil {
		p.w.Close()
	}
	targetCode, targetErr := exitCode(waitPassing(signals, p.target, p.filter))
	if seen != nil {
		// via itself writes to the filter here, so the pipe stays open until the target's output ends.
		p.w.Close()
		seen.passed = succeeded(targetCode, targetErr)
	}
	filterCode, filterErr := exitCode(waitPassing(signals, p.filter))
	return outcome(targetCode, targetErr, filterCode, filterErr)
}

// connect looks both commands up before either starts, and opens the pipe between them.
func connect(argv, output []string, outputDir string, seen *watched) (*piped, error) {
	targetPath, err := lookPath(argv[0], "")
	if err != nil {
		return nil, err
	}
	filterPath, err := lookPath(output[0], outputDir)
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	target := exec.Command(targetPath, argv[1:]...)
	target.Args[0] = argv[0]
	filter := exec.Command(filterPath, output[1:]...)
	filter.Args[0], filter.Dir = output[0], outputDir
	return &piped{target: target, filter: filter, r: r, w: w, seen: seen}, nil
}

func (p *piped) attach(stdin io.Reader, stdout, stderr io.Writer) {
	if _, ok := stderr.(*os.File); !ok && stderr != nil {
		stderr = &syncWriter{w: stderr}
	}
	p.filter.Stdin, p.filter.Stdout, p.filter.Stderr = p.r, stdout, stderr
	p.target.Stdin, p.target.Stdout, p.target.Stderr = stdin, p.w, stderr
	if p.seen != nil {
		p.seen.out = p.w
		p.target.Stdout = p.seen
	}
}

// start starts the filter and then the target. When the two aren't running afterwards, it returns how via ends.
func (p *piped) start(signals <-chan os.Signal) (running bool, code int, err error) {
	if s := arrived(signals); s != nil {
		p.r.Close()
		p.w.Close()
		return false, signalCode(s), nil
	}
	if err := p.filter.Start(); err != nil {
		p.r.Close()
		p.w.Close()
		return false, 0, &StartError{Executable: p.filter.Args[0], Err: err}
	}
	p.r.Close()

	if s := arrived(signals); s != nil {
		return false, abandon(s, p.filter, p.w, signals), nil
	}
	if err := startPassing(signals, p.target); err != nil {
		p.w.Close()
		// The filter has nothing to read, and one that never reads its input would hold the refusal back for good.
		_ = p.filter.Process.Kill() // it may have ended already
		_ = p.filter.Wait()         // killed, so its status says nothing
		return false, 0, &StartError{Executable: p.target.Args[0], Err: err}
	}
	return true, 0, nil
}
