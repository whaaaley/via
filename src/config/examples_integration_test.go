package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExamplesLoad(t *testing.T) {
	dir := filepath.Join("..", "..", "examples")
	paths, err := filepath.Glob(filepath.Join(dir, "*.toml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("examples = %v, %v; want at least one file", paths, err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			config, err := Load(path)

			if err != nil || len(config.Targets) == 0 {
				t.Fatalf("Load = %d targets, %v; want targets and no error", len(config.Targets), err)
			}
			for name, target := range config.Targets {
				for i, arg := range target.Output {
					if arg != "-f" {
						continue
					}
					if i+1 == len(target.Output) {
						t.Fatalf("target %s ends output with -f and no filter file", name)
					}
					info, err := os.Stat(filepath.Join(dir, target.Output[i+1]))
					if err != nil || !info.Mode().IsRegular() {
						t.Fatalf("target %s names filter file %s, which is missing or not a file: %v", name, target.Output[i+1], err)
					}
				}
			}
		})
	}
}
