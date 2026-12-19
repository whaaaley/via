package resolve

import (
	"slices"
	"testing"

	"github.com/whaaaley/via/src/config"
)

// A prompt is any text, so one that starts with a dash must reach the agent as its prompt and not as an option.
func TestAgentPromptStartsWithDash(t *testing.T) {
	file, err := config.Load("../../examples/agents.toml")
	if err != nil {
		t.Fatal(err)
	}
	// The -p of agy takes the next argument as its value; claude and codex read no options after --.
	want := map[string][]string{"agy": {"-p", "--help"}, "claude": {"-p", "--", "--help"}, "codex": {"--", "--help"}}
	if len(want) != len(file.Targets) {
		t.Fatalf("examples/agents.toml has %d targets; want each of its prompts checked here", len(file.Targets))
	}
	for name, tail := range want {
		target, ok := file.Targets[name]
		if !ok {
			t.Fatalf("examples/agents.toml has no target %s", name)
		}
		for _, args := range [][]string{{"--prompt=--help"}, {"--session", "id", "--model", "m", "--prompt", "--help"}} {
			got, err := Argv(target, name, args)
			if err != nil || !slices.Equal(got[len(got)-len(tail):], tail) {
				t.Errorf("%s %q: got %q, %v; want it to end %q", name, args, got, err, tail)
			}
		}
	}
}
