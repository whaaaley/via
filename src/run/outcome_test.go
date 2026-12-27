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
