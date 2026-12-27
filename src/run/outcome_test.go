package run

import (
	"errors"
	"testing"
)

func TestOutcome(t *testing.T) {
	lost, broken := errors.New("target"), errors.New("filter")
	tests := []struct {
		name                   string
		targetCode, filterCode int
		targetErr, filterErr   error
		code                   int
		err                    error
	}{
		{name: "both succeed"},
		{name: "the target's status counts first", targetCode: 3, filterCode: 4, code: 3},
		{name: "the filter's counts after a target that succeeded", filterCode: 4, code: 4},
		{name: "the target's error counts first", targetErr: lost, filterErr: broken, err: lost},
		{name: "the filter's error counts after a target that succeeded", filterErr: broken, err: broken},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			code, err := outcome(test.targetCode, test.targetErr, test.filterCode, test.filterErr)
			if code != test.code || !errors.Is(err, test.err) {
				t.Errorf("got %d, %v, want %d, %v", code, err, test.code, test.err)
			}
		})
	}
}

func TestBesideDir(t *testing.T) {
	tests := []struct {
		exe, dir string
		want     bool
	}{
		{"./filter", "config", true},
		{"bin/filter", "config", true},
		{"filter", "config", false},
		{"./filter", "", false},
	}
	for _, test := range tests {
		if got := besideDir(test.exe, test.dir); got != test.want {
			t.Errorf("%q from %q: got %v, want %v", test.exe, test.dir, got, test.want)
		}
	}
}

func TestWriting(t *testing.T) {
	lost, full := errors.New("target"), errors.New("disk full")
	tests := []struct {
		name                string
		targetErr, writeErr error
		closed              bool
		want                error
		output              bool
	}{
		{name: "all written"},
		{name: "a full disk is told", writeErr: full, want: full, output: true},
		{name: "a reader that left is no failure", writeErr: full, closed: true},
		{name: "the target's own error counts first", targetErr: lost, writeErr: full, want: lost},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := writing(test.targetErr, test.writeErr, test.closed)
			var output *OutputError
			if !errors.Is(err, test.want) || errors.As(err, &output) != test.output {
				t.Errorf("got %v, want %v", err, test.want)
			}
		})
	}
}

func TestAnswer(t *testing.T) {
	if got := answer([]byte("id\n"), 0); string(got) != "id\n" {
		t.Errorf("got %q, want what find printed", got)
	}
	if got := answer([]byte("half\n"), 1); got != nil {
		t.Errorf("got %q from a find that failed, want nothing", got)
	}
}

func TestForwards(t *testing.T) {
	tests := []struct{ interrupt, started, want bool }{
		{interrupt: true, started: true, want: false},
		{interrupt: true, started: false, want: true},
		{interrupt: false, started: true, want: true},
		{interrupt: false, started: false, want: true},
	}
	for _, test := range tests {
		if got := forwards(test.interrupt, test.started); got != test.want {
			t.Errorf("interrupt %v, started %v: got %v, want %v", test.interrupt, test.started, got, test.want)
		}
	}
}

func TestReplaces(t *testing.T) {
	for system, want := range map[string]bool{"linux": true, "darwin": true, "windows": false} {
		if got := replaces(system); got != want {
			t.Errorf("%s: got %v, want %v", system, got, want)
		}
	}
}

func TestBoth(t *testing.T) {
	target, find := errors.New("target"), errors.New("find")
	if got := both(target, nil); got != target {
		t.Errorf("got %#v, want the target's error as it is", got)
	}
	if got := both(target, find); !errors.Is(got, target) || !errors.Is(got, find) {
		t.Errorf("got %v, want both", got)
	}
	if got := both(target, find).Error(); got != "target\nfind" {
		t.Errorf("got %q, want the target's error first", got)
	}
	if got := both(nil, nil); got != nil {
		t.Errorf("got %v, want nothing", got)
	}
}
