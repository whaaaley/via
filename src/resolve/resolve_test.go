package resolve

import (
	"reflect"
	"testing"

	"github.com/whaaaley/via/src/config"
)

var target = config.Target{
	Argv: []string{"tool", "--base"},
	Flags: map[string][]string{
		"out":    {"--output", "{}"},
		"header": {"--header={}"},
		"pair":   {"{}:{}"},
		"quiet":  {"--silent"},
	},
}

func TestArgv(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"no flags gives the base argv", nil, []string{"tool", "--base"}},
		{"a boolean flag appends its mapping", []string{"--quiet"}, []string{"tool", "--base", "--silent"}},
		{"a value flag takes the next argument", []string{"--out", "page.html"}, []string{"tool", "--base", "--output", "page.html"}},
		{"a value flag takes the text after =", []string{"--out=page.html"}, []string{"tool", "--base", "--output", "page.html"}},
		{"a value after = may be empty", []string{"--out="}, []string{"tool", "--base", "--output", ""}},
		{"a value may start with a dash", []string{"--out", "-"}, []string{"tool", "--base", "--output", "-"}},
		{"{} inside an element is replaced", []string{"--header", "A: b"}, []string{"tool", "--base", "--header=A: b"}},
		{"every {} in an element is replaced", []string{"--pair", "x"}, []string{"tool", "--base", "x:x"}},
		{"flags append in the order given", []string{"--out", "a", "--quiet"}, []string{"tool", "--base", "--output", "a", "--silent"}},
		{"a repeated flag appends twice", []string{"--quiet", "--quiet"}, []string{"tool", "--base", "--silent", "--silent"}},
		{"arguments after -- are appended unchanged", []string{"--quiet", "--", "--out", "x", "--"}, []string{"tool", "--base", "--silent", "--out", "x", "--"}},
		{"a value that is -- leaves the flags open until the next --", []string{"--out", "--", "--quiet", "--", "x"}, []string{"tool", "--base", "--output", "--", "--silent", "x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Argv(target, "tool", c.args)

			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Argv = %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestArgvDoesNotAliasTheConfig(t *testing.T) {
	// Spare room behind the base argv is what an append to it would write into.
	spare := []string{"tool", "--base", "untouched", "untouched"}
	roomy := config.Target{Argv: spare[:2], Flags: map[string][]string{"out": {"--output", "{}"}}}

	_, err := Argv(roomy, "tool", []string{"--out", "a"})

	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roomy.Flags["out"], []string{"--output", "{}"}) || !reflect.DeepEqual(spare, []string{"tool", "--base", "untouched", "untouched"}) {
		t.Fatalf("Argv changed the config to %q, %q", spare, roomy.Flags["out"])
	}

	got, err := Argv(roomy, "tool", nil)

	if err != nil {
		t.Fatal(err)
	}
	if got[0] = "changed"; spare[0] != "tool" {
		t.Fatal("Argv returned the config's own argv when given no flags")
	}
}

func TestArgvRefusals(t *testing.T) {
	for _, c := range []struct{ name, arg, want string }{
		{"an unmapped long flag", "--verbose", "target tool has no flag --verbose"},
		{"a short flag", "-q", "target tool has no flag -q"},
		{"a bare word before --", "page", "target tool has no flag page"},
		{"a value flag at the end with no value", "--out", "flag --out needs a value"},
		{"a value given to a boolean flag", "--quiet=yes", "flag --quiet takes no value"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Argv(target, "tool", []string{c.arg}); err == nil || err.Error() != c.want {
				t.Fatalf("error = %v; want %s", err, c.want)
			}
		})
	}
}

func TestArgvAllocatesOnlyItsArgv(t *testing.T) {
	args := []string{"--quiet", "--out", "report.txt", "--", "input.txt"}
	if allocs := testing.AllocsPerRun(100, func() { _, _ = Argv(target, "tool", args) }); allocs != 1 {
		t.Errorf("Argv allocated %v times, want once for the argv, with room for every flag and the lone {} value appended as given", allocs)
	}
}
