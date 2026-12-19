package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/whaaaley/via/src/config"
)

var benchTarget = config.Target{
	Argv:  []string{"tool", "--base"},
	Flags: map[string][]string{"out": {"--output", "{}"}, "quiet": {"--silent"}},
}

// countingWriter counts the bytes written to it, so a benchmark can tell that via printed its output.
type countingWriter int

func (c *countingWriter) Write(p []byte) (int, error) {
	*c += countingWriter(len(p))
	return len(p), nil
}

func BenchmarkRun(b *testing.B) {
	for _, targets := range []int{1, 50} {
		b.Run(fmt.Sprintf("Targets%d", targets), func(b *testing.B) {
			dir := b.TempDir()
			var body strings.Builder
			body.WriteString(configBody)
			for i := 1; i < targets; i++ {
				fmt.Fprintf(&body, "\n[target.tool%d]\nargv = [\"tool\", \"--base\"]\nflags.out = [\"--output\", \"{}\"]\nflags.quiet = [\"--silent\"]\n", i)
			}
			if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(body.String()), 0o600); err != nil {
				b.Fatal(err)
			}
			var printed countingWriter
			ran := 0
			env := Env{
				Getwd:  in(dir),
				Getenv: func(string) string { return "" },
				Stdout: &printed,
				Stderr: io.Discard,
				Run:    func([]string, io.Reader, io.Writer, io.Writer) (int, error) { ran++; return 0, nil },
			}
			for _, command := range []struct {
				name string
				args []string
				want string
			}{
				{"Resolve", []string{"tool", "--quiet", "--out", "report.txt", "--", "input.txt"}, ""},
				{"DryRun", []string{"--dry-run", "tool", "--quiet", "--out", "report.txt", "--", "input.txt"}, "tool\n--base\n--silent\n--output\nreport.txt\ninput.txt\n"},
				{"TargetHelp", []string{"tool", "--help"}, targetHelp("tool", filepath.Join(dir, "via.toml"), benchTarget)},
			} {
				b.Run(command.name, func(b *testing.B) {
					b.ReportAllocs()
					printed, ran = 0, 0
					for b.Loop() {
						if code := Run(command.args, env); code != 0 {
							b.Fatalf("via returned %d", code)
						}
					}
					if command.want == "" && ran != b.N || int(printed) != b.N*len(command.want) {
						b.Fatalf("%d runs started %d targets and printed %d bytes; want %d bytes a run", b.N, ran, printed, len(command.want))
					}
				})
			}
		})
	}
}
