package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPathsStayUncleaned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows itself drops a folder along with the .. after it")
	}
	here := t.TempDir()
	t.Chdir(here)
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	abs := func(path string) string {
		got, err := Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, tc := range []struct{ name, got, want string }{
		{"join keeps ..", Join("/a/link/..", "../x"), "/a/link/../../x"},
		{"join adds one separator", Join("/a/", "./x"), "/a/x"},
		{"join to the root", Join("/", "x"), "/x"},
		{"join to nothing", Join("", "x"), "x"},
		{"join to the current folder keeps a slash", Join(".", "./x"), "./x"},
		{"dir keeps ..", Dir("link/../via.toml"), "link/../"},
		{"dir of a bare name", Dir("via.toml"), "."},
		{"abs keeps .. in an absolute path", abs("/a/link/../x"), "/a/link/../x"},
		{"abs keeps .. in a relative path", abs("link/../x"), here + "/link/../x"},
		{"abs of a dotted path", abs("./x"), filepath.Join(here, "x")},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestWindowsPaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows has drives")
	}
	for _, tc := range []struct{ name, got, want string }{
		{"join to a drive's current folder adds no separator", Join(`C:`, "via.toml"), `C:via.toml`},
		{"join to a drive's root", Join(`C:\`, "via.toml"), `C:\via.toml`},
		{"join resolves .. as Windows does", Join(`C:\a\link\..`, "x"), `C:\a\x`},
		{"dir of a file in a drive's current folder", Dir(`C:via.toml`), `C:`},
		{"dir of a file in a drive's root", Dir(`C:\via.toml`), `C:\`},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

func TestAbsRefusesAFolderThatIsGone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Windows keeps the working folder from being removed, and macOS still names it afterwards")
	}
	gone := t.TempDir()
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if got, err := Abs("x"); err == nil {
		t.Fatalf("got %q, want the missing working folder refused", got)
	}
}
