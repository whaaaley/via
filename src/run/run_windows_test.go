package run

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMain lets a copy of the test binary stand in for a target or a filter.
// The marker holds the parent's process id, so one left in the environment cannot end the test run itself.
func TestMain(m *testing.M) {
	if os.Getenv("VIA_WINDOWS_HELPER") != strconv.Itoa(os.Getppid()) {
		os.Exit(m.Run())
	}
	input, _ := io.ReadAll(os.Stdin)
	dir, _ := os.Getwd()
	self, _ := os.Executable()
	code, _ := strconv.Atoi(os.Args[1])
	fmt.Printf("%s in %s %q<%s>", filepath.Dir(self), dir, os.Args[2:], input)
	os.Exit(code)
}

// install copies the test binary to each path under a new folder, and moves there.
func install(t *testing.T, paths ...string) {
	t.Helper()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, self, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("VIA_WINDOWS_HELPER", strconv.Itoa(os.Getpid()))
}

func TestExecWindows(t *testing.T) {
	install(t, "here/tool.exe")
	for _, exe := range []string{"./here/tool.exe", "./here/tool", `.\here\tool.exe`, `here\tool`} {
		var stdout bytes.Buffer

		code, err := Exec([]string{exe, "5", `a "b" c`, ""}, strings.NewReader("in"), &stdout, io.Discard)

		if err != nil || code != 5 || !strings.HasSuffix(stdout.String(), `["a \"b\" c" ""]<in>`) {
			t.Errorf("%s: Exec = %d, %v, stdout %q; want exit 5 and the arguments unchanged", exe, code, err, stdout.String())
		}
	}
	var start *StartError
	if _, err := Exec([]string{"via-no-such-command"}, nil, nil, nil); !errors.As(err, &start) || !NotFound(err) {
		t.Errorf("a missing command gives %v; want a StartError that says it was not found", err)
	}
}

func TestPipeWindows(t *testing.T) {
	// The folder via starts in holds a tool of its own, which a filter named from conf must never reach.
	install(t, "target.exe", "tool.exe", "bin/tool.exe", "conf/bin/tool.exe", "conf/tool.exe")
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ filter, outputDir, folder string }{
		{"./bin/tool.exe", "conf", `conf\bin`},
		{`.\bin\tool.exe`, "conf", `conf\bin`},
		{`bin\tool`, "conf", `conf\bin`},
		{`.\tool.exe`, `conf\`, `conf`},
		{"../bin/tool", "conf", `bin`},
		{`.\bin\..\tool.exe`, "conf", `conf`},
	} {
		want := filepath.Join(root, tc.folder) + " in " + filepath.Join(root, "conf") + ` ["f"]<`
		var stdout bytes.Buffer

		code, err := Pipe([]string{"./target.exe", "0", "x"}, []string{tc.filter, "3", "f"}, tc.outputDir, strings.NewReader("in"), &stdout, io.Discard)

		if err != nil || code != 3 || !strings.HasPrefix(stdout.String(), want) || !strings.HasSuffix(stdout.String(), `["x"]<in>>`) {
			t.Errorf("%+v: Pipe = %d, %v, stdout %q; want the filter's exit 3 and output starting %q", tc, code, err, stdout.String(), want)
		}
	}
	if err := os.Remove("conf/tool.exe"); err != nil {
		t.Fatal(err)
	}
	if code, err := Pipe([]string{"./target.exe", "0"}, []string{`.\tool.exe`, "0"}, "conf", nil, io.Discard, io.Discard); !NotFound(err) {
		t.Errorf("Pipe = %d, %v; want a filter missing beside via.toml not found, though one is in the current folder", code, err)
	}
}
