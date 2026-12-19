package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkRun(b *testing.B) {
	for _, targets := range []int{1, 50} {
		b.Run(fmt.Sprintf("Targets%d", targets), func(b *testing.B) {
			dir := b.TempDir()
			var config strings.Builder
			config.WriteString(configBody)
			for i := 1; i < targets; i++ {
				fmt.Fprintf(&config, "\n[target.tool%d]\nargv = [\"tool\", \"--base\"]\nflags.out = [\"--output\", \"{}\"]\nflags.quiet = [\"--silent\"]\n", i)
			}
			if err := os.WriteFile(filepath.Join(dir, "via.toml"), []byte(config.String()), 0o600); err != nil {
				b.Fatal(err)
			}
			env := Env{
				Getwd:  in(dir),
				Getenv: func(string) string { return "" },
				Stdout: io.Discard,
				Stderr: io.Discard,
				Run:    func([]string, io.Reader, io.Writer, io.Writer) (int, error) { return 0, nil },
			}
			for _, command := range []struct {
				name string
				args []string
			}{
				{"Resolve", []string{"tool", "--quiet", "--out", "report.txt", "--", "input.txt"}},
				{"DryRun", []string{"--dry-run", "tool", "--quiet", "--out", "report.txt", "--", "input.txt"}},
				{"TargetHelp", []string{"tool", "--help"}},
			} {
				b.Run(command.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if code := Run(command.args, env); code != 0 {
							b.Fatalf("via returned %d", code)
						}
					}
				})
			}
		})
	}
}
