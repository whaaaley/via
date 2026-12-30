package run

import (
	"errors"
	"testing"
)

// TestWatch shows what a full disk and a reader that left come to.
func TestWritingPutsTheTargetsErrorFirst(t *testing.T) {
	lost := errors.New("target")
	if err := writing(lost, errors.New("disk full"), false); err != lost {
		t.Errorf("got %v, want the target's own error", err)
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
