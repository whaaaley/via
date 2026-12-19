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
	want := map[string][]string{
		"agy":    {"agy", "--output-format", "stream-json", "--conversation", "id", "--model", "m", "-p", "--help"},
		"claude": {"claude", "--output-format", "stream-json", "--verbose", "--resume", "id", "--model", "m", "-p", "--", "--help"},
		"codex":  {"codex", "exec", "--json", "resume", "id", "--model", "m", "--", "--help"},
	}
	if len(want) != len(file.Targets) {
		t.Fatalf("examples/agents.toml has %d targets; want each of its prompts checked here", len(file.Targets))
	}
	for name, argv := range want {
		got, err := Argv(file.Targets[name], name, []string{"--session", "id", "--model", "m", "--prompt", "--help"})
		if err != nil || !slices.Equal(got, argv) {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, argv)
		}
	}
}
